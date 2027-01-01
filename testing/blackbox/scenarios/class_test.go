package scenarios_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// times lists lessons as "date time status".
func times(lessons []object) []string {
	found := make([]string, len(lessons))
	for i, lesson := range lessons {
		found[i] = lesson.text("date") + " " + lesson.text("start_time") + " " + lesson.text("status")
	}

	return found
}

func timeOf(date, start string) object {
	return object{"date": date, "start_time": start, "duration_minutes": 60}
}

// Scenario: E2E-CLS-001.
func TestWeeklySchedule(t *testing.T) {
	t.Parallel()

	a := center(t)
	first := today().AddDate(0, 0, 1)
	class := a.class("Toán 6A", weekly(first, "18:00"), nil)
	assert.Contains(t, column(a.get("/class-options").items("subjects"), "name"), "Toán")

	planned := a.lessons(class, today(), first.AddDate(0, 0, 14))
	assert.Equal(t, []string{days(1) + " 18:00 SCHEDULED", days(8) + " 18:00 SCHEDULED", days(15) + " 18:00 SCHEDULED"}, times(planned))
	assert.Equal(t, planned, a.lessons(class, today(), first.AddDate(0, 0, 14)), "looking again makes nothing twice")

	// A new time from the second week on leaves the first lesson alone.
	a.put("/classes/"+class.text("id")+"/schedule", object{"from": days(8), "to": days(9), "slots": list{slot(weekdayOf(first), "19:30")}})
	assert.Equal(t, []string{days(1) + " 18:00 SCHEDULED", days(8) + " 19:30 SCHEDULED"},
		times(a.lessons(class, today(), first.AddDate(0, 0, 14))))

	overlapping := object{"from": days(1), "to": "", "slots": list{slot(1, "18:00"), slot(1, "19:00")}}
	a.refused(http.StatusBadRequest, "overlapping_slots", http.MethodPut, "/classes/"+class.text("id")+"/schedule", overlapping)
	a.refused(http.StatusConflict, "class_name_taken", http.MethodPost, "/classes",
		object{"name": "toán 6a", "subject": "Toán", "teachers": list{}})
	assert.Equal(t, "Toán 6 nâng cao", a.patch("/classes/"+class.text("id"), object{"subject": "Toán", "course": "Toán 6 nâng cao"}).text("course"))
}

// Scenario: E2E-CLS-002.
func TestMoveCancelAndAddLessons(t *testing.T) {
	t.Parallel()

	a := center(t)
	first := today().AddDate(0, 0, 1)
	class := a.class("6A", weekly(first, "18:00"), nil)
	lessons := a.lessons(class, today(), first.AddDate(0, 0, 7))
	require.Len(t, lessons, 2)

	path := "/sessions/" + lessons[0].text("id")
	a.refused(http.StatusConflict, "session_overlap", http.MethodPatch, path, timeOf(days(8), "18:30"))
	moved := a.patch(path, timeOf(days(2), "09:00"))
	assert.Equal(t, []string{days(2), days(1)}, []string{moved.text("date"), moved.text("planned_date")})

	next := "/sessions/" + lessons[1].text("id") + "/cancel"
	a.refused(http.StatusBadRequest, required, http.MethodPost, next, object{"reason": " "})
	a.post(next, object{"reason": cancelReason})
	a.create("/classes/"+class.text("id")+"/sessions", timeOf(days(4), "08:00"))

	assert.Equal(t, []string{days(2) + " 09:00 SCHEDULED", days(4) + " 08:00 SCHEDULED", days(8) + " 18:00 CANCELLED"},
		times(a.lessons(class, today(), first.AddDate(0, 0, 7))))
}

// Scenario: E2E-CLS-003.
func TestEnrollmentsThatNeedApproval(t *testing.T) {
	t.Parallel()

	a := center(t)
	an, binh := a.student("An"), a.student("Bình")
	class := a.class("6A", nil, nil)
	a.patch("/classes/"+class.text("id"), object{"needs_approval": true})

	first, second := a.enroll(class, an, days(0)), a.enroll(class, binh, days(0))
	of := func(enrollment string) string {
		return where(a.get("/classes/"+class.text("id")).items("enrollments"), "id", enrollment).text("status")
	}

	assert.Equal(t, []int{0, 2}, a.get("/classes/"+class.text("id")).numbers("students", "pending"))

	a.change(class, first, "APPROVE", "")
	a.change(class, second, "REJECT", "")
	assert.Equal(t, []string{"ACTIVE", "REJECTED"}, []string{of(first), of(second)})
	assert.Equal(t, []int{1, 0}, a.get("/classes/"+class.text("id")).numbers("students", "pending"))
}

// Scenario: E2E-CLS-004.
func TestPauseAndResume(t *testing.T) {
	t.Parallel()

	a := center(t)
	an := a.student("An")
	class := a.pastClass("6A", 8, a.monthly(800_000))
	enrollment := a.enroll(class, an, day(lastMonth(1)))
	lessons := a.pastLessons(class)
	a.mark(lessons[0], an, "PRESENT")

	a.change(class, enrollment, "PAUSE", day(lastMonth(3)))
	changed := a.change(class, enrollment, "RESUME", day(lastMonth(5))).items("enrollments")
	require.Len(t, changed, 1, "still the same enrollment")
	assert.Equal(t, []string{"ACTIVE", day(lastMonth(1)), day(lastMonth(3)), day(lastMonth(4))}, []string{
		changed[0].text("status"), changed[0].text("starts_on"), changed[0].text("paused_from"), changed[0].text("paused_to"),
	})

	assert.Equal(t, "PRESENT", a.attendance(lessons[0], an).text("status"))
	assert.Nil(t, a.attendance(lessons[2], an), "not expected while away")
	assert.Equal(t, 600_000, lineOf(a.month(lastMonth(1)), "An"), "6 of 8 lessons")
}

