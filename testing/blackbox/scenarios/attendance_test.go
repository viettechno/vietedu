package scenarios_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// inClass enrolls new students in a class with some lessons last month.
func (a *actor) inClass(name string, lessons int, policy object, students ...string) (class object, enrolled []object) {
	a.t.Helper()

	class = a.pastClass(name, lessons, policy)
	for _, student := range students {
		enrolled = append(enrolled, a.student(student))
		a.enroll(class, enrolled[len(enrolled)-1], day(lastMonth(1)))
	}

	return class, enrolled
}

func makeupOf(lesson string, student object) string {
	return sheetOf(lesson) + "/" + student.text("id") + "/makeup"
}

func booking(lesson string) object { return object{"session_id": lesson, "replaces": nil} }

// owed lists the lessons that the center owes, as "name: status".
func (a *actor) owed() []string {
	a.t.Helper()

	found := []string{}

	for _, student := range a.get("/owed-makeups").items("students") {
		for _, lesson := range student.items("lessons") {
			found = append(found, student.text("full_name")+": "+lesson.text("status"))
		}
	}

	return found
}

// Scenario: E2E-ATT-001.
func TestTakeAttendance(t *testing.T) {
	t.Parallel()

	a := center(t)
	class, students := a.inClass("6A", 1, nil, "An", "Bình", "Chi", "Dung")
	lesson := a.pastLessons(class)[0]

	marks := list{}
	for i, status := range []string{"PRESENT", "LATE", "EXCUSED", "ABSENT"} {
		marks = append(marks, object{"student_id": students[i]["id"], "status": status, "version": 0})
	}

	body := object{"reason": "", "marks": marks}
	sheet := a.post(sheetOf(lesson), body)
	assert.ElementsMatch(t, []string{"PRESENT", "LATE", "EXCUSED", "ABSENT"}, column(sheet.items("students"), "status"))
	assert.Equal(t, []string{"COMPLETED", "0"}, []string{sheet.obj("session").text("status"), sheet.obj("session").text("unmarked")})
	assert.Equal(t, "Cô Chủ", sheet.items("students")[0].text("marked_by"))

	assert.Equal(t, sheet, a.post(sheetOf(lesson), body), "sent twice is marked once")

	coming := a.class("6B", daily(today().AddDate(0, 0, 1), today().AddDate(0, 0, 1)), nil)
	a.enroll(coming, students[0], days(0))
	a.refused(http.StatusConflict, "session_not_today", http.MethodPost,
		sheetOf(a.lessons(coming, today(), today().AddDate(0, 0, 1))[0].text("id")), marking("", students[0], "PRESENT", 0))
}

// Scenario: E2E-ATT-002.
func TestCorrectionsNeedAReason(t *testing.T) {
	t.Parallel()

	a := center(t)
	class, students := a.inClass("6A", 1, nil, "An")
	lesson := a.pastLessons(class)[0]
	a.post(sheetOf(lesson), marking("", students[0], "PRESENT", 0))
	a.refused(http.StatusBadRequest, required, http.MethodPost, sheetOf(lesson), marking(" ", students[0], "ABSENT", 1))

	sheet := a.post(sheetOf(lesson), marking("Nhầm với Ánh", students[0], "ABSENT", 1))
	require.Len(t, sheet.items("corrections"), 1)

	one := sheet.items("corrections")[0]
	assert.Equal(t, []string{"PRESENT", "ABSENT", "Nhầm với Ánh", "Cô Chủ"},
		[]string{one.text("old_status"), one.text("new_status"), one.text("reason"), one.text("changed_by")})
}

// Scenario: E2E-ATT-003.
func TestTwoPeopleMarkAtOnce(t *testing.T) {
	t.Parallel()

	a := center(t)
	class, students := a.inClass("6A", 1, nil, "An")
	lesson := a.pastLessons(class)[0]
	a.post(sheetOf(lesson), marking("", students[0], "PRESENT", 0))

	// Both saw version 1. The second one must not undo the first unseen.
	other := a.hire("Lễ tân", "RECEPTIONIST")
	a.post(sheetOf(lesson), marking("Về sớm", students[0], "ABSENT", 1))
	other.refused(http.StatusConflict, "attendance_changed", http.MethodPost, sheetOf(lesson), marking("Đến muộn", students[0], "LATE", 1))
	assert.Equal(t, "ABSENT", a.attendance(lesson, students[0]).text("status"))
}

