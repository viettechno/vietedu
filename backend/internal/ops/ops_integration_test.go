//go:build integration

package ops_test

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // G505: what RFC 6238 and authenticator apps use.
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/viettechno/vietedu/backend/internal/finance"
	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/learning"
	"github.com/viettechno/vietedu/backend/internal/ops"
	"github.com/viettechno/vietedu/backend/internal/platform/db/pgtest"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/subscription"
)

const (
	password = "mat khau du dai" //nolint:gosec // G101: only for tests.
	site     = "http://ops.test"
	reason   = "Khách báo điểm danh sai"

	adminGroup, supportGroup = "Quản trị hệ thống", "Hỗ trợ khách hàng"
)

type (
	object = map[string]any
	list   = []any
)

// app is both servers on one database, as in production.
type app struct {
	t        *testing.T
	pg       *pgtest.Postgres
	owner    *pgx.Conn // past row-level security
	url      string    // the admin site
	centers  string    // the server for centers and parents
	log      *logBuffer
	ahead    atomic.Int64 // seconds that the clock of the admin site is ahead
	accounts int
}

type logBuffer struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (b *logBuffer) Write(line []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.text.Write(line)
}

func (b *logBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.text.String()
}

func start(t *testing.T) *app {
	t.Helper()

	pg := pgtest.StartMigrated(t)
	a := &app{t: t, pg: pg, owner: pg.Owner(t), log: &logBuffer{}}
	logger := slog.New(slog.NewJSONHandler(a.log, &slog.HandlerOptions{Level: slog.LevelDebug}))

	database := pg.App(t)
	accounts, err := identity.New(t.Context(), identity.Options{
		DB: database, Logger: logger, PublicURL: "http://app.test", Plans: subscription.NewRules(nil),
	})
	require.NoError(t, err)

	money := finance.New(finance.Options{DB: database, Logger: logger, Accounts: accounts})
	classes := learning.New(learning.Options{DB: database, Logger: logger, Accounts: accounts, Billing: money})
	centers := httptest.NewServer(httpapi.New(logger, database, accounts.Register, classes.Register, money.Register))
	t.Cleanup(centers.Close)

	internal := pg.Ops(t)
	service, err := ops.New(t.Context(), ops.Options{
		DB: internal, Logger: logger, Finance: finance.New(finance.Options{DB: internal, Logger: logger}),
		PublicURL: site, TOTPKey: make([]byte, 32), Now: a.now,
	})
	require.NoError(t, err)

	server := httptest.NewServer(httpapi.New(logger, internal, service.Register))
	t.Cleanup(server.Close)

	a.url, a.centers = server.URL, centers.URL

	return a
}

func (a *app) now() time.Time { return time.Now().Add(time.Duration(a.ahead.Load()) * time.Second) }

// later moves the clock of the admin site. The database keeps its own.
func (a *app) later(by time.Duration) { a.ahead.Add(int64(by.Seconds())) }

func (a *app) scan(into any, sql string, args ...any) {
	a.t.Helper()
	require.NoError(a.t, a.owner.QueryRow(a.t.Context(), sql, args...).Scan(into))
}

func (a *app) exec(sql string, args ...any) {
	a.t.Helper()

	_, err := a.owner.Exec(a.t.Context(), sql, args...)
	require.NoError(a.t, err)
}

// browser keeps the cookies of one person on one of the servers.
type browser struct {
	app    *app
	client *http.Client
	url    string

	id, email, secret string // of a member of staff
	setupCode         string // the code that finished the setup
}

func (a *app) browser(url string) *browser {
	a.t.Helper()

	jar, err := cookiejar.New(nil)
	require.NoError(a.t, err)

	return &browser{app: a, client: &http.Client{Jar: jar}, url: url}
}

func (b *browser) send(method, path string, body any) (int, []byte) {
	b.app.t.Helper()

	encoded, err := json.Marshal(body)
	require.NoError(b.app.t, err)

	request, err := http.NewRequestWithContext(b.app.t.Context(), method, b.url+path, bytes.NewReader(encoded))
	require.NoError(b.app.t, err)

	response, err := b.client.Do(request)
	require.NoError(b.app.t, err)

	defer func() { _ = response.Body.Close() }()

	answer, err := io.ReadAll(response.Body)
	require.NoError(b.app.t, err)

	return response.StatusCode, answer
}

func (b *browser) must(status int, method, path string, body any) object {
	b.app.t.Helper()

	got, answer := b.send(method, path, body)
	require.Equal(b.app.t, status, got, "%s %s: %s", method, path, answer)

	decoded := object{}
	if len(answer) > 0 {
		require.NoError(b.app.t, json.Unmarshal(answer, &decoded))
	}

	return decoded
}

func (b *browser) get(path string) object {
	b.app.t.Helper()

	return b.must(http.StatusOK, http.MethodGet, path, nil)
}

func (b *browser) refused(status int, code, method, path string, body any) {
	b.app.t.Helper()
	assert.Equal(b.app.t, code, b.must(status, method, path, body)["code"], "%s %s", method, path)
}

