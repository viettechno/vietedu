//go:build integration

package learning_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func (p *person) makeup(missed, student object) string {
	return fmt.Sprintf("%s/%v/makeup", p.attendance(missed), student["id"])
}

// in books a makeup in session, instead of the one in the session before.
func in(session object, before ...object) object {
	body := object{"session_id": session["id"], "replaces": nil}
	if len(before) > 0 {
		body["replaces"] = before[0]["id"]
	}

	return body
}

func without(path string, session object) string {
	return fmt.Sprintf("%s?session_id=%v", path, session["id"])
}

func (p *person) lessons(class object, from, to int) []object {
	p.app.t.Helper()

	return p.sessions(from, to, fmt.Sprintf("&class_id=%v", class["id"]))
}

// status of the makeup of the only student of a sheet, or nil.
func made(sheet object) any {
	found, _ := items(sheet["students"])[0]["makeup"].(object)

	return found["status"]
}

func TestMakeup(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an, binh := p.add(newStudent("An", "0911111111")), p.add(newStudent("Bình", "0922222222"))
	mine, other := p.class("6A", daily()), p.class("6B", daily())
	p.enroll(mine, date(-1), an)
	p.enroll(other, date(-1), binh)

	missed := p.lessons(mine, -1, -1)[0]
	there := p.lessons(other, -1, 0)
	path := p.makeup(missed, an)

	p.refused(http.StatusConflict, "not_missed", "", http.MethodPut, path, in(there[1]))
	p.refused(http.StatusNotFound, "not_found", "", http.MethodPut, p.makeup(missed, binh), in(there[1]))
	p.must(http.StatusOK, http.MethodPost, p.attendance(missed), marking("", mark(an, "EXCUSED", 0)))
	p.refused(http.StatusConflict, "conflict", "", http.MethodPut, path, in(missed))

	// Booked twice is booked once.
	for range 2 {
		assert.Equal(t, "NOT_MARKED", made(p.must(http.StatusOK, http.MethodPut, path, in(there[0]))))
	}

	assert.InDelta(t, 2, p.lessons(other, -1, -1)[0]["unmarked"], 0)

	// Another lesson instead, for whoever saw the one before.
	p.refused(http.StatusConflict, "attendance_changed", "", http.MethodPut, path, in(there[1]))
	p.must(http.StatusOK, http.MethodPut, path, in(there[1], there[0]))
	p.refused(http.StatusConflict, "attendance_changed", "", http.MethodDelete, without(path, there[0]), nil)
	assert.Equal(t, []string{"Bình NOT_MARKED 0"}, marks(p.sheet(there[0])))

	guest := items(p.sheet(there[1])["students"])[0]
	assert.Equal(t, object{"session_id": missed["id"], "class_name": "6A", "date": date(-1)}, guest["makeup_for"])

	// ATT-02: someone who was there after all has nothing to make up for.
	p.refused(http.StatusConflict, "has_makeup", "", http.MethodPost, p.attendance(missed), marking("Nhầm", mark(an, "PRESENT", 1)))
	p.must(http.StatusOK, http.MethodPost, p.attendance(missed), marking("Nhầm", mark(an, "ABSENT", 1)))

	// Missing the makeup too allows another one, but only one can count.
	p.must(http.StatusOK, http.MethodPost, p.attendance(there[1]), marking("", mark(an, "ABSENT", 1)))
	p.refused(http.StatusConflict, "already_in_session", "", http.MethodPut, path, in(there[1]))
	p.refused(http.StatusConflict, "not_missed", "", http.MethodPut, p.makeup(there[1], an), in(there[0]))
	p.must(http.StatusOK, http.MethodPut, path, in(there[0]))
	p.refused(http.StatusConflict, "already_made_up", "", http.MethodPost, p.attendance(there[1]), marking("", mark(an, "PRESENT", 2)))
	version := items(p.sheet(there[0])["students"])[0]["version"]
	p.must(http.StatusOK, http.MethodPost, p.attendance(there[0]),
		marking("", object{"student_id": an["id"], "status": "LATE", "version": version}))
	p.refused(http.StatusConflict, "already_made_up", "", http.MethodDelete, without(path, there[0]), nil)

	// The lesson counts for the enrollment that missed it.
	var classID string

	a.scan(&classID, `SELECT DISTINCT e.class_id::text FROM learning.attendance_records r
		JOIN learning.enrollments e ON e.id = r.enrollment_id WHERE r.student_id = $1`, an["id"])
	assert.Equal(t, mine["id"], classID)
}