// Scenario: E2E-CLS-005.
func TestTransfer(t *testing.T) {
	t.Parallel()

	a := center(t)
	an := a.student("An")
	from, to := a.class("6A", nil, nil), a.class("6B", nil, nil)
	enrollment := a.enroll(from, an, days(-10))
	a.post("/classes/"+from.text("id")+"/enrollments/"+enrollment+"/changes",
		object{"action": "TRANSFER", "on": days(0), "to_class_id": to["id"]})

	found := a.get("/students/" + an.text("id")).items("enrollments")
	require.Len(t, found, 2)

	old, now := where(found, "class_name", "6A"), where(found, "class_name", "6B")
	assert.Equal(t, []string{"WITHDRAWN", days(-1)}, []string{old.text("status"), old.text("ends_on")})
	assert.Equal(t, []string{"ACTIVE", days(0)}, []string{now.text("status"), now.text("starts_on")})
	a.refused(http.StatusConflict, "already_enrolled", http.MethodPost, "/classes/"+to.text("id")+"/enrollments",
		object{"student_ids": list{an["id"]}, "starts_on": days(0)})
}

// Scenario: E2E-CLS-006.
func TestImportClasses(t *testing.T) {
	t.Parallel()

	a := center(t)
	a.hire("Trần Lan", "TEACHER")
	assert.NotEmpty(t, a.sheets("/v1/class-import-template"))

	file := workbook(t,
		[]any{"Tên lớp", "Môn", "Khóa", "Giáo viên", "Trợ giảng", "Lịch học", "Học từ ngày", "Đến ngày"},
		[]any{"Toán 6A", "Toán", "Toán 6", "cô Trần Lan", "", "T2 18h-19h30", days(0), ""},
		[]any{"Toán 6B", "Toán", "", "", "", "", "", ""},
		[]any{"Lý 8", "Lý", "", "", "", "tối thứ hai", days(0), ""},
	)
	rows := a.post("/class-imports/preview", file).items("rows")
	assert.Equal(t, []string{"READY", "READY", "ERROR"}, column(rows, "status"))
	assert.Empty(t, a.get("/classes").items("classes"), "a preview stores nothing")

	assert.Equal(t, []int{2, 0, 1}, a.create("/class-imports", file).numbers("added", "duplicates_skipped", "errors_skipped"))
	a.refused(http.StatusConflict, "nothing_to_import", http.MethodPost, "/class-imports", file)

	class := where(a.get("/classes").items("classes"), "name", "Toán 6A")
	assert.Equal(t, "Trần Lan", class.items("teachers")[0].text("display_name"))
	assert.Equal(t, "18:00", class.items("schedule")[0].text("start_time"))
	assert.Len(t, a.get("/classes").items("classes"), 2)
}

// Scenario: E2E-CLS-007.
func TestCancelForAHoliday(t *testing.T) {
	t.Parallel()

	a := center(t)
	a.class("6A", daily(today().AddDate(0, 0, 1), today().AddDate(0, 0, 4)), nil)
	a.class("6B", daily(today().AddDate(0, 0, 1), today().AddDate(0, 0, 4)), nil)

	all := func() []object { return a.get("/sessions?from=" + days(1) + "&to=" + days(4)).items("sessions") }

	ids := list{}

	for _, lesson := range all() {
		if lesson.text("date") <= days(2) {
			ids = append(ids, lesson["id"])
		}
	}

	stranger := "00000000-0000-4000-8000-000000000000"
	a.refused(http.StatusConflict, "sessions_changed", http.MethodPost, "/session-cancellations",
		object{"session_ids": append(list{stranger}, ids...), "reason": "Nghỉ Tết"})

	canceled := func() int {
		count := 0

		for _, lesson := range all() {
			if lesson.text("status") == "CANCELLED" {
				count++
			}
		}

		return count
	}
	assert.Zero(t, canceled(), "all of them or none")
	assert.Equal(t, 4, a.post("/session-cancellations", object{"session_ids": ids, "reason": "Nghỉ Tết"}).number("canceled"))
	assert.Equal(t, 4, canceled())
	assert.Len(t, all(), 8)
}

// Scenario: E2E-CLS-008.
func TestEndClass(t *testing.T) {
	t.Parallel()

	a := center(t)
	an := a.student("An")
	class := a.class("6A", daily(today().AddDate(0, 0, -2), today().AddDate(0, 0, 5)), nil)
	a.enroll(class, an, days(-2))
	a.refused(http.StatusConflict, "still_enrolled", http.MethodPatch, "/students/"+an.text("id"), object{"archived": true})

	ended := a.post("/classes/"+class.text("id")+"/end", object{"on": days(0)})
	assert.Equal(t, []string{"ENDED", "COMPLETED"}, []string{ended.text("status"), ended.items("enrollments")[0].text("status")})
	assert.Empty(t, a.lessons(class, today().AddDate(0, 0, 1), today().AddDate(0, 0, 5)))
	assert.Len(t, a.lessons(class, today().AddDate(0, 0, -2), today()), 3, "what took place stays")

	assert.Empty(t, a.get("/classes").items("classes"))
	assert.Len(t, a.get("/classes?ended=true").items("classes"), 1)
	a.refused(http.StatusConflict, "class_ended", http.MethodPost, "/classes/"+class.text("id")+"/sessions", timeOf(days(3), "08:00"))
	assert.Equal(t, true, a.patch("/students/"+an.text("id"), object{"archived": true})["archived"])
	assert.Equal(t, 1, a.get("/students?archived=true").number("total"))
	assert.Zero(t, a.get("/students").number("total"), fmt.Sprint(an["id"]))
}
