//go:build integration

package ops_test

import (
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const accountantGroup = "Kế toán"

var vietnam = time.FixedZone("", 7*60*60)

// plansApp has an accountant, someone from support and one center on its trial.
func plansApp(t *testing.T) (a *app, accountant, support *browser, path string) {
	t.Helper()

	a = start(t)
	a.exec(`WITH g AS (INSERT INTO ops.groups (name) VALUES ($1) RETURNING id)
		INSERT INTO ops.group_roles (group_id, role_id) SELECT g.id, r.id FROM g, ops.roles r WHERE r.code = 'ACCOUNTANT'`, accountantGroup)

	admin := a.admin()

	return a, admin.hire("ketoan", accountantGroup), admin.hire("mai", supportGroup), "/v1/organizations/" + a.place("Sao Mai")
}

// place creates an organization with its three free months.
func (a *app) place(name string) string {
	a.t.Helper()
	a.accounts++

	owner := a.browser(a.centers)
	owner.must(http.StatusCreated, http.MethodPost, "/v1/auth/register", object{
		"email": "chu" + text(a.accounts) + "@example.test", "password": password, "display_name": "Cô Chủ",
	})

	return text(owner.must(http.StatusCreated, http.MethodPost, "/v1/organizations", object{"kind": "CENTER", "name": name})["organization_id"])
}

func (a *app) plan(code string) string {
	a.t.Helper()

	var id string

	a.scan(&id, `SELECT id::text FROM subscription.plans WHERE code = $1 AND retired_at IS NULL`, code)

	return id
}

func (a *app) day(days int) string {
	return a.now().In(vietnam).AddDate(0, 0, days).Format(time.DateOnly)
}

func (a *app) paid(code, firstDay string, months int) object {
	return object{"plan_id": a.plan(code), "kind": "PAID", "first_day": firstDay, "months": months, "reason": reason}
}

func TestPlansNeedPermission(t *testing.T) {
	t.Parallel()

	a, accountant, support, path := plansApp(t)
	trial := items(accountant.get(path + "/periods")["periods"])[0]
	stop := path + "/periods/" + text(trial["id"]) + "/stop"

	for _, one := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "/v1/plans", nil},
		{http.MethodGet, "/v1/subscriptions?state=ENDING", nil},
		{http.MethodGet, path + "/periods", nil},
		{http.MethodPost, path + "/periods", a.paid("CENTER", a.day(200), 1)},
		{http.MethodPost, stop, object{"reason": reason}},
	} {
		support.refused(http.StatusForbidden, "forbidden", one.method, one.path, one.body)
	}

	// The database refuses by itself what the server would let through.
	internal := a.pg.Ops(t)
	for _, staff := range []struct {
		id   string
		seen int
	}{{support.id, 0}, {accountant.id, 1}} {
		require.NoError(t, internal.InStaff(t.Context(), uuid.MustParse(staff.id), func(tx pgx.Tx) error {
			var seen int

			require.NoError(t, tx.QueryRow(t.Context(), `SELECT count(*) FROM subscription.periods`).Scan(&seen))
			assert.Equal(t, staff.seen, seen)

			return nil
		}))
	}

	for name, sql := range map[string]string{
		"a trial from staff": `INSERT INTO subscription.periods (organization_id, plan_id, kind, starts_at, ends_at)
			SELECT organization_id, plan_id, 'TRIAL', ends_at, ends_at + interval '1 day' FROM subscription.periods`,
		"a longer plan":     `UPDATE subscription.periods SET ends_at = ends_at + interval '1 year'`,
		"who had the trial": `SELECT trial_user_id FROM subscription.periods`,
	} {
		assert.Error(t, internal.InStaff(t.Context(), uuid.MustParse(accountant.id), func(tx pgx.Tx) error {
			_, err := tx.Exec(t.Context(), sql)

			return err
		}), name)
	}
}