func text(value any) string { return fmt.Sprint(value) }

func items(value any) []object {
	found := []object{}
	for _, item := range value.(list) { //nolint:forcetypeassert,errcheck // A test may panic.
		found = append(found, item.(object)) //nolint:forcetypeassert,errcheck // A test may panic.
	}

	return found
}

// code is what an authenticator app shows, written apart from the server's own.
func (a *app) code(secret string) string {
	a.t.Helper()

	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	require.NoError(a.t, err)

	mac := hmac.New(sha1.New, key)
	require.NoError(a.t, binary.Write(mac, binary.BigEndian, a.now().Unix()/30))
	sum := mac.Sum(nil)

	return fmt.Sprintf("%06d", binary.BigEndian.Uint32(sum[sum[19]&15:])&0x7fffffff%1_000_000)
}

func tokenOf(link any) string {
	_, token, _ := strings.Cut(text(link), "#")

	return token
}

// setUp opens a link and finishes it in a new browser.
func (a *app) setUp(link any) *browser {
	a.t.Helper()

	b := a.browser(a.url)
	shown := b.must(http.StatusOK, http.MethodPost, "/v1/setup/lookup", object{"token": tokenOf(link)})
	b.secret, b.email = text(shown["secret"]), text(shown["email"])
	b.setupCode = a.code(b.secret)
	me := b.must(http.StatusOK, http.MethodPost, "/v1/setup",
		object{"token": tokenOf(link), "password": password, "code": b.setupCode})
	b.id = text(me["staff"].(object)["id"]) //nolint:forcetypeassert,errcheck // A test may panic.

	return b
}

func (a *app) admin() *browser {
	a.t.Helper()

	link, err := ops.CreateAdmin(a.t.Context(), a.pg.OwnerURL(), site, "admin@example.test", "Quản trị")
	require.NoError(a.t, err)
	require.True(a.t, strings.HasPrefix(link, site+"/thiet-lap#"), link)

	return a.setUp(link)
}

// hire adds someone to groups, by name, and sets their account up.
func (b *browser) hire(name string, groups ...string) *browser {
	b.app.t.Helper()

	return b.app.setUp(b.invite(name, groups...)["link"])
}

func (b *browser) invite(name string, groups ...string) object {
	b.app.t.Helper()

	ids := list{}
	for _, group := range groups {
		ids = append(ids, b.app.group(group))
	}

	return b.must(http.StatusCreated, http.MethodPost, "/v1/staff",
		object{"email": name + "@example.test", "display_name": name, "group_ids": ids})
}

func (a *app) group(name string) string {
	a.t.Helper()

	var id string

	a.scan(&id, `SELECT id::text FROM ops.groups WHERE name = $1`, name)

	return id
}

func (a *app) role(code string) string {
	a.t.Helper()

	var id string

	a.scan(&id, `SELECT id::text FROM ops.roles WHERE code = $1`, code)

	return id
}

// lead makes a role that manages staff and groups, and may support customers.
func (a *app) lead() string {
	a.t.Helper()
	a.exec(`WITH r AS (INSERT INTO ops.roles (code, name) VALUES ('LEAD', 'Trưởng nhóm') RETURNING id),
		g AS (INSERT INTO ops.groups (name) VALUES ('Trưởng nhóm') RETURNING id),
		x AS (INSERT INTO ops.group_roles (group_id, role_id) SELECT g.id, r.id FROM g, r)
		INSERT INTO ops.role_permissions SELECT r.id, p FROM r, unnest(ARRAY[
			'staff.manage', 'group.manage', 'organization.view', 'support.view_learning', 'support.view_finance']) p`)

	return "Trưởng nhóm"
}

func (b *browser) login(password, code string) (int, []byte) {
	b.app.t.Helper()

	return b.send(http.MethodPost, "/v1/auth/login", object{"email": b.email, "password": password, "code": code})
}

func (a *app) logged(action string) int {
	a.t.Helper()

	var count int

	a.scan(&count, `SELECT count(*) FROM ops.audit_logs WHERE action = $1`, action)

	return count
}

func TestSignIn(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.admin()
	assert.Len(t, admin.get("/v1/me")["permissions"], 11)

	other := a.browser(a.url)
	other.email = "ADMIN@example.test"
	other.refused(http.StatusUnauthorized, "unauthenticated", http.MethodGet, "/v1/me", nil)

	// Whatever is wrong, the answer is the same. A code works once, also the one
	// that finished the setup.
	wrong := func(password, code string) {
		t.Helper()

		status, answer := other.login(password, code)
		assert.Equal(t, http.StatusUnauthorized, status)
		assert.JSONEq(t, `{"code":"wrong_credentials"}`, string(answer))
	}

	wrong(password, admin.setupCode)
	a.later(30 * time.Second)
	wrong(password, "")
	wrong(password, "000000x")
	wrong("mat khau khac", a.code(admin.secret))

	fresh := a.code(admin.secret)
	status, _ := other.login(password, fresh[:3]+" "+fresh[3:])
	assert.Equal(t, http.StatusOK, status)
	other.get("/v1/me")
	wrong(password, fresh)

	unknown := a.browser(a.url)
	unknown.email = "ai-do@example.test"
	status, answer := unknown.login(password, fresh)
	assert.Equal(t, http.StatusUnauthorized, status)
	assert.JSONEq(t, `{"code":"wrong_credentials"}`, string(answer))
	assert.Equal(t, 6, a.logged("staff.login_failed"))
	assert.Equal(t, 2, a.logged("staff.login"))

	// Signing out ends one device. Sessions last a working day, however much they are used.
	other.must(http.StatusNoContent, http.MethodPost, "/v1/auth/logout", nil)
	other.refused(http.StatusUnauthorized, "unauthenticated", http.MethodGet, "/v1/me", nil)
	admin.get("/v1/me")
	a.later(12 * time.Hour)
	admin.refused(http.StatusUnauthorized, "unauthenticated", http.MethodGet, "/v1/me", nil)

	for _, private := range []string{"@example", password, "ai-do", admin.secret} {
		assert.NotContains(t, a.log.String(), private)
	}
}