// Scenario: E2E-ATT-004.
func TestMakeUpForAMissedLesson(t *testing.T) {
	t.Parallel()

	a := center(t)
	class, students := a.inClass("6A", 1, nil, "An")
	an, missed := students[0], a.pastLessons(class)[0]
	there := a.pastLessons(a.pastClass("6B", 2, nil))
	path := makeupOf(missed, an)

	a.refused(http.StatusConflict, "not_missed", http.MethodPut, path, booking(there[0]))
	a.mark(missed, an, "EXCUSED")
	assert.Equal(t, []string{"An: EXCUSED"}, a.owed())

	a.put(path, booking(there[0]))
	assert.Empty(t, a.owed(), "a booked lesson is not owed")
	a.remove(path + "?session_id=" + there[0])
	assert.Equal(t, []string{"An: EXCUSED"}, a.owed())

	a.put(path, booking(there[1]))
	guest := a.attendance(there[1], an)
	assert.Equal(t, "6A", guest.obj("makeup_for").text("class_name"))
	a.mark(there[1], an, "PRESENT")
	assert.Empty(t, a.owed())
	a.refused(http.StatusConflict, "has_makeup", http.MethodPost, sheetOf(missed), marking("Nhầm", an, "PRESENT", 1))
}

// Scenario: E2E-ATT-005.
func TestSubstituteTeacher(t *testing.T) {
	t.Parallel()

	a := center(t)
	usual, substitute := a.hire("Cô Hoa", "TEACHER"), a.hire("Thầy Tú", "TEACHER")
	class := a.pastClass("6A", 2, nil, a.teaches(usual, "MAIN"))
	an := a.student("An")
	a.enroll(class, an, day(lastMonth(1)))

	lessons := a.pastLessons(class)
	substitute.refused(http.StatusNotFound, notFound, http.MethodGet, sheetOf(lessons[0]), nil)

	changed := a.put("/sessions/"+lessons[0]+"/teachers", object{"teachers": list{a.teaches(substitute, "MAIN")}})
	assert.Equal(t, []string{"Thầy Tú", "true"},
		[]string{changed.items("teachers")[0].text("display_name"), changed.items("teachers")[0].text("substitute")})

	substitute.mark(lessons[0], an, "PRESENT")
	substitute.refused(http.StatusNotFound, notFound, http.MethodGet, sheetOf(lessons[1]), nil)
	substitute.refused(http.StatusNotFound, notFound, http.MethodGet, "/classes/"+class.text("id"), nil)
	usual.mark(lessons[1], an, "PRESENT")
}

// Scenario: E2E-ATT-006.
func TestTeachersMarkTheirOwnClasses(t *testing.T) {
	t.Parallel()

	a := center(t)
	teacher, accountant := a.hire("Cô Hoa", "TEACHER"), a.hire("Kế toán", "ACCOUNTANT")
	an := a.student("An")
	mine := a.pastClass("6A", 1, nil, a.teaches(teacher, "MAIN"))
	other := a.pastClass("6B", 1, nil)
	a.enroll(mine, an, day(lastMonth(1)))
	a.enroll(other, an, day(lastMonth(1)))

	teacher.mark(a.pastLessons(mine)[0], an, "PRESENT")

	hidden, body := a.pastLessons(other)[0], marking("", an, "PRESENT", 0)
	teacher.refused(http.StatusNotFound, notFound, http.MethodPost, sheetOf(hidden), body)
	accountant.refused(http.StatusForbidden, forbidden, http.MethodPost, sheetOf(hidden), body)
	assert.Equal(t, "NOT_MARKED", a.attendance(hidden, an).text("status"))
}