func TestPlanAfterTrial(t *testing.T) {
	t.Parallel()

	a, accountant, _, path := plansApp(t)
	before := accountant.get(path + "/periods")
	free := text(before["free_from"])
	trial := items(before["periods"])[0]

	assert.Equal(t, []any{"ACTIVE", "TRIAL", "CURRENT", 300.0}, []any{before["status"], trial["kind"], trial["state"], before["student_limit"]})

	// PLN-06: no gap and no overlap.
	accountant.refused(http.StatusConflict, "plan_overlaps", http.MethodPost, path+"/periods", a.paid("CENTER", text(trial["last_day"]), 1))
	after := accountant.must(http.StatusCreated, http.MethodPost, path+"/periods", a.paid("CENTER", free, 2))
	added := items(after["periods"])[0]
	assert.Equal(t, []any{"PLANNED", "PAID", "Trung tâm", free}, []any{added["state"], added["kind"], added["plan_name"], added["first_day"]})

	var gap bool

	a.scan(&gap, `SELECT count(DISTINCT starts_at) FILTER (WHERE kind = 'PAID') <> 1
		OR max(ends_at) FILTER (WHERE kind = 'TRIAL') <> max(starts_at) FILTER (WHERE kind = 'PAID') FROM subscription.periods`)
	assert.False(t, gap)

	// A mistake is taken back before it starts, and leaves no trace on the calendar.
	stop := path + "/periods/" + text(added["id"]) + "/stop"
	accountant.refused(http.StatusBadRequest, "reason_too_short", http.MethodPost, stop, object{"reason": "nhầm"})
	stopped := accountant.must(http.StatusOK, http.MethodPost, stop, object{"reason": reason})
	assert.Equal(t, []any{"CANCELED", free, "ACTIVE"}, []any{items(stopped["periods"])[0]["state"], stopped["free_from"], stopped["status"]})
	accountant.refused(http.StatusConflict, "conflict", http.MethodPost, stop, object{"reason": reason})
	accountant.must(http.StatusCreated, http.MethodPost, path+"/periods", a.paid("CENTER_PLUS", free, 1))
	assert.Equal(t, []int{2, 1}, []int{a.logged("subscription.start"), a.logged("subscription.stop")})

	var logged int

	a.scan(&logged, `SELECT count(*) FROM ops.audit_logs WHERE action = 'subscription.start'
		AND details ->> 'reason' = $1 AND details ->> 'plan' = 'Trung tâm Plus' AND details ->> 'first_day' = $2`, reason, free)
	assert.Equal(t, 1, logged)
}

func TestSwitchPlanNow(t *testing.T) {
	t.Parallel()

	a, accountant, _, path := plansApp(t)
	trial := items(accountant.get(path + "/periods")["periods"])[0]
	stop := path + "/periods/" + text(trial["id"]) + "/stop"
	between := accountant.must(http.StatusOK, http.MethodPost, stop, object{"reason": reason})
	assert.Equal(t, []any{"EXPIRED", a.day(0), nil}, []any{between["status"], between["free_from"], between["limited_from"]})

	after := accountant.must(http.StatusCreated, http.MethodPost, path+"/periods", a.paid("TEACHER", a.day(0), 1))
	assert.Equal(t, []any{"ACTIVE", 50.0}, []any{after["status"], after["student_limit"]})

	states := []any{}
	for _, one := range items(after["periods"]) {
		states = append(states, one["state"])
	}

	assert.Equal(t, []any{"CURRENT", "STOPPED"}, states)
}

