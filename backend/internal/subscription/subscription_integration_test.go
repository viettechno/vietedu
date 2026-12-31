//go:build integration

package subscription_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/platform/db"
	"github.com/viettechno/vietedu/backend/internal/platform/db/pgtest"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/subscription"
)

const password = "mat khau du dai" //nolint:gosec // G101: only for tests.

type object = map[string]any

// app is the server with a clock that tests can move.
type app struct {
	t     *testing.T
	url   string
	owner *pgx.Conn
	db    *db.DB
	now   atomic.Pointer[time.Time] // nil is the real time
}

func start(t *testing.T) *app {
	t.Helper()

	pg := pgtest.StartMigrated(t)
	a := &app{t: t, owner: pg.Owner(t), db: pg.App(t)}
	logger := slog.New(slog.DiscardHandler)
	rules := subscription.NewRules(func() time.Time {
		if now := a.now.Load(); now != nil {
			return *now
		}

		return time.Now()
	})

	accounts, err := identity.New(t.Context(), identity.Options{DB: a.db, Logger: logger, Plans: rules, PublicURL: "http://app.test"})
	require.NoError(t, err)

	plans := subscription.New(subscription.Options{DB: a.db, Logger: logger, Accounts: accounts, Rules: rules})
	server := httptest.NewServer(httpapi.New(logger, a.db, accounts.Register, plans.Register))
	t.Cleanup(server.Close)

	a.url = server.URL

	return a
}

func (a *app) exec(sql string, args ...any) {
	a.t.Helper()

	_, err := a.owner.Exec(a.t.Context(), sql, args...)
	require.NoError(a.t, err)
}

type browser struct {
	app    *app
	client *http.Client
}

func (a *app) register(name string) *browser {
	a.t.Helper()

	jar, err := cookiejar.New(nil)
	require.NoError(a.t, err)

	b := &browser{a, &http.Client{Jar: jar}}
	b.must(http.StatusCreated, http.MethodPost, "/v1/auth/register",
		object{"email": name + "@example.test", "password": password, "display_name": name})

	return b
}

func (b *browser) must(status int, method, path string, body any) object {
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
	require.Equal(b.app.t, status, response.StatusCode, "%s %s: %s", method, path, text)

	answer := object{}
	require.NoError(b.app.t, json.Unmarshal(text, &answer))

	return answer
}

// found creates a center and returns its ID.
func (b *browser) found(name string) string {
	b.app.t.Helper()

	id, ok := b.must(http.StatusCreated, http.MethodPost, "/v1/organizations", object{"kind": "CENTER", "name": name})["organization_id"].(string)
	require.True(b.app.t, ok)

	return id
}

func (b *browser) plan(org string) object {
	b.app.t.Helper()

	return b.must(http.StatusOK, http.MethodGet, "/v1/organizations/"+org+"/subscription", nil)
}

// PLN-05: the trial lasts through its last day in Vietnam, and 14 more days
// pass before anything is limited.
func TestTrial(t *testing.T) {
	t.Parallel()

	a := start(t)
	owner := a.register("chu")
	org := owner.found("Trung tâm A")

	var ends time.Time

	// The same day three months on, or the last day of that month.
	require.NoError(t, a.owner.QueryRow(t.Context(), `
		SELECT ((starts_at AT TIME ZONE 'Asia/Ho_Chi_Minh')::date + interval '3 months' + interval '1 day')
			AT TIME ZONE 'Asia/Ho_Chi_Minh' FROM subscription.periods`).Scan(&ends))

	vietnam := time.FixedZone("", 7*60*60)
	lastDay := ends.Add(-time.Second).In(vietnam).Format(time.DateOnly)
	limitedFrom := ends.AddDate(0, 0, 14).In(vietnam).Format(time.DateOnly)

	for _, step := range []struct {
		at   time.Time
		want string
	}{
		{ends.Add(-time.Second), "ACTIVE"},
		{ends, "GRACE"},
		{ends.AddDate(0, 0, 14).Add(-time.Second), "GRACE"},
		{ends.AddDate(0, 0, 14), "EXPIRED"},
	} {
		a.now.Store(&step.at)

		got := owner.plan(org)
		assert.Equal(t, step.want, got["status"], step.at)
		assert.Equal(t, limitedFrom, got["limited_from"])

		current, ok := got["current"].(object)
		require.True(t, ok)
		assert.Equal(t, "TRIAL", current["kind"])
		assert.Equal(t, lastDay, current["last_day"])
		assert.Nil(t, got["next"])
	}
}