// Scenario: E2E-ATT-007.
func TestNotMarkedIsNotAbsent(t *testing.T) {
	t.Parallel()

	a := center(t)
	class, students := a.inClass("6A", 2, a.packages(100_000, 12), "An", "Bình")
	a.mark(a.pastLessons(class)[0], students[0], "PRESENT")

	unmarked := a.lessons(class, lastMonth(1), lastMonth(28))
	assert.Equal(t, []string{"1", "2"}, column(unmarked, "unmarked"))
	assert.Equal(t, 11, a.tuition(students[0]).items("enrollments")[0].number("sessions_left"))
	assert.Equal(t, 12, a.tuition(students[1]).items("enrollments")[0].number("sessions_left"))
	assert.Empty(t, a.owed(), "nobody missed a lesson yet")
}

// Scenario: E2E-ATT-008.
func TestCanceledMakeup(t *testing.T) {
	t.Parallel()

	a := center(t)
	class, students := a.inClass("6A", 1, nil, "An")
	an, missed := students[0], a.pastLessons(class)[0]
	coming := a.class("6B", daily(today().AddDate(0, 0, 1), today().AddDate(0, 0, 2)), nil)
	there := a.lessons(coming, today(), today().AddDate(0, 0, 2))[0].text("id")

	a.mark(missed, an, "EXCUSED")
	a.put(makeupOf(missed, an), booking(there))
	a.post("/sessions/"+there+"/cancel", object{"reason": cancelReason})

	// The parent was told to come, so someone has to tell them.
	owed := a.get("/owed-makeups")
	require.Equal(t, 1, owed.number("dropped"))
	assert.Equal(t, "6B", owed.items("students")[0].items("lessons")[0].obj("dropped").text("class_name"))
	a.remove(sheetOf(missed) + "/" + an.text("id") + "/dropped-makeup?session_id=" + there)
	assert.Zero(t, a.get("/owed-makeups").number("dropped"))
	assert.Equal(t, []string{"An: EXCUSED"}, a.owed(), "still owed")
}

// Scenario: E2E-ATT-009.
func TestOverdueTuitionAtAttendance(t *testing.T) {
	t.Parallel()

	a := center(t)
	teacher, receptionist := a.hire("Cô Hoa", "TEACHER"), a.hire("Lễ tân", "RECEPTIONIST")
	class := a.pastClass("6A", 1, nil, a.teaches(teacher, "MAIN"))
	an, binh := a.student("An"), a.student("Bình")
	a.enroll(class, an, day(lastMonth(1)))
	a.enroll(class, binh, day(lastMonth(1)))

	for due, student := range map[string]object{days(-1): an, days(0): binh} {
		a.create("/opening-debts", object{"due_on": due, "debts": list{object{"student_id": student["id"], "amount": 500_000, "note": ""}}})
	}

	lesson := a.pastLessons(class)[0]
	label := func(by *actor, student object) []any {
		seen := by.attendance(lesson, student)

		return []any{seen["overdue"], seen["overdue_amount"]}
	}
	// Read from JSON, so numbers are floats.
	none, unpriced := []any{false, nil}, []any{true, nil}

	assert.Equal(t, []any{true, 500_000.0}, label(receptionist, an))
	assert.Equal(t, unpriced, label(teacher, an), "a teacher does not learn how much")
	assert.Equal(t, none, label(receptionist, binh), "today is the last day to pay")
	assert.Equal(t, none, label(teacher, binh))

	teacher.mark(lesson, an, "PRESENT")
	assert.Equal(t, "PRESENT", a.attendance(lesson, an).text("status"))

	part := receptionist.receive(false, an, 200_000)
	assert.Equal(t, []any{true, 500_000.0}, label(receptionist, an), "part of it is not enough")

	rest := receptionist.receive(false, an, 300_000)
	assert.Equal(t, none, label(receptionist, an), "the center has to confirm it, not the parent")
	assert.Equal(t, none, label(teacher, an))

	a.decide(rest, "REJECT")
	a.decide(part, "CONFIRM")
	assert.Equal(t, []any{true, 300_000.0}, label(receptionist, an))

	a.receive(true, an, 300_000)
	assert.Equal(t, none, label(receptionist, an))
}