// Whoever has the password must not get to try all the codes, from however many addresses.
func TestCodesCannotBeGuessed(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.admin()
	a.later(time.Minute)

	for range 10 {
		status, _ := admin.login(password, "")
		require.Equal(t, http.StatusUnauthorized, status)
	}

	// The limit per address would answer 429, and is over sooner.
	a.later(16 * time.Minute)

	status, answer := admin.login(password, a.code(admin.secret))
	assert.Equal(t, http.StatusUnauthorized, status)
	assert.JSONEq(t, `{"code":"wrong_credentials"}`, string(answer))

	a.later(time.Hour)

	status, _ = admin.login(password, a.code(admin.secret))
	assert.Equal(t, http.StatusOK, status)

	noticed := func() []int {
		var right, all int

		a.scan(&all, `SELECT count(*) FROM ops.audit_logs WHERE action = 'staff.login_failed'`)
		a.scan(&right, `SELECT count(*) FROM ops.audit_logs WHERE action = 'staff.login_failed' AND (details->>'password_right')::boolean`)

		return []int{right, all}
	}
	assert.Equal(t, []int{11, 11}, noticed())

	// A wrong password and an unknown email are not the same news.
	_, _ = admin.login("mat khau sai", a.code(admin.secret))
	_, _ = a.browser(a.url).send(http.MethodPost, "/v1/auth/login",
		object{"email": "la@example.test", "password": password, "code": "000000"})

	assert.Equal(t, []int{11, 13}, noticed())
}

// A reset gives the account back at once, also after somebody has tried many codes.
func TestResetEndsTheWaitForCodes(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.admin()
	mai := admin.hire("mai")

	for range 9 {
		_, _ = mai.login(password, "")
	}

	a.later(16 * time.Minute)

	for range 2 {
		_, _ = mai.login(password, "")
	}

	mai = a.setUp(admin.must(http.StatusCreated, http.MethodPost, "/v1/staff/"+mai.id+"/setup-link", nil)["link"])

	a.later(time.Minute)

	status, _ := mai.login(password, a.code(mai.secret))
	assert.Equal(t, http.StatusOK, status)
}

// during runs change while someone's row is locked and act waits for it.
func (a *app) during(staff any, change string, act func()) {
	a.t.Helper()

	tx, err := a.pg.Owner(a.t).Begin(a.t.Context())
	require.NoError(a.t, err)

	_, err = tx.Exec(a.t.Context(), `SELECT FROM ops.staff_users WHERE id = $1 FOR UPDATE`, staff)
	require.NoError(a.t, err)

	var group sync.WaitGroup

	group.Go(act)

	require.Eventually(a.t, func() bool {
		var waiting bool

		a.scan(&waiting, `SELECT EXISTS (SELECT FROM pg_stat_activity WHERE wait_event_type = 'Lock')`)

		return waiting
	}, 10*time.Second, 10*time.Millisecond)

	_, err = tx.Exec(a.t.Context(), change, staff)
	require.NoError(a.t, err)
	require.NoError(a.t, tx.Commit(a.t.Context()))
	group.Wait()
}

func TestLinksWhileOthersChangeTheAccount(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.admin()
	lead := admin.hire("truong", a.lead())
	lan := lead.invite("lan")
	visitor := a.browser(a.url)
	token := tokenOf(lan["link"])
	secret := text(visitor.must(http.StatusOK, http.MethodPost, "/v1/setup/lookup", object{"token": token})["secret"])

	// The lead may not finish the setup of someone who has just become an administrator.
	a.during(lan["id"], `INSERT INTO ops.group_members (group_id, staff_id)
		SELECT id, $1 FROM ops.groups WHERE name = 'Quản trị hệ thống'`, func() {
		status, answer := visitor.send(http.MethodPost, "/v1/setup",
			object{"token": token, "password": password, "code": a.code(secret)})
		assert.Equal(t, http.StatusNotFound, status, string(answer))
	})

	// No link for an account that is being locked: it would work after unlocking.
	mai := admin.hire("mai")
	a.during(mai.id, `UPDATE ops.staff_users SET disabled_at = now() WHERE id = $1`, func() {
		status, answer := admin.send(http.MethodPost, "/v1/staff/"+mai.id+"/setup-link", nil)
		assert.Equal(t, http.StatusConflict, status, string(answer))
	})
}