func TestMakeupSessionCanceled(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an := p.add(newStudent("An", "0911111111"))
	weekly := object{"schedule": schedule(date(0), "", slot(1, "18:00"), slot(2, "18:00"), slot(3, "18:00"))}
	mine, other := p.class("6A", weekly), p.class("6B", weekly)
	p.enroll(mine, date(0), an)
	p.enroll(other, date(0), p.add(newStudent("Bình", "0922222222")))

	// A lesson the center cancels is missed too, also ahead of its day.
	missed, there := p.lessons(mine, 1, 1)[0], p.lessons(other, 1, 3)
	cancel := func(session object) {
		p.must(http.StatusOK, http.MethodPost, fmt.Sprintf("%s/sessions/%v/cancel", p.org, session["id"]), object{"reason": "Nghỉ lễ"})
	}
	cancel(missed)
	assert.Equal(t, []any{false, true}, []any{p.sheet(missed)["can_mark"], p.sheet(missed)["can_make_up"]})

	path := p.makeup(missed, an)

	for i, drop := range []func(){
		func() { cancel(there[0]) },
		func() {
			p.must(http.StatusOK, http.MethodPut, p.classPath(other)+"/schedule", schedule(date(0), "", slot(2, "19:00"), slot(3, "18:00")))

			// The new time stands for that lesson, so nobody in the class missed it.
			gone := p.sheet(there[1])
			session, _ := gone["session"].(object)
			require.Equal(t, true, session["retired"])
			require.Equal(t, false, items(gone["students"])[0]["missed"])
		},
		func() { p.must(http.StatusOK, http.MethodPost, p.classPath(other)+"/end", object{"on": date(0)}) },
	} {
		assert.Equal(t, "NOT_MARKED", made(p.must(http.StatusOK, http.MethodPut, path, in(there[i]))))
		drop()
		assert.Nil(t, made(p.sheet(missed)), "free to go elsewhere")
		p.refused(http.StatusConflict, "conflict", "", http.MethodPut, path, in(there[i]))
	}

	// Called off, and booked there again.
	next := p.lessons(p.class("6C", weekly), 2, 2)[0]

	for range 2 {
		p.must(http.StatusOK, http.MethodPut, path, in(next))
		assert.Nil(t, made(p.must(http.StatusOK, http.MethodDelete, without(path, next), nil)))
	}

	p.must(http.StatusOK, http.MethodDelete, without(path, next), nil)
	assert.Empty(t, p.sheet(next)["students"])

	// CON-04 covers makeups as well, booked before the refusal or after it.
	p.must(http.StatusOK, http.MethodPut, path, in(next))
	p.answer(an, "DECLINED")
	assert.Equal(t, false, items(p.sheet(next)["students"])[0]["markable"])
	p.must(http.StatusOK, http.MethodDelete, without(path, next), nil)
	p.refused(http.StatusConflict, "consent_refused", "", http.MethodPut, path, in(next))
}

