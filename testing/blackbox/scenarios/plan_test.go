package scenarios_test

import (
	"net/http"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Scenario: E2E-PLN-001.
func TestTrial(t *testing.T) {
	t.Parallel()

	a := center(t)
	a.student("An")

	plan := a.get("/subscription")
	assert.Equal(t, []string{"ACTIVE", "TRIAL", "TRIAL"},
		[]string{plan.text("status"), plan.obj("current").text("kind"), plan.obj("current").obj("plan").text("code")})
	assert.Equal(t, []int{300}, plan.obj("current").obj("plan").numbers("student_limit"))
	assert.Equal(t, 1, plan.number("active_students"))
	assert.Equal(t, []string{"TEACHER", "CENTER", "CENTER_PLUS"}, column(plan.items("plans"), "code"))
	assert.Equal(t, days(0), plan.obj("current").text("first_day"))
}

// Scenario: E2E-PLN-002.
func TestStudentLimit(t *testing.T) {
	t.Parallel()

	a := center(t)
	head := a.student("Trưởng lớp")
	a.create("/student-imports", studentRows(t, 48, 0))
	a.switchTo("TEACHER")

	full := a.refused(http.StatusConflict, "student_limit_reached", http.MethodPost, "/student-imports", studentRows(t, 2, 0))
	assert.Equal(t, []int{50, 49}, full.numbers("limit", "used"))
	assert.Equal(t, 49, a.get("/students").number("total"), "none of the file")

	// One place left, and several people take it at once.
	body := newStudent("Người cuối")
	body["allow_duplicate"] = true
	assert.Equal(t, map[int]int{http.StatusCreated: 1, http.StatusConflict: 4}, a.together(http.MethodPost, "/students", body))

	path := "/students/" + head.text("id")
	a.patch(path, object{"archived": true})
	a.create("/students", newStudent("Thay chỗ"))
	a.refused(http.StatusConflict, "student_limit_reached", http.MethodPatch, path, object{"archived": false})
}

// Scenario: E2E-PLN-003.
func TestFeaturesThatThePlanLacks(t *testing.T) {
	t.Parallel()

	a := center(t)
	an, binh := a.owing("An"), a.student("Bình")
	parent, teacher := a.parentOf(an), a.hire("Cô Hoa", "TEACHER")
	a.switchTo("TEACHER")

	lesson := a.pastLessons(a.get("/classes").items("classes")[0])[0]
	for _, one := range []struct {
		method, path string
		body         any
	}{
		{http.MethodPost, contactOf(binh) + "/invitation", nil},
		{http.MethodPost, "/invitations", object{"email": unique("moi"), "role": "TEACHER"}},
		{http.MethodGet, "/owed-makeups", nil},
		{http.MethodPut, "/sessions/" + lesson + "/teachers", object{"teachers": list{a.teaches(teacher, "MAIN")}}},
		{http.MethodPost, "/session-cancellations", object{"session_ids": list{lesson}, "reason": "Nghỉ Tết"}},
	} {
		a.refused(http.StatusConflict, "feature_not_included", one.method, one.path, one.body)
	}

	parent.get(parent.child(an) + "/tuition")
	teacher.get("/classes")
}

// Scenario: E2E-PLN-004.
func TestOneTrialForEachPerson(t *testing.T) {
	t.Parallel()

	a := center(t)
	a.open("CENTER", "Cơ sở hai")
	plan := a.get("/subscription")
	assert.Equal(t, "EXPIRED", plan.text("status"))
	assert.Nil(t, plan["current"])
}

// Scenario: E2E-PLN-005.
func TestDailyWorkGoesOnAfterThePlanEnds(t *testing.T) {
	t.Parallel()

	a := center(t)
	an := a.owing("An")
	class := a.get("/classes").items("classes")[0]
	lesson := a.pastLessons(class)[0]

	shift(t, planEnded, a.orgID, 5)
	assert.Equal(t, "GRACE", a.get("/subscription").text("status"))
	a.student("Bình")

	shift(t, planEnded, a.orgID, 15)
	assert.Equal(t, "EXPIRED", a.get("/subscription").text("status"))
	a.refused(http.StatusConflict, "subscription_expired", http.MethodPost, "/students", newStudent("Chi"))
	a.refused(http.StatusConflict, "subscription_expired", http.MethodPost, "/classes",
		object{"name": "6C", "subject": "Toán", "teachers": list{}})

	a.mark(lesson, an, "PRESENT")
	a.receive(true, an, 500_000)
	a.create("/classes/"+class.text("id")+"/sessions", timeOf(days(0), "08:00"))
	a.issue(today())
	assert.Equal(t, 500_000, a.tuition(an).number("owed"))
	assert.NotEmpty(t, a.sheets("/exports/finance"))
}

// Scenario: E2E-PLN-006.
func TestStaffTurnOnAPlan(t *testing.T) {
	t.Parallel()

	a := center(t)
	admin := administrator(t)
	path := "/v1/organizations/" + a.orgID + "/periods"
	history := admin.get(path)
	trial := history.items("periods")[0]
	plan := admin.plan("CENTER")
	buying := object{"plan_id": plan, "kind": "PAID", "first_day": trial["last_day"], "months": 2, "reason": supportReason}
	admin.refused(http.StatusConflict, "plan_overlaps", http.MethodPost, path, buying)

	// Bought during the trial, it follows without a gap.
	buying["first_day"] = history["free_from"]
	assert.Equal(t, map[int]int{http.StatusCreated: 1, http.StatusConflict: 4}, admin.together(http.MethodPost, path, buying))

	next := a.get("/subscription").obj("next")
	assert.Equal(t, []string{"PAID", history.text("free_from")}, []string{next.text("kind"), next.text("first_day")})

	planned := admin.get(path).items("periods")[0]
	stop := path + "/" + planned.text("id") + "/stop"
	admin.refused(http.StatusBadRequest, "reason_too_short", http.MethodPost, stop, object{"reason": "nhầm"})
	assert.Equal(t, "CANCELED", admin.post(stop, object{"reason": supportReason}).items("periods")[0].text("state"))
	assert.Nil(t, a.get("/subscription")["next"])

	support(t).refused(http.StatusForbidden, forbidden, http.MethodGet, path, nil)

	shift(t, planEnded, a.orgID, 5)

	waiting := []string{}
	for _, one := range admin.get("/v1/subscriptions?state=GRACE").items("subscriptions") {
		waiting = append(waiting, one.obj("organization").text("id"))
	}

	assert.Contains(t, waiting, a.orgID)
}

// plan returns the ID of a plan on sale, seen by a member of staff.
func (a *actor) plan(code string) string {
	a.t.Helper()

	found := where(a.get("/v1/plans").items("plans"), "code", code)
	require.NotNil(a.t, found)

	return found.text("id")
}

// switchTo ends the trial of a center today and starts another plan, as staff do for a customer.
func (a *actor) switchTo(code string) {
	a.t.Helper()

	admin := administrator(a.t)
	path := "/v1/organizations/" + a.orgID + "/periods"
	admin.post(path+"/"+admin.get(path).items("periods")[0].text("id")+"/stop", object{"reason": supportReason})
	admin.create(path, object{
		"plan_id": admin.plan(code), "kind": "PAID", "first_day": days(0), "months": 1, "reason": supportReason,
	})

	states := column(admin.get(path).items("periods"), "state")
	slices.Sort(states)
	require.Equal(a.t, []string{"CURRENT", "STOPPED"}, states)
}
