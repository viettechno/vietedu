//go:build integration

package identity_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/notify"
	"github.com/viettechno/vietedu/backend/internal/platform/db/pgtest"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
)

const password = "mat khau du dai" //nolint:gosec // G101: only for tests.

type outbox struct {
	mu     sync.Mutex
	emails []notify.Email
}

func (o *outbox) Send(_ context.Context, email notify.Email) error {
	o.mu.Lock()
	defer o.mu.Unlock()

	o.emails = append(o.emails, email)

	return nil
}

// logBuffer is safe to read while requests are still being logged.
type logBuffer struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (l *logBuffer) Write(line []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.text.Write(line)
}

func (l *logBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.text.String()
}

type app struct {
	t       *testing.T
	url     string
	service *identity.Service
	owner   *pgx.Conn
	outbox  *outbox
	logs    *logBuffer

	mu  sync.Mutex
	now time.Time
}

func (a *app) clock() time.Time {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.now
}

func (a *app) advance(d time.Duration) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.now = a.now.Add(d)
}

func start(t *testing.T) *app {
	t.Helper()

	pg := pgtest.StartMigrated(t)
	a := &app{t: t, owner: pg.Owner(t), outbox: &outbox{}, logs: &logBuffer{}, now: time.Now()}
	logger := slog.New(slog.NewJSONHandler(a.logs, nil))
	database := pg.App(t)

	service, err := identity.New(t.Context(), identity.Options{
		DB: database, Logger: logger, Mailer: a.outbox, PublicURL: "http://app.test", Now: a.clock,
	})
	require.NoError(t, err)

	server := httptest.NewServer(httpapi.New(logger, database, service.Register))

	t.Cleanup(func() {
		server.Close()
		service.Wait(context.Background())
	})

	a.url, a.service = server.URL, service

	return a
}

// lastLink returns the token of the last email to address.
func (a *app) lastLink(address string) string {
	a.t.Helper()
	a.service.Wait(context.Background())
	a.outbox.mu.Lock()
	defer a.outbox.mu.Unlock()

	for _, v := range slices.Backward(a.outbox.emails) {
		if v.To == address {
			_, rest, _ := strings.Cut(v.Text, "#")
			token, _, _ := strings.Cut(rest, "\n")

			return token
		}
	}

	a.t.Fatalf("no email to %s", address)

	return ""
}

func (a *app) exec(sql string, args ...any) {
	a.t.Helper()

	_, err := a.owner.Exec(a.t.Context(), sql, args...)
	require.NoError(a.t, err)
}

// browser is one device with its own cookies.
type browser struct {
	app    *app
	client *http.Client
}

func (a *app) browser() *browser {
	jar, err := cookiejar.New(nil)
	require.NoError(a.t, err)

	return &browser{app: a, client: &http.Client{Jar: jar}}
}

type object = map[string]any

func (b *browser) send(method, path string, body any) (int, object) {
	b.app.t.Helper()

	encoded, err := json.Marshal(body)
	require.NoError(b.app.t, err)

	request, err := http.NewRequestWithContext(b.app.t.Context(), method, b.app.url+path, bytes.NewReader(encoded))
	require.NoError(b.app.t, err)

	response, err := b.client.Do(request)
	require.NoError(b.app.t, err)

	defer func() { _ = response.Body.Close() }()

	text, err := io.ReadAll(response.Body)
	require.NoError(b.app.t, err)

	answer := object{}
	if len(text) > 0 {
		require.NoError(b.app.t, json.Unmarshal(text, &answer), string(text))
	}

	return response.StatusCode, answer
}

func (b *browser) must(status int, method, path string, body any) object {
	b.app.t.Helper()

	got, answer := b.send(method, path, body)
	require.Equal(b.app.t, status, got, "%s %s: %v", method, path, answer)

	return answer
}