func TestWhoBooksMakeups(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	teacher, membership := p.hire("co", "TEACHER")
	accountant, _ := p.hire("ketoan", "ACCOUNTANT")
	stranger := a.center("khac")
	an := p.add(newStudent("An", "0911111111"))

	taught := daily()
	taught["teachers"] = list{object{"membership_id": membership, "role": "MAIN"}}
	mine, second, other := p.class("6A", taught), p.class("6B", taught), p.class("6C", daily())
	p.enroll(mine, date(-1), an)

	missed := p.lessons(mine, -1, -1)[0]
	path := p.makeup(missed, an)
	teacher.must(http.StatusOK, http.MethodPost, p.attendance(missed), marking("", mark(an, "ABSENT", 0)))

	// A teacher does not put students into the class of someone else.
	teacher.refused(http.StatusNotFound, "not_found", "", http.MethodPut, path, in(p.lessons(other, 0, 0)[0]))
	teacher.must(http.StatusOK, http.MethodPut, path, in(p.lessons(second, 0, 0)[0]))
	require.Equal(t, true, teacher.sheet(missed)["can_make_up"])

	booked := in(p.lessons(second, 0, 0)[0])
	accountant.refused(http.StatusForbidden, "forbidden", "", http.MethodPut, path, booked)
	accountant.refused(http.StatusForbidden, "forbidden", "", http.MethodDelete, without(path, missed), nil)
	stranger.refused(http.StatusNotFound, "not_found", "", http.MethodPut, stranger.org+path[len(p.org):], booked)
	stranger.refused(http.StatusNotFound, "not_found", "", http.MethodDelete, without(stranger.org+path[len(p.org):], missed), nil)

	// ORG-01, for the lesson to go to.
	theirs := stranger.lessons(stranger.class("6A", daily()), 0, 0)[0]
	p.refused(http.StatusNotFound, "not_found", "", http.MethodPut, path, in(theirs))
}

func TestMakeupNoLongerNeeded(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an, binh := p.add(newStudent("An", "0911111111")), p.add(newStudent("Bình", "0922222222"))
	weekly := object{"schedule": schedule(date(0), "", slot(3, "18:00"))}
	mine, other := p.class("6A", weekly), p.class("6B", weekly)
	enrolled := p.enroll(mine, date(0), an, binh)
	missed, there := p.lessons(mine, 3, 3)[0], p.lessons(other, 3, 3)[0]
	p.must(http.StatusOK, http.MethodPost, fmt.Sprintf("%s/sessions/%v/cancel", p.org, missed["id"]), object{"reason": "Nghỉ lễ"})

	for _, student := range []object{an, binh} {
		p.must(http.StatusOK, http.MethodPut, p.makeup(missed, student), in(there))
	}

	// An joins the other class, and has that lesson as its own.
	p.enroll(other, date(0), an)

	own := items(p.sheet(there)["students"])[0]
	assert.Equal(t, []any{"An", nil}, []any{own["full_name"], own["makeup_for"]})
	p.refused(http.StatusConflict, "already_in_session", "", http.MethodPut, p.makeup(missed, an), in(there))

	// Bình leaves before the lesson that was canceled.
	for _, enrollment := range items(enrolled["enrollments"]) {
		if enrollment["full_name"] == "Bình" {
			p.change(mine, enrollment, "WITHDRAW", date(0))
		}
	}

	assert.Len(t, items(p.sheet(there)["students"]), 1)
}

func TestMakeupOfWhoWasThere(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an := p.add(newStudent("An", "0911111111"))
	mine, other := p.class("6A", daily()), p.class("6B", daily())
	p.enroll(mine, date(-1), an)

	missed, there := p.lessons(mine, -1, -1)[0], p.lessons(other, -1, 0)
	mark := func(session object, status string) object {
		version := items(p.sheet(session)["students"])[0]["version"]

		return marking("Nhầm", object{"student_id": an["id"], "status": status, "version": version})
	}
	set := func(session object, status string) object {
		return p.must(http.StatusOK, http.MethodPost, p.attendance(session), mark(session, status))
	}

	// Absent from both, then present at the first: the second cannot count too.
	set(missed, "ABSENT")
	p.must(http.StatusOK, http.MethodPut, p.makeup(missed, an), in(there[0]))
	set(there[0], "ABSENT")
	set(missed, "PRESENT")
	p.refused(http.StatusConflict, "not_missed", "", http.MethodPost, p.attendance(there[0]), mark(there[0], "PRESENT"))
	assert.Empty(t, set(there[0], "NOT_MARKED")["students"], "a mark can always be taken back")
	set(missed, "ABSENT")
	p.must(http.StatusOK, http.MethodPut, p.makeup(missed, an), in(there[0]))
	set(there[0], "PRESENT")

	// The class was the student's own all along: marked again, the lesson is too.
	p.enroll(other, date(-1), an)
	assert.NotNil(t, items(p.sheet(there[0])["students"])[0]["makeup_for"])
	assert.Nil(t, items(set(there[0], "NOT_MARKED")["students"])[0]["makeup_for"])
	assert.Nil(t, made(p.sheet(missed)))
}