func TestOneLinkWorks(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.admin()
	mai := admin.invite("mai")
	path := fmt.Sprintf("/v1/staff/%v/setup-link", mai["id"])

	var group sync.WaitGroup

	for range 5 {
		group.Go(func() {
			status, _ := admin.send(http.MethodPost, path, nil)
			assert.Equal(t, http.StatusCreated, status)
		})
	}

	group.Wait()

	open := func() int {
		var count int

		a.scan(&count, `SELECT count(*) FROM ops.staff_links WHERE staff_id = $1 AND ended_at IS NULL`, mai["id"])

		return count
	}
	assert.Equal(t, 1, open())

	link := admin.must(http.StatusCreated, http.MethodPost, path, nil)["link"]

	a.exec(`INSERT INTO ops.staff_links (token_hash, staff_id, expires_at) VALUES ('other', $1, now() + interval '1 day')`, mai["id"])
	a.setUp(link)
	assert.Zero(t, open(), "setting up ends every link")
}

// Of requests that send the same code at once, one gets in.
func TestCodeWorksOnceConcurrently(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.admin()

	a.later(time.Minute)

	code := a.code(admin.secret)

	var (
		group sync.WaitGroup
		in    atomic.Int32
	)

	for range 5 {
		group.Go(func() {
			if status, _ := admin.login(password, code); status == http.StatusOK {
				in.Add(1)
			}
		})
	}

	group.Wait()
	assert.EqualValues(t, 1, in.Load())
}

func TestSetupLink(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.admin()
	invited := admin.invite("mai", supportGroup)
	assert.Equal(t, "INVITED", invited["status"])

	body := func(link any, password, code string) object {
		return object{"token": tokenOf(link), "password": password, "code": code}
	}
	visitor := a.browser(a.url)
	lookup := func(link any) string {
		t.Helper()

		return text(visitor.must(http.StatusOK, http.MethodPost, "/v1/setup/lookup", object{"token": tokenOf(link)})["secret"])
	}
	invalid := func(link any) {
		t.Helper()
		visitor.refused(http.StatusNotFound, "link_invalid", http.MethodPost, "/v1/setup/lookup", object{"token": tokenOf(link)})
		visitor.refused(http.StatusNotFound, "link_invalid", http.MethodPost, "/v1/setup", body(link, password, "000000"))
	}

	// Whoever made the link may have opened it first: that secret is worth nothing after.
	early := lookup(invited["link"])
	secret := lookup(invited["link"])
	assert.NotEqual(t, early, secret)

	visitor.refused(http.StatusBadRequest, "wrong_code", http.MethodPost, "/v1/setup", body(invited["link"], password, a.code(early)))
	visitor.refused(http.StatusBadRequest, "weak_password", http.MethodPost, "/v1/setup", body(invited["link"], "ngan", a.code(secret)))
	visitor.refused(http.StatusBadRequest, "weak_password", http.MethodPost, "/v1/setup", body(invited["link"], "mai@example.test", a.code(secret)))
	visitor.must(http.StatusOK, http.MethodPost, "/v1/setup", body(invited["link"], password, a.code(secret)))
	visitor.get("/v1/me")
	invalid(invited["link"])

	// A new link for someone who lost their phone: the old login works until it is used.
	path := fmt.Sprintf("/v1/staff/%v/setup-link", invited["id"])
	first := admin.must(http.StatusCreated, http.MethodPost, path, nil)
	second := admin.must(http.StatusCreated, http.MethodPost, path, nil)

	invalid(first["link"])
	visitor.get("/v1/me")
	a.setUp(second["link"])
	visitor.refused(http.StatusUnauthorized, "unauthenticated", http.MethodGet, "/v1/me", nil)

	third := admin.must(http.StatusCreated, http.MethodPost, path, nil)

	a.exec(`UPDATE ops.staff_links SET expires_at = now() - interval '1 second' WHERE ended_at IS NULL`)
	invalid(third["link"])

	// Locking the account ends its links for good.
	fourth := admin.must(http.StatusCreated, http.MethodPost, path, nil)
	member := fmt.Sprintf("/v1/staff/%v", invited["id"])
	admin.must(http.StatusOK, http.MethodPatch, member, object{"disabled": true})
	admin.refused(http.StatusConflict, "conflict", http.MethodPost, path, nil)
	admin.must(http.StatusOK, http.MethodPatch, member, object{"disabled": false})
	invalid(fourth["link"])
	invalid("#")
	assert.NotContains(t, a.log.String(), tokenOf(second["link"]))
}