func (b *browser) refused(status int, code, method, path string, body any) {
	b.app.t.Helper()
	assert.Equal(b.app.t, code, b.must(status, method, path, body)["code"], "%s %s", method, path)
}

func at[T any](t *testing.T, value any, path ...any) T {
	t.Helper()

	for _, step := range path {
		switch step := step.(type) {
		case string:
			parent, ok := value.(object)
			require.True(t, ok, "%v is not an object", value)

			value = parent[step]
		case int:
			parent, ok := value.([]any)
			require.True(t, ok, "%v is not a list", value)
			require.Greater(t, len(parent), step)

			value = parent[step]
		}
	}

	result, ok := value.(T)
	require.True(t, ok, "%v at %v", value, path)

	return result
}

func (a *app) register(name string) *browser {
	a.t.Helper()

	b := a.browser()
	b.must(http.StatusCreated, http.MethodPost, "/v1/auth/register",
		object{"email": name + "@example.test", "password": password, "display_name": name})

	return b
}

func (b *browser) createCenter(name string) string {
	b.app.t.Helper()

	created := b.must(http.StatusCreated, http.MethodPost, "/v1/organizations", object{"kind": "CENTER", "name": name})

	return "/v1/organizations/" + at[string](b.app.t, created, "organization_id")
}

// hire invites name with role and accepts as a new account.
func (b *browser) hire(org, name, role string) *browser {
	b.app.t.Helper()

	created := b.must(http.StatusCreated, http.MethodPost, org+"/invitations",
		object{"email": name + "@example.test", "role": role})
	hired := b.app.browser()
	hired.must(http.StatusOK, http.MethodPost, "/v1/invitations/accept",
		object{"token": tokenOf(b.app.t, created), "display_name": name, "password": password})

	return hired
}

func tokenOf(t *testing.T, created object) string {
	t.Helper()

	_, token, ok := strings.Cut(at[string](t, created, "link"), "http://app.test/loi-moi#")
	require.True(t, ok)

	return token
}

func (b *browser) staff(org, name string) object {
	b.app.t.Helper()

	list := b.must(http.StatusOK, http.MethodGet, org+"/staff", nil)
	for _, member := range at[[]any](b.app.t, list, "members") {
		if at[string](b.app.t, member, "display_name") == name {
			return at[object](b.app.t, member)
		}
	}

	b.app.t.Fatalf("%s is not listed", name)

	return nil
}

func (b *browser) staffPath(org, name string) string {
	b.app.t.Helper()

	return org + "/staff/" + at[string](b.app.t, b.staff(org, name), "id")
}

func TestSignInAndOut(t *testing.T) {
	t.Parallel()

	a := start(t)
	first := a.register("an")
	me := first.must(http.StatusOK, http.MethodGet, "/v1/me", nil)
	assert.Equal(t, "an@example.test", at[string](t, me, "user", "email"))
	assert.Empty(t, at[[]any](t, me, "memberships"), "a list, not null")

	second := a.browser()
	second.refused(http.StatusUnauthorized, "unauthenticated", http.MethodGet, "/v1/me", nil)

	login := func(email, password string) object { return object{"email": email, "password": password} }
	second.refused(http.StatusUnauthorized, "wrong_credentials", http.MethodPost, "/v1/auth/login", login("an@example.test", "sai"))
	second.refused(http.StatusUnauthorized, "wrong_credentials", http.MethodPost, "/v1/auth/login", login("la@example.test", password))
	second.must(http.StatusOK, http.MethodPost, "/v1/auth/login", login(" AN@Example.test ", password))
	second.must(http.StatusOK, http.MethodGet, "/v1/me", nil)

	second.must(http.StatusNoContent, http.MethodPost, "/v1/auth/logout", nil)
	second.refused(http.StatusUnauthorized, "unauthenticated", http.MethodGet, "/v1/me", nil)
	first.must(http.StatusOK, http.MethodGet, "/v1/me", nil)

	a.exec(`UPDATE identity.users SET disabled_at = now()`)
	first.refused(http.StatusUnauthorized, "unauthenticated", http.MethodGet, "/v1/me", nil)
	second.refused(http.StatusUnauthorized, "wrong_credentials", http.MethodPost, "/v1/auth/login", login("an@example.test", password))

	a.service.Wait(context.Background())
	assert.NotContains(t, a.logs.String(), "example.test", "logs hold no personal data")
}

