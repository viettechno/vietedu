//go:build integration

package learning_test

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/viettechno/vietedu/backend/internal/finance"
	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/learning"
	"github.com/viettechno/vietedu/backend/internal/platform/db/pgtest"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/subscription"
)

// startWithPlans is start with plans in force. The clock that they go by is
// ahead of the real time by the days it returns.
func startWithPlans(t *testing.T) (*app, *atomic.Int64) {
	t.Helper()

	pg := pgtest.StartMigrated(t)
	a := &app{t: t, owner: pg.Owner(t), logs: &logBuffer{}}
	logger, database := slog.New(slog.NewJSONHandler(a.logs, nil)), pg.App(t)
	ahead := &atomic.Int64{}
	rules := subscription.NewRules(func() time.Time { return time.Now().AddDate(0, 0, int(ahead.Load())) })

	accounts, err := identity.New(t.Context(), identity.Options{
		DB: database, Logger: logger, Plans: rules, PublicURL: "http://app.test",
	})
	require.NoError(t, err)

	money := finance.New(finance.Options{DB: database, Logger: logger, Accounts: accounts})
	classes := learning.New(learning.Options{DB: database, Logger: logger, Accounts: accounts, Billing: money, Plans: rules})
	plans := subscription.New(subscription.Options{DB: database, Logger: logger, Accounts: accounts, Rules: rules})
	server := httptest.NewServer(httpapi.New(logger, database, accounts.Register, classes.Register, money.Register, plans.Register))
	t.Cleanup(server.Close)

	a.url = server.URL

	return a, ahead
}

func (a *app) exec(sql string, args ...any) {
	a.t.Helper()

	_, err := a.owner.Exec(a.t.Context(), sql, args...)
	require.NoError(a.t, err)
}

// limitTo leaves room for so many students in every plan.
func (a *app) limitTo(students int) {
	a.t.Helper()
	a.exec(`UPDATE subscription.plans SET student_limit = $1`, students)
}

func (p *person) activeStudents() float64 {
	p.app.t.Helper()

	count, ok := p.must(http.StatusOK, http.MethodGet, p.org+"/subscription", nil)["active_students"].(float64)
	require.True(p.app.t, ok)

	return count
}

// PLN-04: who has left does not count, and needs a free place to come back.
func TestStudentLimit(t *testing.T) {
	t.Parallel()

	a, _ := startWithPlans(t)
	a.limitTo(2)

	p := a.center("chu")
	assert.Zero(t, p.activeStudents())

	an := p.add(newStudent("An", "0912345601"))
	p.add(newStudent("Bình", "0912345602"))

	full := object{"code": "student_limit_reached", "limit": 2.0, "used": 2.0}
	chi := newStudent("Chi", "0912345603")
	assert.Equal(t, full, p.must(http.StatusConflict, http.MethodPost, p.org+"/students", chi))

	p.must(http.StatusOK, http.MethodPatch, p.path(an), object{"archived": true})
	assert.InDelta(t, 1, p.activeStudents(), 0)
	p.add(chi)
	assert.Equal(t, full, p.must(http.StatusConflict, http.MethodPatch, p.path(an), object{"archived": false}))
	assert.InDelta(t, 2, p.activeStudents(), 0)

	// A smaller plan takes nobody away.
	a.limitTo(1)
	p.must(http.StatusOK, http.MethodPatch, p.path(an), object{"full_name": "An Bình"})
	a.limitTo(3)
	p.must(http.StatusOK, http.MethodPatch, p.path(an), object{"archived": false})
	assert.InDelta(t, 3, p.activeStudents(), 0)
}

// PLN-03: a file with more students than there are places adds none of them.
func TestImportOverTheLimit(t *testing.T) {
	t.Parallel()

	a, _ := startWithPlans(t)
	a.limitTo(10)

	p := a.center("chu")
	p.add(newStudent("Đầu", "0912345600"))

	rows := [][]any{importHeader}
	for i := range 10 {
		rows = append(rows, []any{fmt.Sprintf("Em %d", i), "", "Hoa", fmt.Sprintf("09000000%02d", i), "Mẹ", "Chưa"})
	}

	assert.Equal(t, object{"code": "student_limit_reached", "limit": 10.0, "used": 1.0},
		p.must(http.StatusConflict, http.MethodPost, p.org+"/student-imports", workbook(t, rows...).Bytes()))
	assert.InDelta(t, 1, p.activeStudents(), 0)

	p.must(http.StatusCreated, http.MethodPost, p.org+"/student-imports", workbook(t, rows[:10]...).Bytes())
	assert.InDelta(t, 10, p.activeStudents(), 0)
}

// PLN-02: only one of many who add a student at once gets the last place.
func TestLastPlaceIsTakenOnce(t *testing.T) {
	t.Parallel()

	a, _ := startWithPlans(t)
	a.limitTo(1)

	p := a.center("chu")

	var group sync.WaitGroup

	statuses := make([]int, 6)

	for i := range statuses {
		body, err := json.Marshal(newStudent(fmt.Sprintf("Em %d", i), fmt.Sprintf("091234560%d", i)))
		require.NoError(t, err)

		group.Go(func() { statuses[i], _ = p.send(http.MethodPost, p.org+"/students", body) })
	}

	group.Wait()
	slices.Sort(statuses)
	assert.Equal(t, []int{201, 409, 409, 409, 409, 409}, statuses)
	assert.InDelta(t, 1, p.activeStudents(), 0)
}