// ADM-05: nobody gets more than they have, neither by groups nor by links.
func TestNoEscalation(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.admin()
	lead := admin.hire("truong", a.lead())
	member := func(group, staff string) string {
		return "/v1/groups/" + a.group(group) + "/members/" + staff
	}

	lead.refused(http.StatusForbidden, "forbidden", http.MethodPut, member(adminGroup, lead.id), nil)
	lead.refused(http.StatusForbidden, "forbidden", http.MethodDelete, member(adminGroup, admin.id), nil)
	lead.refused(http.StatusForbidden, "forbidden", http.MethodPost, "/v1/staff",
		object{"email": "x@example.test", "display_name": "X", "group_ids": list{a.group(adminGroup)}})
	lead.refused(http.StatusForbidden, "forbidden", http.MethodPost, "/v1/staff/"+admin.id+"/setup-link", nil)
	lead.refused(http.StatusForbidden, "forbidden", http.MethodPatch, "/v1/staff/"+admin.id, object{"disabled": true})
	lead.refused(http.StatusForbidden, "forbidden", http.MethodGet, "/v1/audit-logs", nil)

	var count int

	a.scan(&count, `SELECT count(*) FROM ops.staff_users WHERE email = 'x@example.test'`)
	assert.Zero(t, count, "all of it or nothing")

	lead.must(http.StatusCreated, http.MethodPost, "/v1/groups", object{"name": "Mới", "description": ""})
	lead.refused(http.StatusConflict, "group_name_taken", http.MethodPost, "/v1/groups", object{"name": "Mới", "description": ""})

	roles := "/v1/groups/" + a.group("Mới") + "/roles/"
	lead.refused(http.StatusForbidden, "forbidden", http.MethodPut, roles+a.role("SYSTEM_ADMIN"), nil)
	lead.refused(http.StatusBadRequest, "invalid_choice", http.MethodPut, roles+a.role("ACCOUNTANT"), nil)
	lead.refused(http.StatusNotFound, "not_found", http.MethodPut, roles+a.group("Mới"), nil)
	lead.must(http.StatusOK, http.MethodPut, roles+a.role("SUPPORT"), nil)

	for _, role := range items(lead.get("/v1/groups")["roles"]) {
		assert.Equal(t, role["code"] == "SUPPORT", role["assignable"], role["code"])
	}

	// A link outlives neither the permission of its maker nor what the account became.
	invited := lead.invite("lan")
	link := object{"token": tokenOf(invited["link"])}
	visitor := a.browser(a.url)
	visitor.must(http.StatusOK, http.MethodPost, "/v1/setup/lookup", link)
	admin.must(http.StatusOK, http.MethodPut, member(adminGroup, text(invited["id"])), nil)
	visitor.refused(http.StatusNotFound, "link_invalid", http.MethodPost, "/v1/setup/lookup", link)
	admin.must(http.StatusOK, http.MethodDelete, member(adminGroup, text(invited["id"])), nil)
	visitor.must(http.StatusOK, http.MethodPost, "/v1/setup/lookup", link)
	admin.must(http.StatusOK, http.MethodPatch, "/v1/staff/"+lead.id, object{"disabled": true})
	visitor.refused(http.StatusNotFound, "link_invalid", http.MethodPost, "/v1/setup/lookup", link)

	admin.refused(http.StatusConflict, "email_taken", http.MethodPost, "/v1/staff",
		object{"email": "LAN@example.test", "display_name": "X", "group_ids": list{}})
}

// ADM-03: permissions add up and are gone at the next request. ADM-06: one administrator stays.
func TestGroupsTakeEffectAtOnce(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.admin()
	mai := admin.hire("mai")
	member := "/v1/groups/" + a.group(supportGroup) + "/members/" + mai.id

	assert.Empty(t, mai.get("/v1/me")["permissions"])
	mai.refused(http.StatusForbidden, "forbidden", http.MethodGet, "/v1/organizations", nil)
	admin.must(http.StatusOK, http.MethodPut, member, nil)
	admin.must(http.StatusOK, http.MethodPut, member, nil)
	assert.Equal(t, 1, a.logged("group.add_member"), "doing it again changes nothing")

	added := items(admin.get("/v1/audit-logs")["entries"])[0]
	assert.Equal(t, list{supportGroup, "mai"}, list{added["subject_name"], added["object_name"]})
	assert.Equal(t, list{"organization.view", "support.view_finance", "support.view_learning"}, mai.get("/v1/me")["permissions"])
	mai.get("/v1/organizations")

	for _, path := range []string{"/v1/staff", "/v1/groups", "/v1/audit-logs"} {
		mai.refused(http.StatusForbidden, "forbidden", http.MethodGet, path, nil)
	}

	admin.must(http.StatusOK, http.MethodDelete, member, nil)
	admin.refused(http.StatusNotFound, "not_found", http.MethodDelete, member, nil)
	mai.refused(http.StatusForbidden, "forbidden", http.MethodGet, "/v1/organizations", nil)

	self := "/v1/groups/" + a.group(adminGroup)
	admin.refused(http.StatusConflict, "last_admin", http.MethodDelete, self+"/members/"+admin.id, nil)
	admin.refused(http.StatusConflict, "last_admin", http.MethodDelete, self+"/roles/"+a.role("SYSTEM_ADMIN"), nil)
	admin.refused(http.StatusConflict, "last_admin", http.MethodPatch, "/v1/staff/"+admin.id, object{"disabled": true})

	// Someone who has not set up their account cannot take over yet.
	admin.invite("lan", adminGroup)
	admin.refused(http.StatusConflict, "last_admin", http.MethodDelete, self+"/members/"+admin.id, nil)

	// With a second one, the first may leave.
	admin.must(http.StatusOK, http.MethodPut, self+"/members/"+mai.id, nil)
	admin.must(http.StatusOK, http.MethodDelete, self+"/members/"+admin.id, nil)
	admin.refused(http.StatusForbidden, "forbidden", http.MethodGet, "/v1/staff", nil)
	mai.must(http.StatusOK, http.MethodPatch, "/v1/staff/"+admin.id, object{"disabled": true})
	admin.refused(http.StatusUnauthorized, "unauthenticated", http.MethodGet, "/v1/me", nil)
}

