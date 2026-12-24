//go:build integration

package learning_test

import (
	"fmt"
	"maps"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var ict = time.FixedZone("ICT", 7*60*60)

// date is days from today, in Vietnam.
func date(days int) string { return time.Now().In(ict).AddDate(0, 0, days).Format(time.DateOnly) }

// weekday of the date that many days from today; Monday is 1.
func weekday(days int) int { return (int(time.Now().In(ict).AddDate(0, 0, days).Weekday())+6)%7 + 1 }

func slot(days int, start string) object {
	return object{"weekday": weekday(days), "start_time": start, "duration_minutes": 90}
}

func schedule(from, to string, slots ...object) object {
	return object{"from": from, "to": to, "slots": append([]object{}, slots...)}
}

func items(value any) []object {
	found := []object{}
	for _, item := range value.(list) { //nolint:forcetypeassert,errcheck // A test may panic.
		found = append(found, item.(object)) //nolint:forcetypeassert,errcheck // A test may panic.
	}

	return found
}

func (p *person) class(name string, extra object) object {
	p.app.t.Helper()

	body := object{"name": name, "subject": "Toán", "teachers": list{}}
	maps.Copy(body, extra)

	return p.must(http.StatusCreated, http.MethodPost, p.org+"/classes", body)
}

func (p *person) classPath(class object) string {
	return fmt.Sprintf("%s/classes/%v", p.org, class["id"])
}

func (p *person) sessions(from, to int, query string) []object {
	p.app.t.Helper()

	return items(p.must(http.StatusOK, http.MethodGet,
		fmt.Sprintf("%s/sessions?from=%s&to=%s%s", p.org, date(from), date(to), query), nil)["sessions"])
}

// times lists sessions as "date time", with their status unless they are planned.
func times(sessions []object) []string {
	found := []string{}

	for _, session := range sessions {
		text := fmt.Sprintf("%v %v", session["date"], session["start_time"])
		if session["status"] != "SCHEDULED" {
			text += fmt.Sprintf(" %v", session["status"])
		}

		found = append(found, text)
	}

	return found
}

func (p *person) enroll(class object, starts string, students ...object) object {
	p.app.t.Helper()

	ids := list{}
	for _, student := range students {
		ids = append(ids, student["id"])
	}

	return p.must(http.StatusCreated, http.MethodPost, p.classPath(class)+"/enrollments",
		object{"student_ids": ids, "starts_on": starts})
}

func (p *person) changes(class, enrollment object) string {
	return fmt.Sprintf("%s/enrollments/%v/changes", p.classPath(class), enrollment["id"])
}

func (p *person) change(class, enrollment object, action, on string) object {
	p.app.t.Helper()

	changed := p.must(http.StatusOK, http.MethodPost, p.changes(class, enrollment), object{"action": action, "on": on})
	for _, found := range items(changed["enrollments"]) {
		if found["id"] == enrollment["id"] {
			return found
		}
	}

	p.app.t.Fatal("the enrollment is gone")

	return nil
}

func TestClassRecord(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	_, teacher := p.hire("co", "TEACHER")
	_, assistant := p.hire("tro", "TEACHER")
	_, outsider := a.center("khac").hire("la", "TEACHER")

	created := p.class(" Toán  6A ", object{"course": "Toán 6 nâng cao", "teachers": list{
		object{"membership_id": assistant, "role": "ASSISTANT"}, object{"membership_id": teacher, "role": "MAIN"},
	}, "schedule": schedule(date(0), "", slot(0, "18:00"))})
	assert.Equal(t, "Toán 6A", created["name"])
	assert.Equal(t, false, created["needs_approval"])
	assert.Equal(t, "co", items(created["teachers"])[0]["display_name"], "the main teacher comes first")
	assert.Equal(t, date(0), items(created["schedule"])[0]["valid_from"])

	classes := p.org + "/classes"
	valid := func(change object) object {
		body := object{"name": "Mới", "subject": "Toán", "teachers": list{}}
		maps.Copy(body, change)

		return body
	}
	p.refused(http.StatusConflict, "class_name_taken", "name", http.MethodPost, classes, valid(object{"name": "toán 6a"}))
	p.refused(http.StatusBadRequest, "required", "subject", http.MethodPost, classes, valid(object{"subject": " "}))
	p.refused(http.StatusBadRequest, "invalid_request", "teachers", http.MethodPost, classes,
		valid(object{"teachers": list{object{"membership_id": outsider, "role": "MAIN"}}}))
	p.refused(http.StatusBadRequest, "invalid_date", "from", http.MethodPost, classes,
		valid(object{"schedule": schedule("2020-01-01", "")}))
	p.refused(http.StatusBadRequest, "invalid_date", "to", http.MethodPost, classes,
		valid(object{"schedule": schedule(date(0), date(-1))}))
	p.refused(http.StatusBadRequest, "overlapping_slots", "slots", http.MethodPost, classes,
		valid(object{"schedule": schedule(date(0), "", slot(0, "18:00"), slot(0, "19:29"))}))

	// The same names in another case are the same subject and course.
	p.class("6B", object{"subject": "TOÁN", "course": "toán 6 nâng cao"})
	p.class("6C", object{"subject": "Toan"})

	options := p.must(http.StatusOK, http.MethodGet, p.org+"/class-options", nil)
	assert.Equal(t, []object{
		{"name": "Toan", "courses": list{"Toan"}}, {"name": "Toán", "courses": list{"Toán 6 nâng cao"}},
	}, items(options["subjects"]))
	assert.Len(t, options["teachers"], 3, "the owner can teach too")

	// Someone who left stays on the class until it is changed, but is not added again.
	_, err := a.owner.Exec(t.Context(), `UPDATE identity.memberships SET status = 'REVOKED' WHERE id = $1`, teacher)
	require.NoError(t, err)

	keep := object{"teachers": list{object{"membership_id": teacher, "role": "ASSISTANT"}}, "needs_approval": true}
	changed := p.must(http.StatusOK, http.MethodPatch, p.classPath(created), keep)
	assert.Equal(t, false, items(changed["teachers"])[0]["active"])
	assert.Equal(t, true, changed["needs_approval"])
	assert.Equal(t, "Toán 6 nâng cao", changed["course"], "what is not sent stays")
	p.must(http.StatusOK, http.MethodPatch, p.classPath(created), object{"teachers": list{}})
	p.refused(http.StatusBadRequest, "invalid_request", "teachers", http.MethodPatch, p.classPath(created), keep)
	p.refused(http.StatusConflict, "class_name_taken", "name", http.MethodPatch, p.classPath(created), object{"name": "6b"})

	// ORG-02.
	var strays int

	a.scan(&strays, `SELECT count(*) FROM learning.classes k WHERE NOT EXISTS (
		SELECT FROM identity.branches b WHERE b.organization_id = k.organization_id AND b.id = k.branch_id AND b.is_default)`)
	assert.Zero(t, strays)
}

func TestWeeklySchedule(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	class := p.class("6A", object{"schedule": schedule(date(-7), "", slot(0, "18:00"), slot(1, "08:30"))})
	path := p.classPath(class)

	week := []string{date(0) + " 18:00", date(1) + " 08:30"}
	assert.Equal(t, append([]string{date(-7) + " 18:00", date(-6) + " 08:30"}, week...), times(p.sessions(-8, 6, "")))
	assert.Len(t, p.sessions(329, 363, ""), 10, "far ahead too")

	// Looking again, also by several people at once, makes nothing twice.
	var group sync.WaitGroup
	for range 4 {
		group.Go(func() { p.sessions(7, 48, "") })
	}

	group.Wait()

	var total, distinct int

	a.scan(&total, `SELECT count(*) FROM learning.class_sessions`)
	a.scan(&distinct, `SELECT count(DISTINCT starts_at) FROM learning.class_sessions`)
	assert.Equal(t, distinct, total)

	// A slot that stays keeps its sessions; past ones stay as they were.
	before := p.sessions(-7, 7, "")
	p.must(http.StatusOK, http.MethodPut, path+"/schedule", schedule(date(0), "", slot(0, "18:00"), slot(2, "09:00")))
	after := p.sessions(-7, 7, "")
	assert.Equal(t, []string{
		date(-7) + " 18:00", date(-6) + " 08:30", date(0) + " 18:00", date(2) + " 09:00", date(7) + " 18:00",
	}, times(after))
	assert.Equal(t, before[2]["id"], after[2]["id"])

	// A last day, then a later one.
	p.must(http.StatusOK, http.MethodPut, path+"/schedule", schedule(date(0), date(3), slot(0, "18:00"), slot(2, "09:00")))
	assert.Equal(t, []string{date(0) + " 18:00", date(2) + " 09:00"}, times(p.sessions(0, 20, "")))
	p.must(http.StatusOK, http.MethodPut, path+"/schedule", schedule(date(0), date(8), slot(0, "18:00"), slot(2, "09:00")))
	assert.Equal(t, []string{date(0) + " 18:00", date(2) + " 09:00", date(7) + " 18:00"}, times(p.sessions(0, 20, "")))

	// A change ahead shows next to the schedule of today, and can be replaced.
	next := p.must(http.StatusOK, http.MethodPut, path+"/schedule", schedule(date(7), "", slot(1, "10:00")))
	assert.Len(t, next["schedule"], 3)
	assert.Equal(t, []string{date(0) + " 18:00", date(2) + " 09:00", date(8) + " 10:00"}, times(p.sessions(0, 13, "")))
	p.must(http.StatusOK, http.MethodPut, path+"/schedule", schedule(date(1), ""))
	assert.Equal(t, []string{date(0) + " 18:00"}, times(p.sessions(0, 40, "")))

	for _, query := range []string{"", "?from=" + date(0) + "&to=" + date(42), "?from=" + date(0) + "&to=" + date(-1)} {
		status, _ := p.send(http.MethodGet, p.org+"/sessions"+query, nil)
		assert.Equal(t, http.StatusBadRequest, status, query)
	}
}

func TestMoveAndCancelSessions(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	class := p.class("6A", object{"schedule": schedule(date(0), "", slot(0, "18:00"), slot(2, "18:00"))})
	other := p.class("6B", object{"schedule": schedule(date(0), "", slot(0, "18:00"))})
	mine := fmt.Sprintf("&class_id=%v", class["id"])

	found := p.sessions(0, 13, mine)
	require.Equal(t, []string{date(0) + " 18:00", date(2) + " 18:00", date(7) + " 18:00", date(9) + " 18:00"}, times(found))

	at := func(session object) string { return fmt.Sprintf("%s/sessions/%v", p.org, session["id"]) }
	to := func(days int, start string) object {
		return object{"date": date(days), "start_time": start, "duration_minutes": 60}
	}

	moved := p.must(http.StatusOK, http.MethodPatch, at(found[0]), to(1, "09:00"))
	assert.Equal(t, found[0]["id"], moved["id"])
	assert.Equal(t, date(0), moved["planned_date"])
	assert.InDelta(t, 60, moved["duration_minutes"], 0)

	p.refused(http.StatusConflict, "session_overlap", "", http.MethodPatch, at(found[0]), to(2, "17:30"))
	p.refused(http.StatusBadRequest, "invalid_request", "start_time", http.MethodPatch, at(found[0]), to(2, "9:00"))
	// Sessions nobody has looked at yet count too.
	p.refused(http.StatusConflict, "session_overlap", "", http.MethodPost, p.classPath(class)+"/sessions", to(70, "18:30"))

	p.refused(http.StatusBadRequest, "required", "reason", http.MethodPost, at(found[1])+"/cancel", object{"reason": " "})
	p.must(http.StatusOK, http.MethodPost, at(found[1])+"/cancel", object{"reason": "Cô Lan ốm"})
	p.refused(http.StatusConflict, "conflict", "", http.MethodPost, at(found[1])+"/cancel", object{"reason": "x"})
	p.refused(http.StatusConflict, "conflict", "", http.MethodPatch, at(found[1]), to(3, "09:00"))

	p.must(http.StatusCreated, http.MethodPost, p.classPath(class)+"/sessions", to(2, "18:00"))

	// What people decided outlives a new schedule, even one that starts earlier.
	p.must(http.StatusOK, http.MethodPut, p.classPath(class)+"/schedule", schedule(date(-1), "", slot(3, "07:00")))
	assert.Equal(t, []string{
		date(1) + " 09:00", date(2) + " 18:00", date(2) + " 18:00 CANCELLED", date(3) + " 07:00", date(10) + " 07:00",
	}, sorted(times(p.sessions(0, 13, mine))))
	assert.Len(t, p.sessions(0, 13, fmt.Sprintf("&class_id=%v", other["id"])), 2)

	// The database itself keeps canceled sessions.
	var kept int

	a.scan(&kept, `SELECT count(*) FROM learning.class_sessions WHERE status = 'CANCELLED'`)
	assert.Equal(t, 1, kept)

	var audited string

	a.scan(&audited, `SELECT string_agg(coalesce(before::text, '') || coalesce(after::text, ''), '') FROM platform.audit_logs`)
	assert.NotContains(t, audited+a.logs.String(), "Cô Lan")

	p.must(http.StatusOK, http.MethodPost, p.classPath(class)+"/end", object{"on": date(0)})
	assert.Equal(t, []string{date(2) + " 18:00 CANCELLED"}, times(p.sessions(0, 40, mine)))
	p.refused(http.StatusConflict, "class_ended", "", http.MethodPost, p.classPath(class)+"/sessions", to(5, "09:00"))
}

// Correcting the first day, or bringing an old slot back, neither repeats
// lessons nor undoes what people decided about them.
func TestScheduleStartsEarlier(t *testing.T) {
	t.Parallel()

	p := start(t).center("chu")
	class := p.class("6A", object{"schedule": schedule(date(0), "", slot(0, "18:00"))})
	found := p.sessions(0, 13, "")
	at := fmt.Sprintf("%s/sessions/%v", p.org, found[0]["id"])
	next := fmt.Sprintf("%s/sessions/%v/cancel", p.org, found[1]["id"])

	p.must(http.StatusOK, http.MethodPatch, at, object{"date": date(1), "start_time": "09:00", "duration_minutes": 90})
	p.must(http.StatusOK, http.MethodPost, next, object{"reason": "Nghỉ lễ"})

	set := func(plan object) { p.must(http.StatusOK, http.MethodPut, p.classPath(class)+"/schedule", plan) }
	want := []string{date(-7) + " 18:00", date(1) + " 09:00", date(7) + " 18:00 CANCELLED"}

	set(schedule(date(-7), "", slot(0, "18:00")))
	assert.Equal(t, want, times(p.sessions(-14, 13, "")))

	set(schedule(date(-8), ""))
	set(schedule(date(5), "", slot(0, "18:00")))
	assert.Equal(t, append(want[1:], date(14)+" 18:00"), times(p.sessions(-14, 20, "")))
}

// A new time on the same day does not bring back a lesson that was canceled or
// moved, and a class never meets twice at once.
func TestScheduleRespectsDecisions(t *testing.T) {
	t.Parallel()

	p := start(t).center("chu")
	class := p.class("6A", object{"schedule": schedule(date(0), "", slot(1, "18:00"))})
	path := p.classPath(class)
	found := p.sessions(0, 20, "")
	extra := object{"date": date(16), "start_time": "18:30", "duration_minutes": 90}

	p.must(http.StatusOK, http.MethodPost, fmt.Sprintf("%s/sessions/%v/cancel", p.org, found[0]["id"]), object{"reason": "Nghỉ lễ"})
	p.must(http.StatusOK, http.MethodPatch, fmt.Sprintf("%s/sessions/%v", p.org, found[1]["id"]),
		object{"date": date(9), "start_time": "09:00", "duration_minutes": 90})
	p.must(http.StatusCreated, http.MethodPost, path+"/sessions", extra)

	want := []string{date(1) + " 18:00 CANCELLED", date(9) + " 09:00", date(16) + " 18:30"}

	for _, plan := range []object{
		schedule(date(0), "", slot(1, "18:30")),
		schedule(date(0), "", slot(2, "18:00")),
		schedule(date(0), "", slot(1, "18:00")),
	} {
		p.must(http.StatusOK, http.MethodPut, path+"/schedule", plan)

		got := times(p.sessions(0, 20, ""))
		assert.Subset(t, got, want)
		assert.NotContains(t, got, date(1)+" 18:30")
		assert.NotContains(t, got, date(8)+" 18:30")
		assert.NotContains(t, got, date(16)+" 18:00", "the extra lesson is at that time")
	}

	// Without the extra lesson, the weekly one is due after all.
	last := p.sessions(16, 16, "")[0]
	p.must(http.StatusOK, http.MethodPost, fmt.Sprintf("%s/sessions/%v/cancel", p.org, last["id"]), object{"reason": "Nhầm"})
	assert.Equal(t, 1, count(p.sessions(15, 16, ""), "SCHEDULED"))

	// Past midnight, into a lesson nobody has looked at yet.
	p.must(http.StatusOK, http.MethodPut, path+"/schedule", schedule(date(0), "", slot(0, "00:30")))
	p.refused(http.StatusConflict, "session_overlap", "", http.MethodPost, path+"/sessions",
		object{"date": date(69), "start_time": "23:00", "duration_minutes": 120})
}

func count(sessions []object, status string) int {
	found := 0

	for _, session := range sessions {
		if session["status"] == status {
			found++
		}
	}

	return found
}

// Only the lesson that was canceled stays away, not the other one of that day.
func TestTwoLessonsADay(t *testing.T) {
	t.Parallel()

	p := start(t).center("chu")
	class := p.class("6A", object{"schedule": schedule(date(0), "", slot(1, "08:00"), slot(1, "14:00"))})
	first := p.sessions(0, 6, "")[0]
	p.must(http.StatusOK, http.MethodPost, fmt.Sprintf("%s/sessions/%v/cancel", p.org, first["id"]), object{"reason": "Nghỉ lễ"})
	p.must(http.StatusOK, http.MethodPut, p.classPath(class)+"/schedule",
		schedule(date(0), "", slot(1, "08:30"), slot(1, "14:30")))
	assert.Equal(t, []string{date(1) + " 08:00 CANCELLED", date(1) + " 14:30"}, times(p.sessions(0, 6, "")))
}

func TestScheduleChangeKeepsWhatWasTaught(t *testing.T) {
	t.Parallel()

	p := start(t).center("chu")
	class := p.class("6A", object{"schedule": schedule(date(-7), "", slot(0, "00:00"))})
	path := p.classPath(class) + "/schedule"
	p.sessions(-7, 7, "")
	p.must(http.StatusOK, http.MethodPut, path, schedule(date(0), "", slot(1, "18:00")))
	assert.Equal(t, []string{date(-7) + " 00:00", date(0) + " 00:00", date(1) + " 18:00"}, times(p.sessions(-7, 7, "")))
}

// The last lesson of one schedule can run into the first of the next.
func TestScheduleKeepsTodayUnseen(t *testing.T) {
	t.Parallel()

	p := start(t).center("chu")
	class := p.class("6A", object{"schedule": schedule(date(-7), "", slot(0, "00:00"))})
	p.must(http.StatusOK, http.MethodPut, p.classPath(class)+"/schedule", schedule(date(0), "", slot(1, "18:00")))
	assert.Equal(t, []string{date(-7) + " 00:00", date(0) + " 00:00", date(1) + " 18:00"}, times(p.sessions(-7, 7, "")))
}

func TestScheduleChangeUndone(t *testing.T) {
	t.Parallel()

	p := start(t).center("chu")
	class := p.class("6A", object{"schedule": schedule(date(0), "", slot(1, "08:00"), slot(1, "10:00"))})
	path := p.classPath(class) + "/schedule"

	for _, lesson := range p.sessions(8, 8, "") {
		p.must(http.StatusOK, http.MethodPost, fmt.Sprintf("%s/sessions/%v/cancel", p.org, lesson["id"]), object{"reason": "Nghỉ lễ"})
	}

	canceled := []string{date(8) + " 08:00 CANCELLED", date(8) + " 10:00 CANCELLED"}

	p.must(http.StatusOK, http.MethodPut, path, schedule(date(3), "", slot(1, "14:00"), slot(1, "16:00")))
	assert.Equal(t, append(slices.Clone(canceled), date(15)+" 14:00", date(15)+" 16:00"), times(p.sessions(2, 15, "")))

	// One of the new ones is canceled too, and must stay so once the old times are back.
	third := p.sessions(15, 15, "")[0]
	p.must(http.StatusOK, http.MethodPost, fmt.Sprintf("%s/sessions/%v/cancel", p.org, third["id"]), object{"reason": "Nghỉ lễ"})
	p.must(http.StatusOK, http.MethodPut, path, schedule(date(3), "", slot(1, "08:00"), slot(1, "10:00")))
	assert.Equal(t, append(slices.Clone(canceled), date(15)+" 08:00", date(15)+" 14:00 CANCELLED"), times(p.sessions(2, 15, "")))
}

func TestLessonFromTheEveningBefore(t *testing.T) {
	t.Parallel()

	p := start(t).center("chu")
	class := p.class("6A", nil)
	path := p.classPath(class)
	early := p.must(http.StatusCreated, http.MethodPost, path+"/sessions",
		object{"date": date(7), "start_time": "00:15", "duration_minutes": 60})
	p.must(http.StatusOK, http.MethodPut, path+"/schedule", schedule(date(0), "", slot(6, "23:30")))
	assert.Equal(t, []string{date(7) + " 00:15"}, times(p.sessions(1, 8, "")))

	p.must(http.StatusOK, http.MethodPost, fmt.Sprintf("%s/sessions/%v/cancel", p.org, early["id"]), object{"reason": "Nhầm"})
	assert.Equal(t, []string{date(6) + " 23:30", date(7) + " 00:15 CANCELLED"}, times(p.sessions(1, 8, "")))
}

func TestEndedClassDropsMovedLesson(t *testing.T) {
	t.Parallel()

	p := start(t).center("chu")
	class := p.class("6A", object{"schedule": schedule(date(-2), "", slot(-1, "18:00"))})
	moved := p.sessions(-2, 4, "")[0]
	p.must(http.StatusOK, http.MethodPatch, fmt.Sprintf("%s/sessions/%v", p.org, moved["id"]),
		object{"date": date(5), "start_time": "09:00", "duration_minutes": 90})
	p.must(http.StatusOK, http.MethodPost, p.classPath(class)+"/end", object{"on": date(0)})
	assert.Empty(t, p.sessions(-2, 20, ""))
}

func TestSuccessiveSchedulesDoNotOverlap(t *testing.T) {
	t.Parallel()

	p := start(t).center("chu")
	late, early := slot(6, "23:30"), slot(7, "00:30")
	class := p.class("6A", object{"schedule": schedule(date(0), "", late)})
	p.must(http.StatusOK, http.MethodPut, p.classPath(class)+"/schedule", schedule(date(14), "", early))
	assert.Equal(t, []string{date(6) + " 23:30", date(13) + " 23:30", date(21) + " 00:30"}, times(p.sessions(0, 21, "")))
}

func sorted(texts []string) []string {
	slices.Sort(texts)

	return texts
}

func TestEnrollments(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an, binh := p.add(newStudent("An", "0911111111")), p.add(newStudent("Bình", "0922222222"))
	class := p.class("6A", nil)

	enrolled := p.enroll(class, date(-10), binh, an, an)
	list := items(enrolled["enrollments"])
	require.Len(t, list, 2)
	assert.Equal(t, "An", list[0]["full_name"])
	assert.Equal(t, "ACTIVE", list[0]["status"])
	assert.InDelta(t, 2, enrolled["students"], 0)

	path := p.classPath(class) + "/enrollments"
	body := object{"student_ids": []any{an["id"]}, "starts_on": date(0)}
	p.refused(http.StatusConflict, "already_enrolled", "student_ids", http.MethodPost, path, body)
	p.refused(http.StatusBadRequest, "required", "student_ids", http.MethodPost, path, object{"starts_on": date(0)})
	p.refused(http.StatusConflict, "still_enrolled", "", http.MethodPatch, p.path(an), object{"archived": true})

	// ENR-02: pausing and coming back keeps one enrollment, with the days away.
	p.refused(http.StatusConflict, "date_out_of_order", "on", http.MethodPost, p.changes(class, list[0]),
		object{"action": "PAUSE", "on": date(-11)})
	paused := p.change(class, list[0], "PAUSE", date(-5))
	assert.Equal(t, "SUSPENDED", paused["status"])
	p.refused(http.StatusConflict, "conflict", "", http.MethodPost, p.changes(class, list[0]),
		object{"action": "PAUSE", "on": date(-4)})

	back := p.change(class, list[0], "RESUME", date(-2))
	assert.Equal(t, []any{"ACTIVE", date(-10), "", date(-5), date(-3)},
		[]any{back["status"], back["starts_on"], back["ends_on"], back["paused_from"], back["paused_to"]})
	p.refused(http.StatusConflict, "date_out_of_order", "on", http.MethodPost, p.changes(class, list[0]),
		object{"action": "PAUSE", "on": date(-3)})

	// They came back a day later than was said.
	assert.Equal(t, date(-2), p.change(class, list[0], "RESUME", date(-1))["paused_to"])

	// A pause that is called off leaves no trace.
	p.change(class, list[0], "PAUSE", date(3))
	assert.Equal(t, date(-5), p.change(class, list[0], "RESUME", date(1))["paused_from"])

	// A transfer ends one enrollment and opens another.
	next := p.class("6B", nil)
	moving := object{"action": "TRANSFER", "on": date(0), "to_class_id": next["id"]}
	p.must(http.StatusOK, http.MethodPost, p.changes(class, list[0]), moving)

	classes := items(p.must(http.StatusOK, http.MethodGet, p.path(an), nil)["enrollments"])
	require.Len(t, classes, 2)
	assert.Equal(t, []any{"6B", "ACTIVE", date(0), ""},
		[]any{classes[0]["class_name"], classes[0]["status"], classes[0]["starts_on"], classes[0]["ends_on"]})
	assert.Equal(t, []any{"6A", "WITHDRAWN", date(-10), date(-1)},
		[]any{classes[1]["class_name"], classes[1]["status"], classes[1]["starts_on"], classes[1]["ends_on"]})

	// Coming back later is another enrollment, which cannot overlap the first.
	body["starts_on"] = date(-1)
	p.refused(http.StatusConflict, "date_out_of_order", "starts_on", http.MethodPost, path, body)
	p.enroll(class, date(0), an)

	// Someone who still comes until a day ahead is in the class, and not archived.
	leaving := p.add(newStudent("Dung", "0944444444"))
	later := p.class("6C", nil)
	last := items(p.enroll(later, date(0), leaving)["enrollments"])[0]
	p.change(later, last, "WITHDRAW", date(3))
	assert.InDelta(t, 1, p.must(http.StatusOK, http.MethodGet, p.classPath(later), nil)["students"], 0)
	p.refused(http.StatusConflict, "still_enrolled", "", http.MethodPatch, p.path(leaving), object{"archived": true})

	// Someone who leaves before the first day never came.
	never := p.enroll(class, date(5), p.add(newStudent("Chi", "0933333333")))
	chi := items(never["enrollments"])[slices.IndexFunc(items(never["enrollments"]), func(e object) bool { return e["full_name"] == "Chi" })]
	p.refused(http.StatusConflict, "date_out_of_order", "on", http.MethodPost, p.changes(class, chi),
		object{"action": "COMPLETE", "on": date(0)})
	assert.Empty(t, p.change(class, chi, "WITHDRAW", date(0))["ends_on"])

	ended := p.must(http.StatusOK, http.MethodPost, p.classPath(class)+"/end", object{"on": date(0)})
	for _, enrollment := range items(ended["enrollments"]) {
		assert.Contains(t, []any{"COMPLETED", "WITHDRAWN"}, enrollment["status"])
	}

	p.refused(http.StatusConflict, "class_ended", "", http.MethodPost, path, object{"student_ids": []any{binh["id"]}, "starts_on": date(1)})
	p.must(http.StatusOK, http.MethodPatch, p.path(binh), object{"archived": true})
	p.refused(http.StatusConflict, "student_archived", "student_ids", http.MethodPost, p.classPath(next)+"/enrollments",
		object{"student_ids": []any{binh["id"]}, "starts_on": date(1)})
	assert.Len(t, items(p.must(http.StatusOK, http.MethodGet, p.org+"/classes?ended=true", nil)["classes"]), 1)
}

// ENR-01: the class decides, whatever the organization's default is.
func TestApproval(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an := p.add(newStudent("An", "0911111111"))

	strict := p.class("6A", object{"needs_approval": true})
	waiting := p.enroll(strict, date(0), an)
	first := items(waiting["enrollments"])[0]
	assert.Equal(t, "PENDING", first["status"])
	assert.InDelta(t, 0, waiting["students"], 0)
	assert.InDelta(t, 1, waiting["pending"], 0)

	p.refused(http.StatusConflict, "conflict", "", http.MethodPost, p.changes(strict, first), object{"action": "PAUSE", "on": date(0)})
	assert.Equal(t, "REJECTED", p.change(strict, first, "REJECT", "")["status"])

	again := items(p.enroll(strict, date(0), an)["enrollments"])
	open := again[slices.IndexFunc(again, func(e object) bool { return e["status"] == "PENDING" })]
	assert.Equal(t, "ACTIVE", p.change(strict, open, "APPROVE", "")["status"])

	_, err := a.owner.Exec(t.Context(), `UPDATE identity.organizations SET enrollment_needs_approval = true`)
	require.NoError(t, err)
	assert.Equal(t, "PENDING", items(p.enroll(p.class("6B", nil), date(0), an)["enrollments"])[0]["status"])
	assert.Equal(t, "ACTIVE",
		items(p.enroll(p.class("6C", object{"needs_approval": false}), date(0), an)["enrollments"])[0]["status"])
}

// Teachers see their own classes, and there the students who come now.
func TestWhoSeesWhichClass(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an, binh, chi := p.add(newStudent("An", "0911111111")), p.add(newStudent("Bình", "0922222222")), p.add(newStudent("Chi", "0933333333"))
	teacher, membership := p.hire("co", "TEACHER")
	accountant, _ := p.hire("ketoan", "ACCOUNTANT")
	receptionist, _ := p.hire("letan", "RECEPTIONIST")
	stranger := a.center("khac")

	weekly := schedule(date(0), "", slot(0, "18:00"))
	mine := receptionist.class("6A", object{"teachers": []any{object{"membership_id": membership, "role": "MAIN"}}, "schedule": weekly})
	other := p.class("6B", object{"schedule": weekly})
	roster := items(p.enroll(mine, date(-5), an, binh)["enrollments"])
	p.enroll(other, date(-5), an, chi)

	names := func(who *person) []string {
		found := []string{}
		for _, class := range items(who.must(http.StatusOK, http.MethodGet, p.org+"/classes", nil)["classes"]) {
			found = append(found, fmt.Sprint(class["name"]))
		}

		return found
	}

	assert.Equal(t, []string{"6A", "6B"}, names(accountant))
	assert.Equal(t, []string{"6A"}, names(teacher))
	assert.Len(t, teacher.sessions(0, 6, ""), 1)
	assert.Len(t, accountant.sessions(0, 6, ""), 2)
	assert.Empty(t, teacher.sessions(0, 6, fmt.Sprintf("&class_id=%v", other["id"])))
	teacher.refused(http.StatusNotFound, "not_found", "", http.MethodGet, p.classPath(other), nil)

	seen := teacher.must(http.StatusOK, http.MethodGet, p.path(an), nil)
	assert.Len(t, seen["enrollments"], 1, "nor the other classes of a student")
	teacher.refused(http.StatusNotFound, "not_found", "", http.MethodGet, p.path(chi), nil)

	// Bình's last day is today, so the teacher still needs the name; An left yesterday.
	p.change(mine, roster[1], "WITHDRAW", date(0))
	p.change(mine, roster[0], "WITHDRAW", date(-1))

	now := items(teacher.must(http.StatusOK, http.MethodGet, p.classPath(mine), nil)["enrollments"])
	require.Len(t, now, 1)
	assert.Equal(t, "Bình", now[0]["full_name"])
	assert.Equal(t, []string{"Bình"}, teacher.names(""))
	assert.Len(t, items(accountant.must(http.StatusOK, http.MethodGet, p.classPath(mine), nil)["enrollments"]), 2)

	session := fmt.Sprintf("%s/sessions/%v", p.org, teacher.sessions(0, 6, "")[0]["id"])
	at := object{"date": date(1), "start_time": "09:00", "duration_minutes": 60}

	writes := []struct {
		method, path string
		body         any
	}{
		{http.MethodPost, p.org + "/classes", object{"name": "X", "subject": "X", "teachers": []any{}}},
		{http.MethodPatch, p.classPath(mine), object{"name": "X"}},
		{http.MethodPut, p.classPath(mine) + "/schedule", weekly},
		{http.MethodPost, p.classPath(mine) + "/end", object{"on": date(0)}},
		{http.MethodPost, p.classPath(mine) + "/sessions", at},
		{http.MethodPatch, session, at},
		{http.MethodPost, session + "/cancel", object{"reason": "X"}},
		{http.MethodPost, p.classPath(mine) + "/enrollments", object{"student_ids": []any{chi["id"]}, "starts_on": date(0)}},
		{http.MethodPost, p.changes(mine, roster[1]), object{"action": "COMPLETE", "on": date(0)}},
	}
	for _, write := range writes {
		teacher.refused(http.StatusForbidden, "forbidden", "", write.method, write.path, write.body)
		accountant.refused(http.StatusForbidden, "forbidden", "", write.method, write.path, write.body)
		stranger.refused(http.StatusNotFound, "not_found", "", write.method, write.path, write.body)
	}

	teacher.refused(http.StatusForbidden, "forbidden", "", http.MethodGet, p.org+"/class-options", nil)

	// ORG-01: IDs of another organization name nothing in one's own.
	theirs := stranger.class("6A", nil)
	inTheirs := func(path string) string { return stranger.org + path[len(p.org):] }

	for _, read := range []string{"/classes", "/class-options", "/sessions?from=" + date(0) + "&to=" + date(1)} {
		stranger.refused(http.StatusNotFound, "not_found", "", http.MethodGet, p.org+read, nil)
	}

	stranger.refused(http.StatusNotFound, "not_found", "", http.MethodGet, inTheirs(p.classPath(mine)), nil)
	stranger.refused(http.StatusNotFound, "not_found", "", http.MethodPatch, inTheirs(session), at)
	stranger.refused(http.StatusNotFound, "not_found", "student_ids", http.MethodPost, stranger.classPath(theirs)+"/enrollments",
		object{"student_ids": []any{an["id"]}, "starts_on": date(0)})
	p.refused(http.StatusNotFound, "not_found", "", http.MethodPost,
		p.changes(other, items(p.must(http.StatusOK, http.MethodGet, p.classPath(other), nil)["enrollments"])[0]),
		object{"action": "TRANSFER", "on": date(0), "to_class_id": theirs["id"]})
}