func TestPlanChoices(t *testing.T) {
	t.Parallel()

	a, accountant, _, path := plansApp(t)
	free := text(accountant.get(path + "/periods")["free_from"])
	change := func(name string, value any) object {
		body := a.paid("CENTER", free, 1)
		body[name] = value

		return body
	}

	for _, one := range []struct {
		status int
		code   string
		body   object
	}{
		{http.StatusBadRequest, "reason_too_short", change("reason", "")},
		{http.StatusBadRequest, "invalid_date", change("first_day", "mai")},
		{http.StatusBadRequest, "invalid_date", change("first_day", a.day(-1))},
		{http.StatusBadRequest, "invalid_date", change("first_day", a.day(400))},
		{http.StatusBadRequest, "invalid_choice", change("months", 0)},
		{http.StatusBadRequest, "invalid_choice", change("months", 37)},
		{http.StatusBadRequest, "invalid_choice", change("kind", "TRIAL")},
		{http.StatusBadRequest, "invalid_choice", change("plan_id", uuid.NewString())},
		{http.StatusBadRequest, "invalid_choice", change("plan_id", a.plan("TRIAL"))},
	} {
		accountant.refused(one.status, one.code, http.MethodPost, path+"/periods", one.body)
	}

	accountant.refused(http.StatusNotFound, "not_found", http.MethodPost, "/v1/organizations/"+uuid.NewString()+"/periods", a.paid("CENTER", free, 1))
	accountant.refused(http.StatusNotFound, "not_found", http.MethodPost, path+"/periods/"+uuid.NewString()+"/stop", object{"reason": reason})
	assert.Zero(t, a.logged("subscription.start"))

	// The trial can be made longer as a gift.
	gift := change("plan_id", a.plan("TRIAL"))
	gift["kind"] = "GRANT"
	accountant.must(http.StatusCreated, http.MethodPost, path+"/periods", gift)

	listed := accountant.get("/v1/plans")
	assert.Len(t, items(listed["plans"]), 4)
	assert.Len(t, items(listed["features"]), 5)
}

func TestTwoStaffTurnOnAPlan(t *testing.T) {
	t.Parallel()

	a, accountant, _, path := plansApp(t)
	body := a.paid("CENTER", text(accountant.get(path + "/periods")["free_from"]), 1)
	statuses := make([]int, 2)

	var both sync.WaitGroup
	for i := range statuses {
		both.Go(func() { statuses[i], _ = accountant.send(http.MethodPost, path+"/periods", body) })
	}

	both.Wait()
	assert.ElementsMatch(t, []int{http.StatusCreated, http.StatusConflict}, statuses)
	assert.Equal(t, 1, a.logged("subscription.start"))
}

func TestEndingPlans(t *testing.T) {
	t.Parallel()

	a, accountant, _, path := plansApp(t)
	other := a.place("Trăng Non")
	a.exec(`INSERT INTO subscription.usage (organization_id, active_students) VALUES ($1, 120)`, other)

	// A week before the trials end, one of the two has bought a plan.
	free := text(accountant.get(path + "/periods")["free_from"])
	accountant.must(http.StatusCreated, http.MethodPost, path+"/periods", a.paid("CENTER", free, 1))

	names := func(state string) []any {
		found := []any{}

		for _, one := range items(accountant.get("/v1/subscriptions?state=" + state)["subscriptions"]) {
			place := one["organization"].(object) //nolint:forcetypeassert,errcheck // A test may panic.
			found = append(found, []any{place["name"], one["plan_name"], one["active_students"], one["student_limit"]})
		}

		return found
	}
	waiting := []any{[]any{"Trăng Non", "Dùng thử miễn phí", 120.0, 300.0}}

	// Staff sessions last hours, so the plans are moved instead of the clock.
	move := func(days int) {
		a.exec(`UPDATE subscription.periods SET starts_at = starts_at - make_interval(days => $1),
			ends_at = ends_at - make_interval(days => $1)`, days)
	}
	left := func() int {
		var days int

		a.scan(&days, `SELECT (max(ends_at) FILTER (WHERE kind = 'TRIAL'))::date - now()::date FROM subscription.periods`)

		return days
	}

	assert.Empty(t, names("ENDING"))
	move(left() - 7)
	assert.Equal(t, waiting, names("ENDING"))
	assert.Empty(t, names("GRACE"))
	move(10)
	assert.Empty(t, names("ENDING"))
	assert.Equal(t, waiting, names("GRACE"))
	move(14)
	assert.Equal(t, waiting, names("EXPIRED"))
	accountant.refused(http.StatusBadRequest, "invalid_choice", http.MethodGet, "/v1/subscriptions", nil)

	// Someone whose first plan is yet to start has bought already.
	never := a.place("Chưa Có")
	a.exec(`DELETE FROM subscription.periods WHERE organization_id = $1`, never)
	assert.Contains(t, names("EXPIRED"), []any{"Chưa Có", "", 0.0, nil})
	accountant.must(http.StatusCreated, http.MethodPost, "/v1/organizations/"+never+"/periods", a.paid("CENTER", a.day(1), 1))
	assert.Equal(t, waiting, names("EXPIRED"))
}