func TestLogoutEndsTheSessionOnTheServer(t *testing.T) {
	t.Parallel()

	a := start(t)
	b := a.register("an")

	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, a.url+"/v1/me", nil)
	require.NoError(t, err)

	stolen := b.client.Jar.Cookies(request.URL)
	require.Len(t, stolen, 1)
	b.must(http.StatusNoContent, http.MethodPost, "/v1/auth/logout", nil)

	request.AddCookie(stolen[0])

	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)

	defer func() { _ = response.Body.Close() }()

	assert.Equal(t, http.StatusUnauthorized, response.StatusCode)
}

func TestRegisterRefusesBadInput(t *testing.T) {
	t.Parallel()

	a := start(t)
	a.register("an")
	b := a.browser()

	for _, test := range []struct {
		status                      int
		code, email, password, name string
	}{
		{409, "email_taken", "AN@example.test", password, "An"},
		{400, "invalid_email", "an", password, "An"},
		{400, "invalid_email", "An <an2@example.test>", password, "An"},
		{400, "invalid_email", "an@localhost", password, "An"},
		{400, "required", "", password, "An"},
		{400, "required", "b@example.test", password, "  "},
		{400, "invalid_request", "b@example.test", password, "A\x00"},
		{400, "too_long", "b@example.test", password, strings.Repeat("a", 101)},
		{400, "weak_password", "b@example.test", "ngan", "An"},
		{400, "weak_password", "b@example.test", "12345678", "An"},
		{400, "weak_password", "b@example.test", "aaaaaaaaaa", "An"},
		{400, "weak_password", "b@example.test", "B@example.test", "An"},
	} {
		b.refused(test.status, test.code, http.MethodPost, "/v1/auth/register",
			object{"email": test.email, "password": test.password, "display_name": test.name})
	}
}

func TestSessionLastsWhileInUse(t *testing.T) {
	t.Parallel()

	a := start(t)
	b := a.register("an")

	for range 3 {
		a.advance(20 * 24 * time.Hour)
		b.must(http.StatusOK, http.MethodGet, "/v1/me", nil)
	}

	a.advance(31 * 24 * time.Hour)
	b.refused(http.StatusUnauthorized, "unauthenticated", http.MethodGet, "/v1/me", nil)
}

func TestLoginIsRateLimited(t *testing.T) {
	t.Parallel()

	a := start(t)
	a.register("an")
	b := a.browser()
	body := object{"email": "an@example.test", "password": "sai"}

	for range 10 {
		b.refused(http.StatusUnauthorized, "wrong_credentials", http.MethodPost, "/v1/auth/login", body)
	}

	body["password"] = password
	b.refused(http.StatusTooManyRequests, "too_many_attempts", http.MethodPost, "/v1/auth/login", body)
	a.advance(16 * time.Minute)
	b.must(http.StatusOK, http.MethodPost, "/v1/auth/login", body)
}

