package scenarios_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Amounts are written out, as in the PRD: a scenario that computed them would
// repeat the mistake it is meant to find.

func (a *actor) tasks() object {
	a.t.Helper()

	return a.get("/tuition-tasks")
}

func (a *actor) left(student object) int {
	a.t.Helper()

	return a.tuition(student).items("enrollments")[0].number("sessions_left")
}

func (a *actor) settle(enrollment string, amount int, leaving string) object {
	a.t.Helper()

	return a.post("/enrollments/"+enrollment+"/settlement", object{"amount": amount, "leaving": leaving})
}

func charging(enrollment any, packages, amount int) object {
	return object{"enrollments": list{object{"enrollment_id": enrollment, "packages": packages, "amount": amount}}}
}

// Scenario: E2E-TUI-001.
func TestIssueAMonthOnce(t *testing.T) {
	t.Parallel()

	a := center(t)
	_, students := a.inClass("6A", 8, a.monthly(800_000), "An", "Bình")
	draft := a.month(lastMonth(1))
	require.Len(t, draft.items("lines"), 2)
	assert.Zero(t, a.tuition(students[0]).number("owed"), "a draft charges nobody")

	path := "/tuition-months/" + monthOf(lastMonth(1)) + "/issue"
	assert.Equal(t, map[int]int{http.StatusOK: 1, http.StatusConflict: 4}, a.together(http.MethodPost, path, issuing(draft)))
	a.refused(http.StatusConflict, tuitionMoved, http.MethodPost, path, issuing(a.month(lastMonth(1))))

	assert.Equal(t, []int{2, 1_600_000}, a.month(lastMonth(1)).numbers("issued_count", "issued_amount"))

	for _, student := range students {
		of := a.tuition(student)
		assert.Len(t, of.items("charges"), 1)
		assert.Len(t, of.items("statements"), 1)
		assert.Equal(t, 800_000, of.number("owed"))
	}
}

// Scenario: E2E-TUI-002.
func TestJoinAMonthLate(t *testing.T) {
	t.Parallel()

	a := center(t)
	class := a.pastClass("6A", 8, a.monthly(800_000))
	an := a.student("An")
	a.enroll(class, an, day(lastMonth(4)))
	assert.Equal(t, 500_000, lineOf(a.month(lastMonth(1)), "An"), "5 of 8 lessons")
	a.issue(lastMonth(1))
	assert.Equal(t, 500_000, a.tuition(an).number("owed"))
}

// Scenario: E2E-TUI-003.
func TestPackageIsPaidBeforeTheFirstLesson(t *testing.T) {
	t.Parallel()

	a := center(t)
	an := a.student("An")
	class := a.class("6A", weekly(today().AddDate(0, 0, 5), "18:00"), a.packages(150_000, 12))
	a.enroll(class, an, days(0))

	of := a.tuition(an)
	require.Len(t, of.items("charges"), 1)
	assert.Equal(t, 1_800_000, of.items("charges")[0].number("owed"))
	assert.Equal(t, days(4), of.items("charges")[0].text("due_on"), "the day before the first lesson")
	assert.Equal(t, 12, a.left(an))
	a.tasks()
	assert.Len(t, a.tuition(an).items("charges"), 1)
}

// Scenario: E2E-TUI-004.
func TestCourseInInstallments(t *testing.T) {
	t.Parallel()

	a := center(t)
	class := a.pastClass("Luyện thi", 1, a.policy("Hai đợt", "COURSE", object{
		"amount": 3_000_000, "course_sessions": 24, "installments": list{
			object{"amount": 1_000_000, "due_on": days(5)}, object{"amount": 2_000_000, "due_on": days(20)},
		},
	}))
	an := a.student("An")
	a.enroll(class, an, day(lastMonth(1)))

	for range 2 {
		charges := a.tuition(an).items("charges")
		require.Len(t, charges, 2)
		assert.Equal(t, 1_000_000, where(charges, "due_on", days(5)).number("owed"))
		assert.Equal(t, 2_000_000, where(charges, "due_on", days(20)).number("owed"))
		assert.Empty(t, a.tasks().items("to_charge"))
	}
}

// Scenario: E2E-TUI-005.
func TestNewPricesLeaveIssuedStatements(t *testing.T) {
	t.Parallel()

	a := center(t)
	policy := a.monthly(800_000)
	class, students := a.inClass("6A", 4, policy, "An")
	a.issue(lastMonth(1))

	terms := object{"amount": 900_000, "monthly_due": "START"}
	first := today().AddDate(0, 0, 1-today().Day())
	changed := a.put("/tuition-policies/"+policy.text("id"), object{"name": "Giá mới", "effective_from": day(first), "terms": terms})
	assert.Equal(t, 900_000, changed.obj("current").number("amount"))

	enrollment := a.get("/classes/" + class.text("id") + "/tuition").items("enrollments")[0]
	a.put("/enrollments/"+enrollment.text("enrollment_id")+"/tuition", object{
		"policy_id": nil, "discount_percent": 10, "discount_amount": 0, "discount_reason": "Anh em", "discount_until": "",
	})
	assert.Equal(t, 800_000, a.tuition(students[0]).number("owed"))
	assert.Empty(t, a.tasks().items("changed"))

	// The next month has the new price and the discount.
	a.create("/classes/"+class.text("id")+"/sessions", timeOf(days(0), "08:00"))
	assert.Equal(t, 810_000, lineOf(a.month(today()), "An"))
}

