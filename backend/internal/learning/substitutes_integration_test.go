//go:build integration

package learning_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// taughtBy lists the names of who teaches a session.
func taughtBy(session object) []string {
	names := []string{}
	for _, teacher := range items(session["teachers"]) {
		names = append(names, fmt.Sprint(teacher["display_name"]))
	}

	return names
}

func (p *person) sessionTeachers(session object) string {
	return fmt.Sprintf("%s/sessions/%v/teachers", p.org, session["id"])
}

func teachers(main string, assistants ...string) object {
	all := list{object{"membership_id": main, "role": "MAIN"}}
	for _, assistant := range assistants {
		all = append(all, object{"membership_id": assistant, "role": "ASSISTANT"})
	}

	return object{"teachers": all}
}

// A substitute sees and marks the one lesson, and nothing else of the class.
func TestSubstitute(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	teacher, usual := p.hire("co", "TEACHER")
	substitute, other := p.hire("thay", "TEACHER")
	an := p.add(newStudent("An", "0911111111"))
	extra := daily()
	extra["teachers"] = teachers(usual)["teachers"]
	class := p.class("6A", extra)
	p.enroll(class, date(-1), an)

	today := p.sessions(0, 0, "")[0]
	substitute.refused(http.StatusNotFound, "not_found", "", http.MethodGet, p.attendance(today), nil)

	changed := p.must(http.StatusOK, http.MethodPut, p.sessionTeachers(today), teachers(other))
	assert.Equal(t, []string{"thay"}, taughtBy(changed))
	assert.Equal(t, true, items(changed["teachers"])[0]["substitute"])
	assert.Equal(t, []string{"co"}, taughtBy(p.sessions(6, 6, "")[0]), "only this lesson")

	seen := substitute.sessions(-1, 7, "")
	require.Len(t, seen, 1)
	assert.Equal(t, []any{today["id"], false}, []any{seen[0]["id"], seen[0]["class_visible"]})
	assert.Equal(t, true, teacher.sessions(0, 0, "")[0]["class_visible"], "the class is still theirs")

	sheet := substitute.sheet(today)
	assert.Equal(t, []any{true, false}, []any{sheet["can_mark"], sheet["can_make_up"]})
	substitute.refused(http.StatusNotFound, "not_found", "", http.MethodGet, p.classPath(class), nil)
	substitute.refused(http.StatusNotFound, "not_found", "", http.MethodGet, p.path(an), nil)
	assert.Empty(t, substitute.names(""))
	substitute.refused(http.StatusNotFound, "not_found", "", http.MethodPost, p.attendance(p.sessions(-1, -1, "")[0]),
		marking("", mark(an, "PRESENT", 0)))

	substitute.must(http.StatusOK, http.MethodPost, p.attendance(today), marking("", mark(an, "PRESENT", 0)))
	assert.Equal(t, []string{"thay"}, taughtBy(p.sessions(0, 0, "")[0]), "the lesson counts for who taught it")

	var minutes int

	a.scan(&minutes, `SELECT taught_minutes FROM learning.session_teachers WHERE membership_id = $1`, other)
	assert.Equal(t, 90, minutes)

	// It was the usual teacher after all: also after the lesson, and the access ends.
	p.must(http.StatusOK, http.MethodPut, p.sessionTeachers(today), teachers(usual))
	assert.Equal(t, []string{"co"}, taughtBy(p.sessions(0, 0, "")[0]))
	assert.Empty(t, substitute.sessions(-1, 7, ""))
	substitute.refused(http.StatusNotFound, "not_found", "", http.MethodGet, p.attendance(today), nil)
	a.scan(&minutes, `SELECT count(*) FROM learning.session_teachers WHERE membership_id = $1 AND NOT substitute`, usual)
	assert.Equal(t, 1, minutes)
}

// A coming lesson follows the class again once it has the usual teachers, and
// lets go of who no longer teaches the class.
func TestSubstituteAndClassTeachers(t *testing.T) {
	t.Parallel()

	p := start(t).center("chu")
	former, first := p.hire("co", "TEACHER")
	_, second := p.hire("moi", "TEACHER")
	_, third := p.hire("thay", "TEACHER")
	extra := ahead()
	extra["teachers"] = teachers(first)["teachers"]
	class := p.class("6A", extra)
	lessons := p.sessions(1, 2, "")

	p.must(http.StatusOK, http.MethodPut, p.sessionTeachers(lessons[0]), teachers(third))
	p.must(http.StatusOK, http.MethodPut, p.sessionTeachers(lessons[0]), teachers(first))
	p.must(http.StatusOK, http.MethodPut, p.sessionTeachers(lessons[1]), teachers(third, first))
	p.must(http.StatusOK, http.MethodPatch, p.classPath(class), teachers(second))

	lessons = p.sessions(1, 2, "")
	assert.Equal(t, []string{"moi"}, taughtBy(lessons[0]))
	assert.ElementsMatch(t, []string{"thay", "moi"}, taughtBy(lessons[1]), "the new one comes in for who left")
	assert.Empty(t, former.sessions(1, 2, ""))

	// The substitute takes over the class: they are its teacher now.
	p.must(http.StatusOK, http.MethodPut, p.sessionTeachers(lessons[1]), teachers(third))
	p.must(http.StatusOK, http.MethodPatch, p.classPath(class), teachers(third))
	assert.Equal(t, false, items(p.sessions(2, 2, "")[0]["teachers"])[0]["substitute"])
	p.must(http.StatusOK, http.MethodPatch, p.classPath(class), teachers(second))
	assert.Equal(t, []string{"moi"}, taughtBy(p.sessions(2, 2, "")[0]), "it follows the class")
	p.must(http.StatusOK, http.MethodPut, p.sessionTeachers(lessons[1]), teachers(third))

	// Moved, a lesson is for the class to teach again.
	p.must(http.StatusOK, http.MethodPatch, fmt.Sprintf("%s/sessions/%v", p.org, lessons[1]["id"]),
		object{"date": date(3), "start_time": "08:00", "duration_minutes": 60})
	assert.Equal(t, []string{"moi"}, taughtBy(p.sessions(3, 3, "")[0]))
}