func TestCreateAdmin(t *testing.T) {
	t.Parallel()

	a := start(t)
	create := func(email, name string) (string, error) {
		return ops.CreateAdmin(t.Context(), a.pg.OwnerURL(), site, email, name)
	}

	admin := a.admin()

	_, err := create("khong-phai-email", "X")
	require.Error(t, err)
	_, err = create("x@example.test", " ")
	require.Error(t, err)

	// Again for the same person: a way back in for who lost their phone.
	link, err := create("Admin@Example.test", "Tên khác")
	require.NoError(t, err)

	back := a.setUp(link)
	assert.Equal(t, admin.id, back.id)
	admin.refused(http.StatusUnauthorized, "unauthenticated", http.MethodGet, "/v1/me", nil)

	mai := back.hire("mai", adminGroup)
	back.must(http.StatusOK, http.MethodPatch, "/v1/staff/"+mai.id, object{"disabled": true})

	_, err = create("mai@example.test", "Mai")
	require.ErrorContains(t, err, "locked")
	assert.Equal(t, 2, a.logged("staff.create_admin"))
}

// center is an organization with a class, a marked lesson and an unpaid month.
type center struct {
	owner, parent                *browser
	id, path, class, session, an string
}

func (a *app) center(name string) center {
	a.t.Helper()

	register := func(name string) *browser {
		a.accounts++

		b := a.browser(a.centers)
		b.must(http.StatusCreated, http.MethodPost, "/v1/auth/register", object{
			"email": fmt.Sprintf("nguoi%d@example.test", a.accounts), "password": password, "display_name": name,
		})

		return b
	}

	c := center{owner: register("Cô Chủ"), parent: register("Mẹ An")}
	p := c.owner
	c.id = text(p.must(http.StatusCreated, http.MethodPost, "/v1/organizations", object{"kind": "CENTER", "name": name})["organization_id"])
	c.path = "/v1/organizations/" + c.id
	month := time.Now().UTC().AddDate(0, 0, -time.Now().UTC().Day()-9)
	starts := month.Format(time.DateOnly)

	student := p.must(http.StatusCreated, http.MethodPost, c.path+"/students", object{
		"full_name": "An " + name, "birth_date": "2012-03-04", "address": "12 Ngõ Kín",
		"guardian": object{"full_name": "Mẹ Kín", "relation": "MOTHER", "phone": "0911222333", "email": ""},
	})
	c.an = text(student["id"])
	c.class = text(p.must(http.StatusCreated, http.MethodPost, c.path+"/classes",
		object{"name": "Lớp " + name, "subject": "Toán", "teachers": list{}})["id"])
	policy := p.must(http.StatusCreated, http.MethodPost, c.path+"/tuition-policies",
		object{"name": "Tháng", "method": "MONTHLY", "terms": object{"amount": 500_000, "monthly_due": "START"}})
	p.must(http.StatusOK, http.MethodPut, c.path+"/classes/"+c.class+"/tuition", object{"policy_id": policy["id"], "period_day": 1})
	p.must(http.StatusCreated, http.MethodPost, c.path+"/classes/"+c.class+"/enrollments", object{"student_ids": list{c.an}, "starts_on": starts})
	a.scan(&c.session, `
		INSERT INTO learning.class_sessions (organization_id, branch_id, class_id, planned_date, planned_time, starts_at, ends_at)
		SELECT organization_id, branch_id, id, $2::date, '18:00', $2::date + interval '11 hours', $2::date + interval '12.5 hours'
		FROM learning.classes WHERE id = $1 RETURNING id::text`, c.class, starts)

	sheet := c.path + "/sessions/" + c.session + "/attendance"
	p.must(http.StatusOK, http.MethodPost, sheet, object{"reason": "Bù", "marks": list{object{
		"student_id": c.an, "status": "PRESENT", "version": items(p.get(sheet)["students"])[0]["version"],
	}}})

	months := c.path + "/tuition-months/" + month.Format("2006-01")
	p.must(http.StatusOK, http.MethodPost, months+"/issue", object{
		"revision": p.get(months)["revision"], "due_on": time.Now().AddDate(0, 0, 7).Format(time.DateOnly), "excluded": list{},
	})

	guardian := items(student["guardians"])[0]
	link := p.must(http.StatusCreated, http.MethodPost,
		fmt.Sprintf("%s/students/%s/guardians/%v/invitation", c.path, c.an, guardian["id"]), nil)["link"]
	c.parent.must(http.StatusNoContent, http.MethodPost, "/v1/guardian-invitations/accept",
		object{"token": tokenOf(link), "contact": "0911222333"})

	return c
}