// Scenario: E2E-TUI-006.
func TestClassThatOpensMidMonth(t *testing.T) {
	t.Parallel()

	a := center(t)
	opened := monthAgo(2, 20)
	class := a.class("6A", daily(opened, lastMonth(25)), nil)
	a.put("/classes/"+class.text("id")+"/tuition", object{"policy_id": a.monthly(800_000)["id"], "period_day": 20})
	a.enroll(class, a.student("An"), day(opened))

	calculation := a.month(opened).items("lines")[0].obj("calculation")
	assert.Equal(t, []string{day(opened), day(lastMonth(19))}, []string{calculation.text("from"), calculation.text("to")})
	assert.Equal(t, 800_000, calculation.number("amount"), "a full month")
}

// Scenario: E2E-TUI-007.
func TestCanceledLessonIsMadeUpAndNotDeducted(t *testing.T) {
	t.Parallel()

	a := center(t)
	class, _ := a.inClass("6A", 8, a.monthly(800_000), "An")
	a.post("/sessions/"+a.pastLessons(class)[3]+"/cancel", object{"reason": cancelReason})
	assert.Equal(t, 800_000, lineOf(a.month(lastMonth(1)), "An"))

	owed := a.get("/owed-makeups").items("students")
	require.Len(t, owed, 1)
	assert.Equal(t, true, owed[0].items("lessons")[0]["canceled"])
}

// Scenario: E2E-TUI-008.
func TestJoinACourseLate(t *testing.T) {
	t.Parallel()

	a := center(t)
	class := a.pastClass("Luyện thi", 10, a.course("NONE"))
	an := a.student("An")
	a.enroll(class, an, day(lastMonth(7)))
	assert.Equal(t, 2_250_000, a.tuition(an).number("owed"), "18 of 24 lessons")
}

// Scenario: E2E-TUI-009.
func TestLeaveACourse(t *testing.T) {
	t.Parallel()

	for _, one := range []struct {
		leaving                  string
		credit, reserved, amount int
	}{
		{"NONE", 0, 0, 0},
		{"REFUND", 1_750_000, 0, 1_750_000},
		{"RESERVE", 0, 14, 1_750_000},
	} {
		t.Run(one.leaving, func(t *testing.T) {
			t.Parallel()

			a := center(t)
			class := a.pastClass("Luyện thi", 10, a.course(one.leaving))
			an := a.student("An")
			enrollment := a.enroll(class, an, day(lastMonth(1)))
			a.receive(true, an, 3_000_000)
			a.change(class, enrollment, "WITHDRAW", days(-1))

			if one.leaving == "NONE" {
				assert.Empty(t, a.tasks().items("to_settle"), "nothing to decide")
			} else {
				task := a.tasks().items("to_settle")[0]
				assert.Equal(t, one.leaving, task.text("on_leaving"))
				assert.Equal(t, []int{24, 10, 14, one.amount}, task.numbers("sessions", "had", "unused", "amount"))
				a.settle(enrollment, one.amount, one.leaving)
			}

			of := a.tuition(an)
			assert.Equal(t, []int{0, one.credit}, of.numbers("owed", "credit"))

			reserved := 0
			for _, kept := range of.items("reserved") {
				reserved += kept.number("sessions")
			}

			assert.Equal(t, one.reserved, reserved)
		})
	}
}

// reserving is a student who left a course of 24 lessons after 10 and kept 14.
func (a *actor) reserving(course object) object {
	a.t.Helper()

	first, an := a.pastClass("Khóa cũ", 10, course), a.student("An")
	enrollment := a.enroll(first, an, day(lastMonth(1)))
	a.change(first, enrollment, "WITHDRAW", days(-1))
	a.settle(enrollment, 1_750_000, "RESERVE")

	return an
}

// Scenario: E2E-TUI-010.
func TestComeBackWithReservedLessons(t *testing.T) {
	t.Parallel()

	a := center(t)
	course := a.course("RESERVE")
	an := a.reserving(course)
	assert.Equal(t, 14, a.tuition(an).items("reserved")[0].number("sessions"))

	a.enroll(a.pastClass("Khóa mới", 10, course), an, days(0))

	of := a.tuition(an)
	assert.Equal(t, 3_000_000, of.number("owed"), "only the first course")
	assert.Empty(t, of.items("reserved"))
	assert.Empty(t, a.tasks().items("to_charge"))
}