func TestForgottenPassword(t *testing.T) {
	t.Parallel()

	const fresh = "mat khau moi hon"

	a := start(t)
	b := a.register("an")
	a.service.Wait(context.Background())

	before := len(a.outbox.emails)

	b.must(http.StatusAccepted, http.MethodPost, "/v1/auth/password/forgot", object{"email": "la@example.test"})
	a.service.Wait(context.Background())
	assert.Len(t, a.outbox.emails, before, "the same answer, but nothing is sent")

	forgot := func() string {
		b.must(http.StatusAccepted, http.MethodPost, "/v1/auth/password/forgot", object{"email": "an@example.test"})

		return a.lastLink("an@example.test")
	}
	reset := func(token, password string) object { return object{"token": token, "password": password} }

	late := forgot()

	a.advance(61 * time.Minute)
	b.refused(http.StatusNotFound, "link_invalid", http.MethodPost, "/v1/auth/password/reset", reset(late, fresh))

	older, newer := forgot(), forgot()
	b.refused(http.StatusBadRequest, "weak_password", http.MethodPost, "/v1/auth/password/reset", reset(newer, "an@example.test"))
	b.refused(http.StatusNotFound, "link_invalid", http.MethodPost, "/v1/auth/email/verify", object{"token": newer})
	b.must(http.StatusNoContent, http.MethodPost, "/v1/auth/password/reset", reset(newer, fresh))
	b.refused(http.StatusNotFound, "link_invalid", http.MethodPost, "/v1/auth/password/reset", reset(newer, fresh))
	b.refused(http.StatusNotFound, "link_invalid", http.MethodPost, "/v1/auth/password/reset", reset(older, fresh))

	b.refused(http.StatusUnauthorized, "unauthenticated", http.MethodGet, "/v1/me", nil)

	old := object{"email": "an@example.test", "password": password}
	for range 10 {
		b.refused(http.StatusUnauthorized, "wrong_credentials", http.MethodPost, "/v1/auth/login", old)
	}

	b.refused(http.StatusTooManyRequests, "too_many_attempts", http.MethodPost, "/v1/auth/login", old)
	b.must(http.StatusNoContent, http.MethodPost, "/v1/auth/password/reset", reset(forgot(), fresh))
	me := b.must(http.StatusOK, http.MethodPost, "/v1/auth/login", object{"email": "an@example.test", "password": fresh})
	assert.True(t, at[bool](t, me, "user", "email_verified"), "the link proved the address")
}

func TestVerifyEmail(t *testing.T) {
	t.Parallel()

	a := start(t)
	b := a.register("an")
	first := a.lastLink("an@example.test")
	assert.NotContains(t, a.outbox.emails[0].Text, "Chào an", "a stranger's address may be used: send none of their text")

	b.must(http.StatusAccepted, http.MethodPost, "/v1/auth/email/resend", nil)
	assert.NotEqual(t, first, a.lastLink("an@example.test"))

	a.browser().refused(http.StatusUnauthorized, "unauthenticated", http.MethodPost, "/v1/auth/email/verify", object{"token": first})
	a.register("binh").refused(http.StatusConflict, "wrong_account", http.MethodPost, "/v1/auth/email/verify", object{"token": first})
	b.must(http.StatusNoContent, http.MethodPost, "/v1/auth/email/verify", object{"token": first})
	assert.True(t, at[bool](t, b.must(http.StatusOK, http.MethodGet, "/v1/me", nil), "user", "email_verified"))
}