func (b *browser) open(c center, scope string) string {
	b.app.t.Helper()

	return "/v1/support-accesses/" + text(b.must(http.StatusCreated, http.MethodPost, c.path+"/support-accesses",
		object{"scope": scope, "reason": reason})["id"])
}

// Support staff see a debt from before the center used VietClass, and what it is for.
func TestSupportSeesOpeningDebt(t *testing.T) {
	t.Parallel()

	a := start(t)
	one := a.center("Sao Mai")
	one.owner.must(http.StatusCreated, http.MethodPost, one.path+"/opening-debts", object{
		"due_on": time.Now().UTC().Format(time.DateOnly), "debts": list{object{"student_id": one.an, "amount": 300_000, "note": "Tiền sách"}},
	})

	admin := a.admin()
	money := admin.open(one, "FINANCE")

	assert.EqualValues(t, 800_000, items(admin.get(money + "/students")["students"])[0]["owed"])

	for _, charge := range items(admin.get(money + "/students/" + one.an)["charges"]) {
		of, ok := charge["calculation"].(object)
		require.True(t, ok)

		if of["method"] == "OPENING" {
			assert.Equal(t, "Tiền sách", of["note"])
			assert.EqualValues(t, 300_000, charge["owed"])

			return
		}
	}

	t.Error("no opening debt")
}

// ADM-01 and ADM-02: data only through one's own open access, each look logged.
func TestSupportAccess(t *testing.T) {
	t.Parallel()

	a := start(t)
	one, two := a.center("Sao Mai"), a.center("Ánh Dương")
	admin := a.admin()
	mai := admin.hire("mai", supportGroup)

	for code, body := range map[string]object{
		"reason_too_short": {"scope": "LEARNING", "reason": "  ngắn quá "},
		"invalid_choice":   {"scope": "ALL", "reason": reason},
		"too_long":         {"scope": "LEARNING", "reason": strings.Repeat("a", 501)},
	} {
		admin.refused(http.StatusBadRequest, code, http.MethodPost, one.path+"/support-accesses", body)
	}

	learn, money := mai.open(one, "LEARNING"), mai.open(one, "FINANCE")

	class := mai.get(learn + "/classes/" + one.class)
	assert.Equal(t, "Lớp Sao Mai", class["name"])
	require.Len(t, items(class["enrollments"]), 1)
	require.Len(t, items(class["sessions"]), 1)
	assert.EqualValues(t, 1, items(class["sessions"])[0]["marked"])
	assert.Len(t, items(mai.get(learn + "/classes")["classes"]), 1)

	sheet := mai.get(learn + "/sessions/" + one.session)
	assert.Equal(t, "PRESENT", items(sheet["students"])[0]["status"])

	debts := items(mai.get(money + "/students")["students"])
	require.Len(t, debts, 1)
	assert.EqualValues(t, 500_000, debts[0]["owed"])

	tuition := mai.get(money + "/students/" + one.an)
	require.Len(t, items(tuition["charges"]), 1)
	assert.EqualValues(t, 500_000, items(tuition["charges"])[0]["owed"])
	assert.EqualValues(t, 500_000, items(tuition["statements"])[0]["owed"])
	assert.Empty(t, tuition["payments"])

	for _, seen := range []object{class, sheet, tuition} {
		encoded, err := json.Marshal(seen)
		require.NoError(t, err)

		for _, hidden := range []string{"Mẹ Kín", "0911", "2012", "Ngõ Kín", "Cô Chủ", "@example"} {
			assert.NotContains(t, string(encoded), hidden)
		}
	}

	assert.Equal(t, 5, a.logged("support.view"))

	// Neither the wrong part, nor another center, nor somebody else's access.
	mai.refused(http.StatusForbidden, "access_closed", http.MethodGet, learn+"/students", nil)
	mai.refused(http.StatusForbidden, "access_closed", http.MethodGet, money+"/classes", nil)
	mai.refused(http.StatusNotFound, "not_found", http.MethodGet, learn+"/classes/"+two.class, nil)
	mai.refused(http.StatusNotFound, "not_found", http.MethodGet, learn+"/sessions/"+two.session, nil)
	mai.refused(http.StatusNotFound, "not_found", http.MethodGet, money+"/students/"+two.an, nil)
	admin.refused(http.StatusForbidden, "access_closed", http.MethodGet, learn, nil)
	admin.refused(http.StatusForbidden, "access_closed", http.MethodGet, learn+"/classes", nil)
	admin.must(http.StatusNoContent, http.MethodPost, learn+"/close", nil)
	mai.get(learn)

	theirs := mai.open(two, "LEARNING")
	mai.refused(http.StatusNotFound, "not_found", http.MethodGet, theirs+"/classes/"+one.class, nil)
	assert.Len(t, mai.get("/v1/me")["accesses"], 3)
	assert.Len(t, mai.get(one.path)["accesses"], 2)

	// Opening again closes the earlier one; closing and expiry end it.
	again := mai.open(one, "LEARNING")
	mai.refused(http.StatusForbidden, "access_closed", http.MethodGet, learn+"/classes", nil)
	mai.must(http.StatusNoContent, http.MethodPost, again+"/close", nil)
	mai.refused(http.StatusForbidden, "access_closed", http.MethodGet, again+"/classes", nil)
	assert.Equal(t, 2, a.logged("support.close"))

	a.exec(`UPDATE ops.support_access SET opened_at = now() - interval '61 minutes', expires_at = now() - interval '1 minute' WHERE closed_at IS NULL`)
	mai.refused(http.StatusForbidden, "access_closed", http.MethodGet, money+"/students", nil)
	assert.Empty(t, mai.get("/v1/me")["accesses"])
	assert.Equal(t, 5, a.logged("support.view"), "what was refused shows nothing")

	// Losing the permission ends an access that is still open.
	last := mai.open(one, "LEARNING")
	admin.must(http.StatusOK, http.MethodDelete, "/v1/groups/"+a.group(supportGroup)+"/members/"+mai.id, nil)
	mai.refused(http.StatusForbidden, "forbidden", http.MethodGet, last+"/classes", nil)
	mai.refused(http.StatusForbidden, "forbidden", http.MethodPost, one.path+"/support-accesses", object{"scope": "LEARNING", "reason": reason})

	entries := items(admin.get("/v1/audit-logs?organization_id=" + two.id)["entries"])
	require.Len(t, entries, 1)
	assert.Equal(t, "support.open mai Ánh Dương "+reason, fmt.Sprintf("%v %v %v %v", entries[0]["action"], entries[0]["staff_name"],
		entries[0]["organization_name"], entries[0]["details"].(object)["reason"])) //nolint:forcetypeassert,errcheck // A test may panic.
}