// Scenario: E2E-TUI-011.
func TestReservedLessonsThatAreNotEnough(t *testing.T) {
	t.Parallel()

	a := center(t)
	course := a.course("RESERVE")
	an := a.reserving(course)
	enrollment := a.enroll(a.pastClass("Khóa mới", 6, course), an, days(0))

	assert.Equal(t, 3_000_000, a.tuition(an).number("owed"), "nothing is charged by itself")
	assert.Equal(t, []int{14, 4, 500_000}, a.tasks().items("to_charge")[0].numbers("reserved", "sessions", "amount"))

	a.post("/tuition-charges", charging(enrollment, 0, 500_000))
	assert.Equal(t, 3_500_000, a.tuition(an).number("owed"))
	assert.Empty(t, a.tuition(an).items("reserved"))
}

// Scenario: E2E-TUI-012.
func TestAttendanceUsesThePackage(t *testing.T) {
	t.Parallel()

	a := center(t)
	class, students := a.inClass("6A", 8, a.packages(150_000, 12), "An")
	an, lessons := students[0], a.pastLessons(class)
	a.markAll(lessons[:5], an, "PRESENT")
	a.mark(lessons[5], an, "LATE")
	a.mark(lessons[6], an, "EXCUSED")
	a.mark(lessons[7], an, "ABSENT")
	assert.Equal(t, 6, a.left(an))
}

// Scenario: E2E-TUI-013.
func TestCorrectionsReturnTheSession(t *testing.T) {
	t.Parallel()

	a := center(t)
	class, students := a.inClass("6A", 1, a.packages(150_000, 12), "An")
	an, lesson := students[0], a.pastLessons(class)[0]
	a.mark(lesson, an, "PRESENT")
	assert.Equal(t, 11, a.left(an))

	a.post(sheetOf(lesson), marking("Nhầm", an, "ABSENT", 1))
	assert.Equal(t, 12, a.left(an))

	// The phone sends it again after losing its connection.
	a.together(http.MethodPost, sheetOf(lesson), marking("Nhầm", an, "ABSENT", 1))
	assert.Equal(t, 12, a.left(an))
}

// Scenario: E2E-TUI-014.
func TestLeaveWithSessionsLeft(t *testing.T) {
	t.Parallel()

	a := center(t)
	class := a.pastClass("6A", 5, a.packages(150_000, 12))
	an := a.student("An")
	enrollment := a.enroll(class, an, day(lastMonth(1)))
	a.markAll(a.pastLessons(class), an, "PRESENT")
	a.receive(true, an, 1_800_000)
	a.change(class, enrollment, "WITHDRAW", days(-1))

	assert.Equal(t, []int{12, 5, 7, 1_050_000}, a.tasks().items("to_settle")[0].numbers("sessions", "had", "unused", "amount"))
	a.refused(http.StatusConflict, tuitionMoved, http.MethodPost, "/enrollments/"+enrollment+"/settlement",
		object{"amount": 1_000_000, "leaving": "REFUND"})
	assert.Equal(t, []int{0, 1_050_000}, a.settle(enrollment, 1_050_000, "REFUND").numbers("owed", "credit"))
}

// Scenario: E2E-TUI-015.
func TestGoingBeyondThePackage(t *testing.T) {
	t.Parallel()

	a := center(t)
	class := a.pastClass("6A", 13, a.packages(150_000, 12))
	an := a.student("An")
	enrollment := a.enroll(class, an, day(lastMonth(1)))
	lessons := a.pastLessons(class)

	a.markAll(lessons[:9], an, "PRESENT")
	assert.Empty(t, a.tasks().items("to_charge"), "three left")
	a.mark(lessons[9], an, "PRESENT")
	assert.Equal(t, 2, a.tasks().items("to_charge")[0].number("sessions_left"), "time for the next one")

	a.markAll(lessons[10:], an, "PRESENT")
	assert.Equal(t, -1, a.left(an))

	task := a.tasks().items("to_charge")[0]
	a.post("/tuition-charges", charging(enrollment, task.number("packages"), 1_800_000))
	assert.Equal(t, 11, a.left(an))
	assert.Equal(t, 3_600_000, a.tuition(an).number("owed"))
}