func TestCreateAndUpdateOrganization(t *testing.T) {
	t.Parallel()

	a := start(t)
	b := a.register("an")
	b.refused(http.StatusBadRequest, "invalid_request", http.MethodPost, "/v1/organizations", object{"kind": "SCHOOL", "name": "A"})
	b.refused(http.StatusBadRequest, "required", http.MethodPost, "/v1/organizations", object{"kind": "CENTER", "name": " "})

	created := b.must(http.StatusCreated, http.MethodPost, "/v1/organizations", object{"kind": "INDIVIDUAL", "name": " Lớp  cô An "})
	assert.Equal(t, "Lớp cô An", created["organization_name"])
	assert.Equal(t, "OWNER", created["role"])
	assert.Contains(t, created["permissions"], "payment.confirm")

	org := "/v1/organizations/" + at[string](t, created, "organization_id")

	var branches int

	require.NoError(t, a.owner.QueryRow(t.Context(),
		`SELECT count(*) FROM identity.branches WHERE is_default AND organization_id = $1`, created["organization_id"]).Scan(&branches))
	assert.Equal(t, 1, branches, "ORG-02")

	invite := object{"email": "chi@example.test", "role": "TEACHER"}
	b.refused(http.StatusConflict, "conflict", http.MethodPost, org+"/invitations", invite)

	updated := b.must(http.StatusOK, http.MethodPatch, org, object{"kind": "CENTER"})
	b.must(http.StatusCreated, http.MethodPost, org+"/invitations", invite)
	assert.Equal(t, "CENTER", updated["organization_kind"])
	assert.Equal(t, "Lớp cô An", updated["organization_name"])
	b.refused(http.StatusConflict, "conflict", http.MethodPatch, org, object{"kind": "INDIVIDUAL"})

	admin := b.hire(org, "admin", "ADMIN")
	admin.refused(http.StatusForbidden, "forbidden", http.MethodPatch, org, object{"name": "X"})
}

// ORG-01, for every route of an organization.
func TestOrganizationsAreIsolated(t *testing.T) {
	t.Parallel()

	a := start(t)
	ours, theirs := a.register("an"), a.register("binh")
	ourOrg, theirOrg := ours.createCenter("A"), theirs.createCenter("B")
	theirs.hire(theirOrg, "chi", "TEACHER")

	member := at[string](t, theirs.staff(theirOrg, "chi"), "id")
	invited := theirs.must(http.StatusCreated, http.MethodPost, theirOrg+"/invitations",
		object{"email": "dung@example.test", "role": "TEACHER"})
	invitation := at[string](t, invited, "invitation", "id")

	for _, request := range []struct {
		method, path string
		body         object
	}{
		{http.MethodPatch, theirOrg, object{"name": "X"}},
		{http.MethodGet, theirOrg + "/staff", nil},
		{http.MethodPatch, theirOrg + "/staff/" + member, object{"status": "REVOKED"}},
		{http.MethodPost, theirOrg + "/invitations", object{"email": "x@example.test", "role": "TEACHER"}},
		{http.MethodDelete, theirOrg + "/invitations/" + invitation, nil},
		// Their IDs under our own organization.
		{http.MethodPatch, ourOrg + "/staff/" + member, object{"status": "REVOKED"}},
		{http.MethodDelete, ourOrg + "/invitations/" + invitation, nil},
		{http.MethodGet, "/v1/organizations/" + uuid.NewString() + "/staff", nil},
		{http.MethodGet, "/v1/organizations/x/staff", nil},
	} {
		ours.refused(http.StatusNotFound, "not_found", request.method, request.path, request.body)
		a.browser().refused(http.StatusUnauthorized, "unauthenticated", request.method, request.path, request.body)
	}

	assert.Len(t, at[[]any](t, ours.must(http.StatusOK, http.MethodGet, ourOrg+"/staff", nil), "members"), 1)
	assert.Equal(t, "ACTIVE", theirs.staff(theirOrg, "chi")["status"])
}