// PLN-01 and PLN-05: when a plan has ended, growth stops after 14 days, and
// daily work never does.
func TestExpiry(t *testing.T) {
	t.Parallel()

	a, ahead := startWithPlans(t)
	p := a.center("chu")
	an, binh := p.add(newStudent("An", "0912345601")), p.add(newStudent("Bình", "0912345602"))
	class := p.class("Toán 6", object{"schedule": schedule(date(0), date(30), slot(0, "00:00"))})
	p.enroll(class, date(0), an)
	session := p.sessions(0, 0, "")[0]

	ahead.Store(95) // Within the days of grace, however long the three months were.
	p.add(newStudent("Chi", "0912345603"))

	other := p.class("Toán 7", nil)

	ahead.Store(120)

	refused := func(method, path string, body any) {
		t.Helper()
		p.refused(http.StatusConflict, "subscription_expired", "", method, path, body)
	}
	enrolled := items(p.must(http.StatusOK, http.MethodGet, p.classPath(class), nil)["enrollments"])[0]

	refused(http.MethodPost, p.org+"/students", newStudent("Dũng", "0912345604"))
	refused(http.MethodPost, p.org+"/classes", object{"name": "Toán 8", "subject": "Toán", "teachers": list{}})
	refused(http.MethodPost, p.classPath(class)+"/enrollments", object{"student_ids": list{binh["id"]}, "starts_on": date(0)})
	refused(http.MethodPost, p.changes(class, enrolled), object{"action": "TRANSFER", "on": date(1), "to_class_id": other["id"]})
	refused(http.MethodGet, p.org+"/owed-makeups", nil)
	refused(http.MethodPost, p.org+"/invitations", object{"email": "gv@example.test", "role": "TEACHER"})

	p.must(http.StatusOK, http.MethodPost, p.attendance(session), marking("", mark(an, "PRESENT", 0)))
	p.must(http.StatusOK, http.MethodPost, fmt.Sprintf("%s/sessions/%v/cancel", p.org, p.sessions(1, 14, "")[0]["id"]), object{"reason": "Nghỉ"})
	p.must(http.StatusOK, http.MethodPost, p.changes(class, enrolled), object{"action": "WITHDRAW", "on": date(7)})
	p.must(http.StatusOK, http.MethodPatch, p.path(binh), object{"archived": true})
	p.must(http.StatusCreated, http.MethodPost, p.org+"/opening-debts",
		object{"due_on": date(0), "debts": list{object{"student_id": an["id"], "amount": 100_000, "note": ""}}})
	p.must(http.StatusOK, http.MethodGet, p.org+"/debts", nil)
	p.must(http.StatusOK, http.MethodGet, p.org+"/tuition-tasks", nil)
	assert.InDelta(t, 2, p.activeStudents(), 0)
}

// PLN-08: a plan without a feature refuses to use it, but not the basics.
func TestFeaturesOfAPlan(t *testing.T) {
	t.Parallel()

	a, _ := startWithPlans(t)
	p := a.center("chu")
	an := p.add(newStudent("An", "0912345601"))
	p.class("Toán 6", object{"schedule": schedule(date(0), date(30), slot(1, "00:00"))})
	session := fmt.Sprintf("%s/sessions/%v", p.org, p.sessions(1, 7, "")[0]["id"])

	var owner string

	a.scan(&owner, `SELECT id FROM identity.memberships`)

	uses := []struct {
		method, path string
		body         any
		status       int
	}{
		{http.MethodPost, p.accessPath(an, "invitation"), nil, http.StatusCreated},
		{http.MethodPost, p.org + "/invitations", object{"email": "gv@example.test", "role": "TEACHER"}, http.StatusCreated},
		{http.MethodGet, p.org + "/owed-makeups", nil, http.StatusOK},
		{http.MethodPut, session + "/teachers", object{"teachers": list{object{"membership_id": owner, "role": "MAIN"}}}, http.StatusOK},
	}
	for _, use := range uses {
		p.must(use.status, use.method, use.path, use.body)
	}

	a.exec(`UPDATE subscription.periods SET plan_id = (SELECT id FROM subscription.plans WHERE code = 'TEACHER')`)

	for _, use := range uses {
		p.refused(http.StatusConflict, "feature_not_included", "", use.method, use.path, use.body)
	}

	p.refused(http.StatusConflict, "feature_not_included", "", http.MethodPost, p.org+"/session-cancellations",
		object{"session_ids": list{p.sessions(1, 7, "")[0]["id"]}, "reason": "Nghỉ Tết"})

	// What is there can be taken away, and the basics stay.
	p.must(http.StatusOK, http.MethodPut, session+"/teachers", object{"teachers": list{}})
	p.must(http.StatusOK, http.MethodDelete, p.accessPath(an, "invitation"), nil)
	p.must(http.StatusOK, http.MethodPost, session+"/cancel", object{"reason": "Nghỉ"})
	p.add(newStudent("Bình", "0912345602"))
}