func TestMakeupOfWhoLeft(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an := p.add(newStudent("An", "0911111111"))
	mine, other := p.class("6A", daily()), p.class("6B", daily())
	enrolled := items(p.enroll(mine, date(-1), an)["enrollments"])[0]
	missed, there := p.lessons(mine, -1, -1)[0], p.lessons(other, -1, 0)
	p.must(http.StatusOK, http.MethodPost, p.attendance(missed), marking("", mark(an, "ABSENT", 0)))
	p.must(http.StatusOK, http.MethodPut, p.makeup(missed, an), in(there[0]))

	// A wrong tap, taken back, does not cancel the lesson of a class without students.
	p.must(http.StatusOK, http.MethodPost, p.classPath(other)+"/end", object{"on": date(0)})
	p.must(http.StatusOK, http.MethodPost, p.attendance(there[0]), marking("", mark(an, "LATE", 1)))
	p.must(http.StatusOK, http.MethodPost, p.attendance(there[0]), marking("Nhầm", mark(an, "NOT_MARKED", 2)))
	require.Len(t, items(p.sheet(there[0])["students"]), 1)

	// Whoever has left still may make up for it, until they are archived.
	p.change(mine, enrolled, "WITHDRAW", date(-1))
	require.Len(t, items(p.sheet(there[0])["students"]), 1)
	p.must(http.StatusOK, http.MethodPatch, p.path(an), object{"archived": true})
	assert.Empty(t, p.sheet(there[0])["students"])
	p.refused(http.StatusConflict, "student_archived", "", http.MethodPut, p.makeup(missed, an), in(there[0]))
}

func TestMakeupOfWhatNobodyMissed(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an := p.add(newStudent("An", "0911111111"))
	mine, other := p.class("6A", daily()), p.class("6B", daily())
	p.enroll(mine, date(0), an)

	missed, there := p.lessons(mine, 0, 0)[0], p.lessons(other, -1, -1)[0]
	p.must(http.StatusOK, http.MethodPost, p.attendance(missed), marking("", mark(an, "ABSENT", 0)))
	p.must(http.StatusOK, http.MethodPut, p.makeup(missed, an), in(there))
	p.must(http.StatusOK, http.MethodPost, p.attendance(there), marking("", mark(an, "ABSENT", 1)))
	p.must(http.StatusOK, http.MethodPost, p.classPath(other)+"/end", object{"on": date(0)})

	// The lesson is at another time today, and was marked too early.
	p.must(http.StatusOK, http.MethodPut, p.classPath(mine)+"/schedule", schedule(date(0), "", slot(0, "23:15")))
	p.must(http.StatusOK, http.MethodPost, p.attendance(missed), marking("", mark(an, "NOT_MARKED", 1)))
	p.refused(http.StatusConflict, "not_missed", "", http.MethodPost, p.attendance(there), marking("Nhầm", mark(an, "PRESENT", 2)))

	// Without its only guest, nothing is left of the lesson of the ended class.
	p.must(http.StatusOK, http.MethodPost, p.attendance(there), marking("Nhầm", mark(an, "NOT_MARKED", 2)))
	assert.Equal(t, "CANCELLED", p.lessons(other, -1, -1)[0]["status"])
}