func TestInvitation(t *testing.T) {
	t.Parallel()

	a := start(t)
	owner := a.register("an")
	org := owner.createCenter("Trung tâm A")
	invite := object{"email": "Chi@example.test", "role": "TEACHER"}

	first := owner.must(http.StatusCreated, http.MethodPost, org+"/invitations", invite)
	assert.False(t, at[bool](t, first, "email_queued"), "the owner has not verified their own address")
	owner.must(http.StatusNoContent, http.MethodPost, "/v1/auth/email/verify", object{"token": a.lastLink("an@example.test")})

	second := owner.must(http.StatusCreated, http.MethodPost, org+"/invitations", invite)
	assert.True(t, at[bool](t, second, "email_queued"))

	token := tokenOf(t, second)
	assert.Equal(t, token, a.lastLink("chi@example.test"))

	guest := a.browser()
	guest.refused(http.StatusNotFound, "link_invalid", http.MethodPost, "/v1/invitations/lookup", object{"token": tokenOf(t, first)})
	assert.Equal(t, object{
		"organization_name": "Trung tâm A", "email": "chi@example.test", "role": "TEACHER", "has_account": false,
	}, guest.must(http.StatusOK, http.MethodPost, "/v1/invitations/lookup", object{"token": token}))

	accept := object{"token": token}
	owner.refused(http.StatusConflict, "wrong_account", http.MethodPost, "/v1/invitations/accept", accept)
	guest.refused(http.StatusBadRequest, "required", http.MethodPost, "/v1/invitations/accept", accept)

	me := guest.must(http.StatusOK, http.MethodPost, "/v1/invitations/accept",
		object{"token": token, "display_name": "Chi", "password": password})
	assert.Equal(t, "TEACHER", at[string](t, me, "memberships", 0, "role"))
	assert.False(t, at[bool](t, me, "user", "email_verified"), "the owner has seen the link too")
	guest.refused(http.StatusNotFound, "link_invalid", http.MethodPost, "/v1/invitations/accept", accept)
	owner.refused(http.StatusConflict, "already_member", http.MethodPost, org+"/invitations", invite)
	guest.refused(http.StatusForbidden, "forbidden", http.MethodGet, org+"/staff", nil)

	// Someone who already has an account signs in instead of making another.
	other := a.register("binh")
	otherOrg := other.createCenter("B")
	created := other.must(http.StatusCreated, http.MethodPost, otherOrg+"/invitations", invite)
	accept = object{"token": tokenOf(t, created), "display_name": "Chi", "password": password}
	a.browser().refused(http.StatusConflict, "login_required", http.MethodPost, "/v1/invitations/accept", accept)

	me = guest.must(http.StatusOK, http.MethodPost, "/v1/invitations/accept", accept)
	assert.Len(t, at[[]any](t, me, "memberships"), 2)

	// Withdrawn and expired links.
	created = owner.must(http.StatusCreated, http.MethodPost, org+"/invitations", object{"email": "d@example.test", "role": "TEACHER"})
	owner.must(http.StatusNoContent, http.MethodDelete, org+"/invitations/"+at[string](t, created, "invitation", "id"), nil)
	guest.refused(http.StatusNotFound, "link_invalid", http.MethodPost, "/v1/invitations/lookup", object{"token": tokenOf(t, created)})

	created = owner.must(http.StatusCreated, http.MethodPost, org+"/invitations", object{"email": "d@example.test", "role": "TEACHER"})

	a.exec(`UPDATE identity.invitations SET created_at = now() - interval '8 days', expires_at = now() - interval '1 hour'
		WHERE email = 'd@example.test'`)
	a.browser().refused(http.StatusNotFound, "link_invalid", http.MethodPost, "/v1/invitations/accept",
		object{"token": tokenOf(t, created), "display_name": "D", "password": password})
	assert.True(t, at[bool](t, owner.must(http.StatusOK, http.MethodGet, org+"/staff", nil), "invitations", 0, "expired"))
}

func TestInvitationIsSpentOnce(t *testing.T) {
	t.Parallel()

	const tries = 6

	a := start(t)
	owner := a.register("an")
	org := owner.createCenter("A")

	a.register("chi")

	created := owner.must(http.StatusCreated, http.MethodPost, org+"/invitations", object{"email": "chi@example.test", "role": "TEACHER"})
	chi := a.browser()
	chi.must(http.StatusOK, http.MethodPost, "/v1/auth/login", object{"email": "chi@example.test", "password": password})

	token := tokenOf(t, created)
	results := make(chan int, tries)

	for range tries {
		go func() {
			status, _ := chi.send(http.MethodPost, "/v1/invitations/accept", object{"token": token})
			results <- status
		}()
	}

	accepted := 0

	for range tries {
		if <-results == http.StatusOK {
			accepted++
		}
	}

	assert.Equal(t, 1, accepted)
}