func TestWhoSetsSubstitutes(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	teacher, usual := p.hire("co", "TEACHER")
	accountant, _ := p.hire("ketoan", "ACCOUNTANT")
	receptionist, _ := p.hire("letan", "RECEPTIONIST")
	stranger := a.center("khac")
	_, elsewhere := stranger.hire("la", "TEACHER")
	extra := ahead()
	extra["teachers"] = teachers(usual)["teachers"]
	p.class("6A", extra)

	lessons := p.sessions(1, 2, "")
	path := p.sessionTeachers(lessons[0])

	teacher.refused(http.StatusForbidden, "forbidden", "", http.MethodPut, path, teachers(usual))
	accountant.refused(http.StatusForbidden, "forbidden", "", http.MethodPut, path, teachers(usual))
	stranger.refused(http.StatusNotFound, "not_found", "", http.MethodPut, path, teachers(elsewhere))
	stranger.refused(http.StatusNotFound, "not_found", "", http.MethodPut, stranger.sessionTeachers(lessons[0]), teachers(elsewhere))
	p.refused(http.StatusBadRequest, "invalid_request", "teachers", http.MethodPut, path, teachers(elsewhere))
	receptionist.must(http.StatusOK, http.MethodPut, path, teachers(usual))

	p.must(http.StatusOK, http.MethodPost, fmt.Sprintf("%s/sessions/%v/cancel", p.org, lessons[1]["id"]), object{"reason": "Nghỉ"})
	p.refused(http.StatusConflict, "conflict", "", http.MethodPut, p.sessionTeachers(lessons[1]), teachers(usual))
}

// A mistake can be undone, whatever became of the lesson or the class.
func TestTakingASubstituteBack(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	substitute, other := p.hire("thay", "TEACHER")
	_, usual := p.hire("co", "TEACHER")
	an := p.add(newStudent("An", "0911111111"))
	class := p.class("6A", ahead())
	p.enroll(class, date(-1), an)

	// The class has no teacher, so nobody to choose again.
	lessons := p.sessions(-1, 2, "")
	p.must(http.StatusOK, http.MethodPut, p.sessionTeachers(lessons[1]), teachers(other))
	require.Len(t, substitute.sessions(-1, 2, ""), 1)
	assert.Empty(t, taughtBy(p.must(http.StatusOK, http.MethodPut, p.sessionTeachers(lessons[1]), object{"teachers": list{}})))
	assert.Empty(t, substitute.sessions(-1, 2, ""))

	// Canceled, a lesson no longer opens its students.
	p.must(http.StatusOK, http.MethodPut, p.sessionTeachers(lessons[1]), teachers(other))
	substitute.sheet(lessons[1])
	p.must(http.StatusOK, http.MethodPost, fmt.Sprintf("%s/sessions/%v/cancel", p.org, lessons[1]["id"]), object{"reason": "Nghỉ"})
	substitute.refused(http.StatusNotFound, "not_found", "", http.MethodGet, p.attendance(lessons[1]), nil)

	// Who had the class then can be let in to mark a past lesson.
	p.must(http.StatusOK, http.MethodPatch, p.classPath(class), teachers(other))
	p.must(http.StatusOK, http.MethodPut, p.sessionTeachers(lessons[0]), teachers(other))
	p.must(http.StatusOK, http.MethodPatch, p.classPath(class), teachers(usual))
	substitute.refused(http.StatusNotFound, "not_found", "", http.MethodGet, p.attendance(lessons[0]), nil)
	p.must(http.StatusOK, http.MethodPut, p.sessionTeachers(lessons[0]), teachers(other))
	substitute.must(http.StatusOK, http.MethodPost, p.attendance(lessons[0]), marking("", mark(an, "PRESENT", 0)))

	// The class is over, and what was taught can still be corrected.
	p.must(http.StatusOK, http.MethodPost, p.classPath(class)+"/end", object{"on": date(0)})
	p.must(http.StatusOK, http.MethodPut, p.sessionTeachers(lessons[0]), object{"teachers": list{}})
	assert.Equal(t, []string{"co"}, taughtBy(p.sessions(-1, -1, "")[0]))
}