func TestPlansOnSale(t *testing.T) {
	t.Parallel()

	a := start(t)
	owner := a.register("chu")
	got := owner.plan(owner.found("Trung tâm A"))
	every := []any{"staff_accounts", "substitute_teachers", "parent_accounts", "owed_makeups", "bulk_cancellation"}

	assert.Equal(t, []any{
		object{"code": "TEACHER", "name": "Giáo viên", "student_limit": 50.0, "monthly_price": 79000.0, "features": []any{}},
		object{"code": "CENTER", "name": "Trung tâm", "student_limit": 150.0, "monthly_price": 299000.0, "features": every},
		object{"code": "CENTER_PLUS", "name": "Trung tâm Plus", "student_limit": 500.0, "monthly_price": 599000.0, "features": every},
	}, got["plans"])

	current, ok := got["current"].(object)
	require.True(t, ok)
	assert.Equal(t, object{
		"code": "TRIAL", "name": "Dùng thử miễn phí", "student_limit": 300.0, "monthly_price": 0.0, "features": every,
	}, current["plan"])
}

// PLN-07: a second organization is created, but has no free months of its own.
func TestOneTrialPerPerson(t *testing.T) {
	t.Parallel()

	a := start(t)
	owner := a.register("chu")
	owner.found("Trung tâm A")
	second := owner.plan(owner.found("Trung tâm B"))

	assert.Equal(t, "EXPIRED", second["status"])
	assert.Nil(t, second["current"])
	assert.Nil(t, second["limited_from"])

	other := a.register("khac")
	assert.Equal(t, "ACTIVE", other.plan(other.found("Trung tâm C"))["status"])
}

// PLN-06: what was bought during the trial follows it without a gap.
func TestNextPlan(t *testing.T) {
	t.Parallel()

	a := start(t)
	owner := a.register("chu")
	org := owner.found("Trung tâm A")

	a.exec(`INSERT INTO subscription.periods (organization_id, plan_id, kind, starts_at, ends_at)
		SELECT t.organization_id, p.id, 'PAID', t.ends_at, t.ends_at + interval '30 days'
		FROM subscription.periods t, subscription.plans p WHERE p.code = 'CENTER'`)

	got := owner.plan(org)
	next, ok := got["next"].(object)
	require.True(t, ok)
	assert.Equal(t, "PAID", next["kind"])

	var ends time.Time

	require.NoError(t, a.owner.QueryRow(t.Context(), `SELECT ends_at FROM subscription.periods WHERE kind = 'TRIAL'`).Scan(&ends))
	a.now.Store(&ends)

	got = owner.plan(org)
	assert.Equal(t, "ACTIVE", got["status"])
	assert.Nil(t, got["next"])

	current, ok := got["current"].(object)
	require.True(t, ok)
	assert.Equal(t, next, current)
}

// A plan that was stopped and not replaced has no days of grace, and one that
// was called off entirely never counted.
func TestStoppedPlans(t *testing.T) {
	t.Parallel()

	a := start(t)
	owner := a.register("chu")
	org := owner.found("Trung tâm A")

	a.exec(`UPDATE subscription.periods SET stopped_at = clock_timestamp()`)

	got := owner.plan(org)
	assert.Equal(t, "EXPIRED", got["status"])
	assert.NotNil(t, got["current"])
	assert.Nil(t, got["limited_from"])

	a.exec(`UPDATE subscription.periods SET stopped_at = starts_at`)
	assert.Nil(t, owner.plan(org)["current"])
}