// ORG-03.
func TestRevokedStaffLoseAccessAtOnce(t *testing.T) {
	t.Parallel()

	a := start(t)
	owner := a.register("an")
	org := owner.createCenter("A")
	admin := owner.hire(org, "binh", "ADMIN")
	path := owner.staffPath(org, "binh")

	created := admin.must(http.StatusCreated, http.MethodPost, org+"/invitations", object{"email": "x@example.test", "role": "ADMIN"})
	owner.must(http.StatusOK, http.MethodPatch, path, object{"status": "REVOKED"})

	admin.refused(http.StatusNotFound, "not_found", http.MethodGet, org+"/staff", nil)
	assert.Empty(t, at[[]any](t, admin.must(http.StatusOK, http.MethodGet, "/v1/me", nil), "memberships"))
	a.browser().refused(http.StatusNotFound, "link_invalid", http.MethodPost, "/v1/invitations/lookup", object{"token": tokenOf(t, created)})

	// An invitation sent before they came back must not outlive a second removal.
	stale := owner.must(http.StatusCreated, http.MethodPost, org+"/invitations", object{"email": "binh@example.test", "role": "ADMIN"})
	owner.must(http.StatusOK, http.MethodPatch, path, object{"status": "ACTIVE", "role": "TEACHER"})
	admin.refused(http.StatusNotFound, "link_invalid", http.MethodPost, "/v1/invitations/accept", object{"token": tokenOf(t, stale)})
	admin.refused(http.StatusForbidden, "forbidden", http.MethodGet, org+"/staff", nil)

	// Inviting a former member brings the same membership back.
	owner.must(http.StatusOK, http.MethodPatch, path, object{"status": "REVOKED"})
	created = owner.must(http.StatusCreated, http.MethodPost, org+"/invitations", object{"email": "binh@example.test", "role": "RECEPTIONIST"})
	admin.must(http.StatusOK, http.MethodPost, "/v1/invitations/accept", object{"token": tokenOf(t, created)})
	assert.Equal(t, path, owner.staffPath(org, "binh"))
	assert.Equal(t, "RECEPTIONIST", owner.staff(org, "binh")["role"])

	var changes int

	require.NoError(t, a.owner.QueryRow(t.Context(),
		`SELECT count(*) FROM platform.audit_logs WHERE action = 'membership.update' AND request_id IS NOT NULL`).Scan(&changes))
	assert.Equal(t, 3, changes)
}