// Scenario: E2E-TUI-016.
func TestMakeupOrDiscountNotBoth(t *testing.T) {
	t.Parallel()

	a := center(t)
	reducing := a.policy("Giảm khi vắng", "MONTHLY",
		object{"amount": 800_000, "monthly_due": "START", "excused_absence_reduces": true})
	class, students := a.inClass("6A", 8, reducing, "An")
	an, lessons := students[0], a.pastLessons(class)
	prepaid, others := a.inClass("6B", 8, a.packages(100_000, 12), "Bình")
	binh, there := others[0], a.pastLessons(prepaid)

	a.mark(lessons[0], an, "EXCUSED")
	assert.Equal(t, 700_000, lineOf(a.month(lastMonth(1)), "An"))
	a.put(makeupOf(lessons[0], an), booking(there[0]))
	a.mark(there[0], an, "PRESENT")
	assert.Equal(t, 800_000, lineOf(a.month(lastMonth(1)), "An"), "made up, so not deducted")

	// A makeup takes one session of the package, for the lesson that was missed.
	a.mark(there[1], binh, "ABSENT")
	assert.Equal(t, 12, a.left(binh))
	a.put(makeupOf(there[1], binh), booking(lessons[7]))
	a.mark(lessons[7], binh, "PRESENT")
	assert.Equal(t, 11, a.left(binh))
}

// Scenario: E2E-TUI-017.
func TestAttendanceCorrectedAfterIssuing(t *testing.T) {
	t.Parallel()

	a := center(t)
	reducing := a.policy("Giảm khi vắng", "MONTHLY",
		object{"amount": 800_000, "monthly_due": "START", "excused_absence_reduces": true})
	class, students := a.inClass("6A", 8, reducing, "An")
	an := students[0]

	a.issue(lastMonth(1))
	a.receive(true, an, 800_000)
	a.mark(a.pastLessons(class)[0], an, "EXCUSED")

	assert.Equal(t, []int{0, 0}, a.tuition(an).numbers("owed", "credit"), "nothing changes by itself")

	task := a.tasks().items("changed")[0]
	assert.Equal(t, []int{800_000, 700_000}, []int{task.obj("before").number("amount"), task.obj("after").number("amount")})

	path := "/charges/" + task.text("charge_id")
	of := a.post(path+"/recalculation", object{"amount": 700_000, "apply": true})
	assert.Equal(t, []int{0, 100_000}, of.numbers("owed", "credit"))
	assert.Equal(t, -100_000, of.items("charges")[0].items("adjustments")[0].number("amount"))
	assert.Empty(t, a.tasks().items("changed"))

	// The accountant can also correct a charge with a reason.
	body := object{"amount": 50_000, "cost": 700_000, "reason": "Tiền sách"}

	a.refused(http.StatusBadRequest, required, http.MethodPost, path+"/adjustments", object{"amount": 50_000, "cost": 700_000, "reason": " "})
	assert.Equal(t, 750_000, a.post(path+"/adjustments", body).items("charges")[0].number("cost"))
}

// Scenario: E2E-TUI-018.
func TestOpeningDebts(t *testing.T) {
	t.Parallel()

	a := center(t)
	an := a.student("An")
	body := object{"due_on": days(-30), "debts": list{object{"student_id": an["id"], "amount": 700_000, "note": "tháng 11"}}}
	a.create("/opening-debts", body)
	a.refused(http.StatusConflict, tuitionMoved, http.MethodPost, "/opening-debts", body)

	assert.Equal(t, 700_000, a.get("/opening-debts").items("debts")[0].number("owed"))
	assert.Equal(t, []int{700_000, 700_000}, a.get("/debts?overdue=true").numbers("owed", "overdue"))

	text := a.get("/statements/" + a.statement(an).text("id") + "/reminder").text("text")
	assert.Contains(t, text, "Nợ cũ (tháng 11)")
	assert.Contains(t, text, "700.000đ")
}

// Scenario: E2E-TUI-019.
func TestOpeningSessions(t *testing.T) {
	t.Parallel()

	a := center(t)
	class, students := a.inClass("6A", 1, a.packages(100_000, 12), "An")
	an, path := students[0], "/classes/"+class.text("id")+"/tuition"

	before := a.get(path).items("enrollments")[0]
	after := a.create("/classes/"+class.text("id")+"/opening-sessions", object{"students": list{object{
		"enrollment_id": before["enrollment_id"], "sessions": 5, "unit_price": 90_000,
		"packages": before["packages"], "unpaid_package": before["unpaid_package"],
	}}}).items("enrollments")[0]
	assert.Equal(t, 5, after.number("sessions_left"))
	assert.Zero(t, a.tuition(an).number("owed"), "those were paid for elsewhere")

	a.mark(a.pastLessons(class)[0], an, "PRESENT")
	assert.Equal(t, 4, a.get(path).items("enrollments")[0].obj("opening").number("left"))

	a.mark(a.pastLessons(class)[0], an, "NOT_MARKED")

	undo := "/enrollments/" + before.text("enrollment_id") + "/opening-sessions/" + after.obj("opening").text("id") + "/reversal"
	assert.Nil(t, a.post(undo, nil).items("enrollments")[0]["opening"])
}