func TestOnlyOwnersAndAdminsSeeThePlan(t *testing.T) {
	t.Parallel()

	a := start(t)
	owner, stranger := a.register("chu"), a.register("la")
	org := owner.found("Trung tâm A")
	path := "/v1/organizations/" + org + "/subscription"

	stranger.must(http.StatusNotFound, http.MethodGet, path, nil)

	for role, status := range map[string]int{
		"ADMIN": http.StatusOK, "ACCOUNTANT": http.StatusForbidden, "RECEPTIONIST": http.StatusForbidden, "TEACHER": http.StatusForbidden,
	} {
		member := a.register(role)
		a.exec(`INSERT INTO identity.memberships (organization_id, user_id, role)
			SELECT $1, id, $2 FROM identity.users WHERE display_name = $2`, org, role)
		member.must(status, http.MethodGet, path, nil)
	}
}

// PLN-09, and the database's own guard: the app can start a trial for whoever is
// signed in, and nothing else.
func TestTheAppCannotGiveItselfAPlan(t *testing.T) {
	t.Parallel()

	a := start(t)
	owner, other := a.register("chu"), a.register("khac")
	org, theirs := uuid.MustParse(owner.found("Trung tâm A")), uuid.MustParse(other.found("Trung tâm B"))

	var user, newcomer uuid.UUID

	a.register("moi")
	require.NoError(t, a.owner.QueryRow(t.Context(), `SELECT id FROM identity.users WHERE display_name = 'chu'`).Scan(&user))
	require.NoError(t, a.owner.QueryRow(t.Context(), `SELECT id FROM identity.users WHERE display_name = 'moi'`).Scan(&newcomer))

	require.NoError(t, a.db.InOrg(t.Context(), org, user, func(tx pgx.Tx) error {
		var seen int

		require.NoError(t, tx.QueryRow(t.Context(), `SELECT count(*) FROM subscription.periods`).Scan(&seen))
		assert.Equal(t, 1, seen)

		return nil
	}))

	const insert = `INSERT INTO subscription.periods (organization_id, plan_id, kind, trial_user_id, starts_at, ends_at)
		SELECT $1, id, $2, $3, now(), now() + $4::interval FROM subscription.plans WHERE code = $5`

	a.exec(`DELETE FROM subscription.periods`)

	for name, args := range map[string][]any{
		"paid":             {org, "PAID", nil, "1 month", "CENTER"},
		"granted":          {org, "GRANT", nil, "1 month", "TRIAL"},
		"too long":         {org, "TRIAL", user, "1 year", "TRIAL"},
		"another plan":     {org, "TRIAL", user, "1 month", "CENTER"},
		"someone else's":   {org, "TRIAL", newcomer, "1 month", "TRIAL"},
		"another center's": {theirs, "TRIAL", user, "1 month", "TRIAL"},
	} {
		err := a.db.InOrg(t.Context(), org, user, func(tx pgx.Tx) error {
			_, err := tx.Exec(t.Context(), insert, args...)

			return err
		})
		require.ErrorContains(t, err, "row-level security", name)
	}

	for _, sql := range []string{
		`UPDATE subscription.periods SET ends_at = ends_at + interval '1 year'`, `DELETE FROM subscription.periods`,
		`UPDATE subscription.plans SET student_limit = NULL`,
	} {
		require.ErrorContains(t, a.db.InOrg(t.Context(), org, user, func(tx pgx.Tx) error {
			_, err := tx.Exec(t.Context(), sql)

			return err
		}), "permission denied", sql)
	}
}

func TestPeriodsDoNotOverlap(t *testing.T) {
	t.Parallel()

	a := start(t)
	a.register("chu").found("Trung tâm A")

	_, err := a.owner.Exec(t.Context(), `INSERT INTO subscription.periods (organization_id, plan_id, kind, starts_at, ends_at)
		SELECT organization_id, plan_id, 'PAID', ends_at - interval '1 day', ends_at + interval '30 days' FROM subscription.periods`)
	require.ErrorContains(t, err, "periods_apart")
}