func TestSuspension(t *testing.T) {
	t.Parallel()

	a := start(t)
	c := a.center("Sao Mai")
	admin := a.admin()
	mai := admin.hire("mai", supportGroup)
	path := c.path + "/suspension"
	child := "/children/" + c.an + "/tuition"

	assert.Empty(t, mai.get("/v1/organizations?q=trung%20thu")["organizations"])
	assert.Len(t, items(mai.get("/v1/organizations?q=SAO%20MÁI")["organizations"]), 1)
	c.parent.get(c.path + child)
	mai.refused(http.StatusForbidden, "forbidden", http.MethodPut, path, object{"suspended": true, "reason": reason})
	admin.refused(http.StatusBadRequest, "reason_too_short", http.MethodPut, path, object{"suspended": true, "reason": ""})
	admin.refused(http.StatusBadRequest, "required", http.MethodPut, path, object{"reason": reason})
	assert.NotNil(t, admin.must(http.StatusOK, http.MethodPut, path, object{"suspended": true, "reason": reason})["suspended_at"])
	admin.refused(http.StatusConflict, "conflict", http.MethodPut, path, object{"suspended": true, "reason": reason})

	for _, blocked := range []func() (int, []byte){
		func() (int, []byte) { return c.owner.send(http.MethodGet, c.path+"/students", nil) },
		func() (int, []byte) { return c.parent.send(http.MethodGet, c.path+child, nil) },
	} {
		status, answer := blocked()
		assert.Equal(t, http.StatusForbidden, status, "%s", answer)
		assert.Contains(t, string(answer), "organization_suspended")
	}

	mai.get(mai.open(c, "LEARNING") + "/classes")
	assert.Nil(t, admin.must(http.StatusOK, http.MethodPut, path, object{"suspended": false, "reason": reason})["suspended_at"])
	c.owner.get(c.path + "/students")
	c.parent.get(c.path + child)
	admin.refused(http.StatusNotFound, "not_found", http.MethodPut, "/v1/organizations/"+c.an+"/suspension", object{"suspended": true, "reason": reason})
	assert.Equal(t, []int{1, 1}, []int{a.logged("organization.suspend"), a.logged("organization.reopen")})
}

func TestAuditPages(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.admin()
	a.exec(`INSERT INTO ops.audit_logs (action) SELECT 'test' FROM generate_series(1, 60)`)

	first := admin.get("/v1/audit-logs")
	require.Len(t, first["entries"], 50)

	second := admin.get("/v1/audit-logs?before=" + text(first["next"]))
	assert.Len(t, second["entries"], 13) // with create_admin, setup and login
	assert.Empty(t, second["next"])
	admin.refused(http.StatusBadRequest, "invalid_request", http.MethodGet, "/v1/audit-logs?before=x", nil)
}

// The cookies of the two servers must not open each other.
func TestCookiesAreApart(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.admin()

	admin.url = a.centers
	admin.refused(http.StatusUnauthorized, "unauthenticated", http.MethodGet, "/v1/me", nil)
}
