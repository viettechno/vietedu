//go:build integration

package learning_test

import (
	"fmt"
	"net/http"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func (p *person) attendance(session object) string {
	return fmt.Sprintf("%s/sessions/%v/attendance", p.org, session["id"])
}

func (p *person) sheet(session object) object {
	p.app.t.Helper()

	return p.must(http.StatusOK, http.MethodGet, p.attendance(session), nil)
}

// marks lists a sheet as "name status version".
func marks(sheet object) []string {
	found := []string{}
	for _, student := range items(sheet["students"]) {
		found = append(found, fmt.Sprintf("%v %v %v", student["full_name"], student["status"], student["version"]))
	}

	return found
}

func mark(student object, status string, version int) object {
	return object{"student_id": student["id"], "status": status, "version": version}
}

func marking(reason string, marks ...object) object {
	return object{"marks": append([]object{}, marks...), "reason": reason}
}

func (p *person) answer(student object, decision string) {
	p.app.t.Helper()
	p.must(http.StatusCreated, http.MethodPost, p.path(student)+"/consents", consent(student, decision, date(0)))
}

// daily has a lesson yesterday, which is over, and one today that is not.
func daily() object {
	return object{"schedule": schedule(date(-1), "", slot(-1, "18:00"), slot(0, "23:30"))}
}

func TestAttendance(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an, binh := p.add(newStudent("An", "0911111111")), p.add(newStudent("Bình", "0922222222"))
	class := p.class("6A", daily())
	p.enroll(class, date(-1), binh, an)

	found := p.sessions(-1, 1, "")
	require.Len(t, found, 2)
	yesterday, today := found[0], found[1]
	assert.InDelta(t, 2, yesterday["unmarked"], 0)
	assert.InDelta(t, 0, today["unmarked"], 0, "it has not begun")

	// CON-03: no answer about consent only warns. ATT-01: not marked is not absent.
	sheet := p.sheet(yesterday)
	assert.Equal(t, []string{"An NOT_MARKED 0", "Bình NOT_MARKED 0"}, marks(sheet))
	assert.Equal(t, []any{true, true}, []any{sheet["can_mark"], sheet["ended"]})
	assert.Equal(t, []any{"PENDING", true}, []any{items(sheet["students"])[0]["consent"], items(sheet["students"])[0]["markable"]})
	assert.Equal(t, false, p.sheet(today)["ended"])

	path := p.attendance(yesterday)

	for name, body := range map[string]object{
		"unknown status": marking("", mark(an, "HERE", 0)),
		"twice":          marking("", mark(an, "PRESENT", 0), mark(an, "LATE", 0)),
		"bad version":    marking("", mark(an, "PRESENT", -1)),
	} {
		t.Log(name)
		p.refused(http.StatusBadRequest, "invalid_request", "marks", http.MethodPost, path, body)
	}

	p.refused(http.StatusBadRequest, "required", "marks", http.MethodPost, path, marking(""))

	// Marking late is not a correction, so it needs no reason.
	first := marking("", mark(an, "PRESENT", 0))
	sheet = p.must(http.StatusOK, http.MethodPost, path, first)
	assert.Equal(t, []string{"An PRESENT 1", "Bình NOT_MARKED 0"}, marks(sheet))
	assert.Equal(t, "chu", items(sheet["students"])[0]["marked_by"])
	assert.Equal(t, []any{"COMPLETED", 1.0}, []any{sheet["session"].(object)["status"], sheet["session"].(object)["unmarked"]}) //nolint:forcetypeassert,errcheck // A test may panic.

	// PKG-02: the same request again changes nothing.
	assert.Equal(t, marks(sheet), marks(p.must(http.StatusOK, http.MethodPost, path, first)))

	// A correction keeps the old value, who changed it and why.
	p.refused(http.StatusBadRequest, "required", "reason", http.MethodPost, path, marking(" ", mark(an, "ABSENT", 1)))
	sheet = p.must(http.StatusOK, http.MethodPost, path, marking("Nhầm với Ánh", mark(an, "ABSENT", 1), mark(binh, "LATE", 0)))
	assert.Equal(t, []string{"An ABSENT 2", "Bình LATE 1"}, marks(sheet))

	corrections := items(sheet["corrections"])
	require.Len(t, corrections, 1, "only of what was marked before")
	assert.Equal(t, []any{an["id"], "PRESENT", "ABSENT", "Nhầm với Ánh", "chu"}, []any{
		corrections[0]["student_id"], corrections[0]["old_status"], corrections[0]["new_status"],
		corrections[0]["reason"], corrections[0]["changed_by"],
	})

	// Whoever looked before that correction cannot undo it unseen, nor in part.
	p.refused(http.StatusConflict, "attendance_changed", "", http.MethodPost, path, marking("x", mark(binh, "PRESENT", 1), mark(an, "PRESENT", 1)))
	p.refused(http.StatusConflict, "attendance_changed", "", http.MethodPost, path, first)
	assert.Equal(t, []string{"An ABSENT 2", "Bình LATE 1"}, marks(p.sheet(yesterday)))

	// During the lesson no reason is asked.
	p.must(http.StatusOK, http.MethodPost, p.attendance(today), marking("", mark(an, "ABSENT", 0)))
	p.must(http.StatusOK, http.MethodPost, p.attendance(today), marking("", mark(an, "LATE", 1)))
	assert.InDelta(t, 1, p.sessions(0, 0, "")[0]["unmarked"], 0, "Bình, also before it begins once someone is marked")

	// A lesson that took place is neither moved, canceled nor dropped by a new schedule.
	p.refused(http.StatusConflict, "conflict", "", http.MethodPost, fmt.Sprintf("%s/sessions/%v/cancel", p.org, yesterday["id"]), object{"reason": "x"})
	p.must(http.StatusOK, http.MethodPut, p.classPath(class)+"/schedule", schedule(date(-1), "", slot(3, "18:00")))
	assert.Equal(t, []string{date(-1) + " 18:00 COMPLETED", date(0) + " 23:30 COMPLETED"}, times(p.sessions(-1, 1, "")))

	var changes, audited int

	a.scan(&changes, `SELECT count(*) FROM learning.attendance_changes`)
	assert.Equal(t, 5, changes, "one for each change and none for the repeated request")
	a.scan(&audited, `SELECT count(*) FROM platform.audit_logs WHERE action = 'attendance.mark'`)
	assert.Equal(t, 4, audited)

	var log string

	a.scan(&log, `SELECT string_agg(coalesce(before::text, '') || coalesce(after::text, ''), '') FROM platform.audit_logs`)
	assert.NotContains(t, log+a.logs.String(), "Ánh")
}

// Attendance taken for the wrong lesson can be taken back, and the lesson canceled.
func TestTakingAttendanceBack(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	_, teacher := p.hire("co", "TEACHER")
	_, next := p.hire("moi", "TEACHER")
	an := p.add(newStudent("An", "0911111111"))
	extra := daily()
	extra["teachers"] = list{object{"membership_id": teacher, "role": "MAIN"}}
	class := p.class("6A", extra)
	p.enroll(class, date(-1), an)

	lesson := p.sessions(-1, -1, "")[0]
	p.must(http.StatusOK, http.MethodPost, p.attendance(lesson), marking("", mark(an, "PRESENT", 0)))

	// Who taught is kept, whoever teaches the class later.
	var minutes int

	a.scan(&minutes, `SELECT taught_minutes FROM learning.session_teachers WHERE membership_id = $1`, teacher)
	assert.Equal(t, 90, minutes)
	p.must(http.StatusOK, http.MethodPatch, p.classPath(class), object{"teachers": list{object{"membership_id": next, "role": "MAIN"}}})
	assert.Equal(t, []string{"co"}, taughtBy(p.sessions(-1, -1, "")[0]))
	assert.Equal(t, []string{"moi"}, taughtBy(p.sessions(0, 0, "")[0]))

	p.must(http.StatusOK, http.MethodPost, p.attendance(lesson), marking("Nhầm buổi", mark(an, "NOT_MARKED", 1)))

	back := p.sessions(-1, -1, "")[0]
	assert.Equal(t, []any{"SCHEDULED", 1.0, []string{"co"}}, []any{back["status"], back["unmarked"], taughtBy(back)})

	// Marked again later, it still counts for who taught it.
	p.must(http.StatusOK, http.MethodPost, p.attendance(lesson), marking("", mark(an, "LATE", 2)))
	assert.Equal(t, []string{"co"}, taughtBy(p.sessions(-1, -1, "")[0]))
	p.must(http.StatusOK, http.MethodPost, p.attendance(lesson), marking("Nhầm buổi", mark(an, "NOT_MARKED", 3)))

	canceled := p.must(http.StatusOK, http.MethodPost, fmt.Sprintf("%s/sessions/%v/cancel", p.org, lesson["id"]), object{"reason": "Nghỉ lễ"})
	assert.InDelta(t, 0, canceled["unmarked"], 0)
	assert.Equal(t, false, p.sheet(lesson)["can_mark"])
	p.refused(http.StatusConflict, "conflict", "", http.MethodPost, p.attendance(lesson), marking("", mark(an, "PRESENT", 4)))
}

// A lesson nobody marked in time was taught by whoever had the class then.
func TestLateAttendanceKeepsTheTeacher(t *testing.T) {
	t.Parallel()

	p := start(t).center("chu")
	_, before := p.hire("co", "TEACHER")
	_, after := p.hire("moi", "TEACHER")
	an := p.add(newStudent("An", "0911111111"))
	teaching := func(membership string) object {
		return object{"teachers": list{object{"membership_id": membership, "role": "MAIN"}}}
	}

	extra := daily()
	extra["teachers"] = teaching(before)["teachers"]
	class := p.class("6A", extra)
	p.enroll(class, date(-1), an)
	p.must(http.StatusOK, http.MethodPatch, p.classPath(class), teaching(after))

	lessons := p.sessions(-1, 0, "")
	for _, lesson := range lessons {
		p.must(http.StatusOK, http.MethodPost, p.attendance(lesson), marking("", mark(an, "PRESENT", 0)))
	}

	lessons = p.sessions(-1, 0, "")
	assert.Equal(t, []any{[]string{"co"}, []string{"moi"}}, []any{taughtBy(lessons[0]), taughtBy(lessons[1])})
}

// The history of attendance that was taken back cannot be deleted, but its lesson
// does not get in the way of a new schedule or of the end of the class.
func TestLessonWithoutAttendanceIsDropped(t *testing.T) {
	t.Parallel()

	p := start(t).center("chu")
	an := p.add(newStudent("An", "0911111111"))

	prepare := func(name string) object {
		class := p.class(name, daily())
		p.enroll(class, date(-1), an)

		lesson := p.sessions(0, 0, fmt.Sprintf("&class_id=%v", class["id"]))[0]
		p.must(http.StatusOK, http.MethodPost, p.attendance(lesson), marking("", mark(an, "PRESENT", 0)))
		p.must(http.StatusOK, http.MethodPost, p.attendance(lesson), marking("", mark(an, "NOT_MARKED", 1)))

		return class
	}
	today := func(class object) []string {
		return sorted(times(p.sessions(0, 0, fmt.Sprintf("&class_id=%v", class["id"]))))
	}

	changed := prepare("6A")
	p.must(http.StatusOK, http.MethodPut, p.classPath(changed)+"/schedule", schedule(date(0), "", slot(0, "23:15")))
	assert.Equal(t, []string{date(0) + " 23:15", date(0) + " 23:30 CANCELLED"}, today(changed))

	// The old time again: the canceled lesson does not stand for it.
	p.must(http.StatusOK, http.MethodPut, p.classPath(changed)+"/schedule", schedule(date(0), "", slot(0, "23:30")))
	assert.Equal(t, []string{date(0) + " 23:30", date(0) + " 23:30 CANCELLED"}, today(changed))

	ended := prepare("6B")
	p.must(http.StatusOK, http.MethodPost, p.classPath(ended)+"/end", object{"on": date(-1)})
	assert.Equal(t, []string{date(0) + " 23:30 CANCELLED"}, today(ended))
}

// Lessons that keep their former teachers can still be moved and dropped.
func TestChangesAfterANewTeacher(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	_, first := p.hire("co", "TEACHER")
	_, second := p.hire("moi", "TEACHER")
	an := p.add(newStudent("An", "0911111111"))
	teaches := func(class object, membership string) {
		p.must(http.StatusOK, http.MethodPatch, p.classPath(class),
			object{"teachers": list{object{"membership_id": membership, "role": "MAIN"}}})
	}

	class := p.class("6A", object{"schedule": schedule(date(-3), "", slot(-3, "18:00"), slot(-2, "18:00"), slot(-1, "18:00"))})
	p.enroll(class, date(-3), an)
	lessons := p.sessions(-3, -1, "")

	// Nobody taught the class yet, so nobody is credited with this lesson later.
	p.must(http.StatusOK, http.MethodPost, p.attendance(lessons[0]), marking("", mark(an, "PRESENT", 0)))
	teaches(class, first)
	teaches(class, second)
	assert.Empty(t, taughtBy(p.sessions(-3, -3, "")[0]))

	// Moved, a lesson is taught by whoever has the class then, for as long as it lasts.
	p.must(http.StatusOK, http.MethodPatch, fmt.Sprintf("%s/sessions/%v", p.org, lessons[1]["id"]),
		object{"date": date(0), "start_time": "08:00", "duration_minutes": 60})
	p.must(http.StatusOK, http.MethodPost, p.attendance(lessons[1]), marking("", mark(an, "PRESENT", 0)))
	assert.Equal(t, []string{"moi"}, taughtBy(p.sessions(0, 0, "")[0]))

	var minutes int

	a.scan(&minutes, `SELECT taught_minutes FROM learning.session_teachers WHERE session_id = $1`, lessons[1]["id"])
	assert.Equal(t, 60, minutes)

	p.must(http.StatusOK, http.MethodPut, p.classPath(class)+"/schedule", schedule(date(-1), "", slot(-1, "19:00")))
	assert.Equal(t, []string{date(-1) + " 19:00"}, times(p.sessions(-1, -1, "")))
	teaches(class, first)
	p.must(http.StatusOK, http.MethodPost, p.classPath(class)+"/end", object{"on": date(-2)})
	assert.Empty(t, p.sessions(-1, -1, ""))
}

// A lesson that has begun can be marked again, whatever the schedule is now.
func TestMarkingAgainAfterANewSchedule(t *testing.T) {
	t.Parallel()

	p := start(t).center("chu")
	an := p.add(newStudent("An", "0911111111"))
	class := p.class("6A", daily())
	p.enroll(class, date(-1), an)

	lesson := p.sessions(-1, -1, "")[0]
	p.must(http.StatusOK, http.MethodPost, p.attendance(lesson), marking("", mark(an, "PRESENT", 0)))
	p.must(http.StatusOK, http.MethodPut, p.classPath(class)+"/schedule", schedule(date(-1), "", slot(3, "18:00")))
	p.must(http.StatusOK, http.MethodPost, p.attendance(lesson), marking("Nhầm", mark(an, "NOT_MARKED", 1)))
	p.must(http.StatusOK, http.MethodPost, p.attendance(lesson), marking("", mark(an, "ABSENT", 2)))
}

// Attendance can also be taken back only after the schedule changed or the class ended.
func TestLateTakingBack(t *testing.T) {
	t.Parallel()

	p := start(t).center("chu")
	an := p.add(newStudent("An", "0911111111"))

	marked := func(name string) (class, lesson object) {
		class = p.class(name, daily())
		p.enroll(class, date(-1), an)
		lesson = p.sessions(0, 0, fmt.Sprintf("&class_id=%v", class["id"]))[0]
		p.must(http.StatusOK, http.MethodPost, p.attendance(lesson), marking("", mark(an, "PRESENT", 0)))

		return class, lesson
	}
	back := marking("", mark(an, "NOT_MARKED", 1))
	today := func(class object) []string {
		return sorted(times(p.sessions(0, 0, fmt.Sprintf("&class_id=%v", class["id"]))))
	}

	changed, lesson := marked("6A")
	p.must(http.StatusOK, http.MethodPut, p.classPath(changed)+"/schedule", schedule(date(0), "", slot(0, "23:15")))
	assert.Equal(t, []string{date(0) + " 23:30 COMPLETED"}, today(changed))
	p.must(http.StatusOK, http.MethodPost, p.attendance(lesson), back)
	assert.Equal(t, []string{date(0) + " 23:15", date(0) + " 23:30 CANCELLED"}, today(changed))

	ended, lesson := marked("6B")
	p.must(http.StatusOK, http.MethodPost, p.classPath(ended)+"/end", object{"on": date(-1)})
	p.must(http.StatusOK, http.MethodPost, p.attendance(lesson), back)
	assert.Equal(t, []string{date(0) + " 23:30 CANCELLED"}, today(ended))
}

// Who has a lesson follows from the days of their enrollment, not from its status now.
func TestWhoHasALesson(t *testing.T) {
	t.Parallel()

	p := start(t).center("chu")
	class := p.class("6A", object{"schedule": schedule(date(-3), "", slot(-3, "18:00"), slot(-2, "18:00"), slot(-1, "18:00"), slot(1, "18:00"))})
	students := map[string]object{}

	for i, name := range []string{"An", "Bình", "Chi", "Dung", "Em"} {
		students[name] = p.add(newStudent(name, fmt.Sprintf("091111111%d", i)))
	}

	enrolled := map[string]object{}

	for name, starts := range map[string]int{"An": -3, "Bình": -3, "Chi": -2, "Dung": -3, "Em": -3} {
		for _, enrollment := range items(p.enroll(class, date(starts), students[name])["enrollments"]) {
			enrolled[fmt.Sprint(enrollment["full_name"])] = enrollment
		}
	}

	p.change(class, enrolled["Bình"], "PAUSE", date(-2))
	p.change(class, enrolled["Bình"], "RESUME", date(-1))
	p.change(class, enrolled["Dung"], "WITHDRAW", date(-2))
	p.change(class, enrolled["Em"], "WITHDRAW", date(-4))

	lessons := p.sessions(-3, 1, "")
	require.Len(t, lessons, 4)

	for i, want := range [][]string{
		{"An NOT_MARKED 0", "Bình NOT_MARKED 0", "Dung NOT_MARKED 0"},
		{"An NOT_MARKED 0", "Chi NOT_MARKED 0", "Dung NOT_MARKED 0"},
		{"An NOT_MARKED 0", "Bình NOT_MARKED 0", "Chi NOT_MARKED 0"},
	} {
		assert.Equal(t, want, marks(p.sheet(lessons[i])))
		assert.InDelta(t, len(want), lessons[i]["unmarked"], 0)
	}

	p.refused(http.StatusConflict, "attendance_changed", "", http.MethodPost, p.attendance(lessons[1]),
		marking("", mark(students["Bình"], "PRESENT", 0)))
	p.refused(http.StatusConflict, "session_not_today", "", http.MethodPost, p.attendance(lessons[3]),
		marking("", mark(students["An"], "PRESENT", 0)))
	assert.Equal(t, false, p.sheet(lessons[3])["can_mark"])

	// A mark outlives a withdrawal that was entered late, and the end of the class.
	p.must(http.StatusOK, http.MethodPost, p.attendance(lessons[2]), marking("", mark(students["Chi"], "PRESENT", 0)))
	p.change(class, enrolled["Chi"], "WITHDRAW", date(-2))
	assert.Equal(t, []string{"An NOT_MARKED 0", "Bình NOT_MARKED 0", "Chi PRESENT 1"}, marks(p.sheet(lessons[2])))
	p.must(http.StatusOK, http.MethodPost, p.classPath(class)+"/end", object{"on": date(-1)})
	p.must(http.StatusOK, http.MethodPost, p.attendance(lessons[2]), marking("", mark(students["An"], "PRESENT", 0)))
	p.must(http.StatusOK, http.MethodPost, p.attendance(lessons[2]), marking("Đã nghỉ", mark(students["Chi"], "NOT_MARKED", 1)))
	assert.Equal(t, []string{"An PRESENT 1", "Bình NOT_MARKED 0"}, marks(p.sheet(lessons[2])))
	p.must(http.StatusOK, http.MethodPost, p.attendance(lessons[2]), marking("Đã nghỉ", mark(students["Chi"], "NOT_MARKED", 1)))
}

// CON-04: a refusal stops new attendance, and leaves what was there correctable.
func TestRefusedConsentStopsAttendance(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an, binh, chi := p.add(newStudent("An", "0911111111")), p.add(newStudent("Bình", "0922222222")), p.add(newStudent("Chi", "0933333333"))
	class := p.class("6A", daily())
	p.enroll(class, date(-1), an, binh, chi)
	p.answer(an, "GRANTED")

	found := p.sessions(-1, 1, "")
	yesterday, today := found[0], found[1]
	p.must(http.StatusOK, http.MethodPost, p.attendance(yesterday), marking("", mark(an, "PRESENT", 0)))

	p.answer(an, "WITHDRAWN")
	p.answer(binh, "DECLINED")

	markable := func(sheet object) []any {
		found := []any{}
		for _, student := range items(sheet["students"]) {
			found = append(found, student["markable"])
		}

		return found
	}

	assert.Equal(t, []any{true, false, true}, markable(p.sheet(yesterday)), "An has a mark that can be wrong")
	assert.Equal(t, []any{false, false, true}, markable(p.sheet(today)))
	assert.InDelta(t, 1, p.sessions(-1, -1, "")[0]["unmarked"], 0, "nobody waits for Bình's")

	for _, student := range []object{an, binh} {
		p.refused(http.StatusConflict, "consent_refused", "", http.MethodPost, p.attendance(today),
			marking("", mark(chi, "PRESENT", 0), mark(student, "PRESENT", 0)))
	}

	assert.Equal(t, []string{"An NOT_MARKED 0", "Bình NOT_MARKED 0", "Chi NOT_MARKED 0"}, marks(p.sheet(today)))

	p.must(http.StatusOK, http.MethodPost, p.attendance(yesterday), marking("Nhầm", mark(an, "ABSENT", 1)))
	p.must(http.StatusOK, http.MethodPost, p.attendance(yesterday), marking("Nhầm", mark(an, "NOT_MARKED", 2)))
	p.refused(http.StatusConflict, "consent_refused", "", http.MethodPost, p.attendance(yesterday), marking("", mark(an, "PRESENT", 3)))

	// They can change their mind.
	p.answer(binh, "GRANTED")
	p.must(http.StatusOK, http.MethodPost, p.attendance(today), marking("", mark(binh, "PRESENT", 0)))
}

// Of people who save at once, one wins and the others are told.
func TestConcurrentAttendance(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an := p.add(newStudent("An", "0911111111"))
	p.enroll(p.class("6A", daily()), date(-1), an)
	path := p.attendance(p.sessions(-1, -1, "")[0])

	var (
		group sync.WaitGroup
		mu    sync.Mutex
	)

	statuses := map[int]int{}

	for _, status := range []string{"PRESENT", "LATE", "ABSENT", "EXCUSED"} {
		body := fmt.Appendf(nil, `{"marks": [{"student_id": "%v", "status": "%s", "version": 0}]}`, an["id"], status)

		group.Go(func() {
			got, _ := p.send(http.MethodPost, path, body)

			mu.Lock()
			defer mu.Unlock()

			statuses[got]++
		})
	}

	group.Wait()
	assert.Equal(t, map[int]int{http.StatusOK: 1, http.StatusConflict: 3}, statuses)

	var changes int

	a.scan(&changes, `SELECT count(*) FROM learning.attendance_changes`)
	assert.Equal(t, 1, changes)
}

// Row-level security does not tell the members of one organization apart.
func TestWhoMarksWhichClass(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	teacher, membership := p.hire("co", "TEACHER")
	accountant, _ := p.hire("ketoan", "ACCOUNTANT")
	receptionist, _ := p.hire("letan", "RECEPTIONIST")
	stranger := a.center("khac")
	an := p.add(newStudent("An", "0911111111"))

	extra := daily()
	extra["teachers"] = list{object{"membership_id": membership, "role": "ASSISTANT"}}
	mine, other := p.class("6A", extra), p.class("6B", daily())
	enrolled := items(p.enroll(mine, date(-1), an)["enrollments"])[0]
	p.enroll(other, date(-1), an)

	in := func(class object) object { return p.sessions(-1, -1, fmt.Sprintf("&class_id=%v", class["id"]))[0] }
	body := marking("", mark(an, "PRESENT", 0))

	teacher.refused(http.StatusNotFound, "not_found", "", http.MethodGet, p.attendance(in(other)), nil)
	teacher.refused(http.StatusNotFound, "not_found", "", http.MethodPost, p.attendance(in(other)), body)

	assert.Equal(t, false, accountant.sheet(in(other))["can_mark"])
	accountant.refused(http.StatusForbidden, "forbidden", "", http.MethodPost, p.attendance(in(other)), body)

	receptionist.must(http.StatusOK, http.MethodPost, p.attendance(in(other)), body)

	// The student has left since, and yesterday still has to be marked.
	p.change(mine, enrolled, "WITHDRAW", date(-1))
	teacher.refused(http.StatusNotFound, "not_found", "", http.MethodGet, p.path(an), nil)
	assert.Equal(t, true, teacher.sheet(in(mine))["can_mark"])
	teacher.must(http.StatusOK, http.MethodPost, p.attendance(in(mine)), body)

	// ORG-01.
	stranger.refused(http.StatusNotFound, "not_found", "", http.MethodGet, p.attendance(in(mine)), nil)
	stranger.refused(http.StatusNotFound, "not_found", "", http.MethodPost, p.attendance(in(mine)), body)

	inTheirs := stranger.org + p.attendance(in(mine))[len(p.org):]
	stranger.refused(http.StatusNotFound, "not_found", "", http.MethodGet, inTheirs, nil)
	stranger.refused(http.StatusNotFound, "not_found", "", http.MethodPost, inTheirs, body)
}