// Nobody gives, changes or takes away more than they have.
func TestStaffPermissionsCannotGrow(t *testing.T) {
	t.Parallel()

	a := start(t)
	owner := a.register("an")
	org := owner.createCenter("A")
	admin := owner.hire(org, "binh", "ADMIN")
	owner.hire(org, "ketoan", "ACCOUNTANT")
	owner.hire(org, "chi", "TEACHER")

	pending := owner.must(http.StatusCreated, http.MethodPost, org+"/invitations", object{"email": "kt2@example.test", "role": "ACCOUNTANT"})

	list := admin.must(http.StatusOK, http.MethodGet, org+"/staff", nil)
	assert.Equal(t, []any{"ADMIN", "RECEPTIONIST", "TEACHER"}, list["assignable_roles"], "confirming money needs the owner's delegation")

	for _, name := range []string{"an", "binh", "ketoan"} {
		assert.False(t, at[bool](t, admin.staff(org, name), "editable"), name)
		admin.refused(http.StatusForbidden, "forbidden", http.MethodPatch, admin.staffPath(org, name), object{"status": "REVOKED"})
	}

	chi := admin.staffPath(org, "chi")
	admin.refused(http.StatusForbidden, "forbidden", http.MethodPatch, chi, object{"role": "ACCOUNTANT"})
	admin.refused(http.StatusBadRequest, "invalid_request", http.MethodPatch, chi, object{"role": "OWNER"})
	admin.refused(http.StatusForbidden, "forbidden", http.MethodPost, org+"/invitations", object{"email": "x@example.test", "role": "ACCOUNTANT"})
	admin.refused(http.StatusForbidden, "forbidden", http.MethodPost, org+"/invitations", object{"email": "kt2@example.test", "role": "TEACHER"})
	admin.refused(http.StatusForbidden, "forbidden", http.MethodDelete, org+"/invitations/"+at[string](t, pending, "invitation", "id"), nil)
	a.browser().must(http.StatusOK, http.MethodPost, "/v1/invitations/lookup", object{"token": tokenOf(t, pending)})
	admin.must(http.StatusOK, http.MethodPatch, chi, object{"role": "RECEPTIONIST"})

	a.exec(`UPDATE identity.invitations SET created_at = now() - interval '8 days', expires_at = now() - interval '1 hour'
		WHERE email = 'kt2@example.test'`)
	admin.must(http.StatusCreated, http.MethodPost, org+"/invitations", object{"email": "kt2@example.test", "role": "TEACHER"})

	owner.refused(http.StatusForbidden, "forbidden", http.MethodPatch, owner.staffPath(org, "an"), object{"status": "REVOKED"})

	owner.must(http.StatusOK, http.MethodPatch, owner.staffPath(org, "ketoan"), object{"status": "REVOKED"})
	admin.refused(http.StatusForbidden, "forbidden", http.MethodPost, org+"/invitations", object{"email": "ketoan@example.test", "role": "TEACHER"})

	a.exec(`UPDATE identity.memberships m
		SET extra_permissions = '{payment.confirm,payment.refund,expense.manage,finance.report}' WHERE role = 'ADMIN'`)

	list = admin.must(http.StatusOK, http.MethodGet, org+"/staff", nil)
	assert.Contains(t, list["assignable_roles"], "ACCOUNTANT", "the owner delegated")
}

func TestSuspendedOrganizationIsClosed(t *testing.T) {
	t.Parallel()

	a := start(t)
	owner := a.register("an")
	org := owner.createCenter("A")
	created := owner.must(http.StatusCreated, http.MethodPost, org+"/invitations", object{"email": "x@example.test", "role": "TEACHER"})

	a.exec(`UPDATE identity.organizations SET suspended_at = now()`)

	assert.True(t, at[bool](t, owner.must(http.StatusOK, http.MethodGet, "/v1/me", nil), "memberships", 0, "suspended"))
	owner.refused(http.StatusForbidden, "organization_suspended", http.MethodGet, org+"/staff", nil)
	owner.refused(http.StatusForbidden, "organization_suspended", http.MethodPatch, org, object{"name": "B"})
	a.browser().refused(http.StatusNotFound, "link_invalid", http.MethodPost, "/v1/invitations/lookup", object{"token": tokenOf(t, created)})
}

// The application's own login finds an invitation only by its token.
func TestInvitationsAreHiddenWithoutTheToken(t *testing.T) {
	t.Parallel()

	a := start(t)
	owner := a.register("an")
	org := owner.createCenter("A")
	owner.must(http.StatusCreated, http.MethodPost, org+"/invitations", object{"email": "x@example.test", "role": "TEACHER"})

	tx, err := a.owner.Begin(t.Context())
	require.NoError(t, err)

	defer func() { _ = tx.Rollback(context.WithoutCancel(t.Context())) }()

	_, err = tx.Exec(t.Context(), `SET LOCAL ROLE vietedu_app`)
	require.NoError(t, err)

	for _, table := range []string{"identity.invitations", "identity.organizations"} {
		var count int

		require.NoError(t, tx.QueryRow(t.Context(), `SELECT count(*) FROM `+table).Scan(&count))
		assert.Zero(t, count, table)
	}
}
