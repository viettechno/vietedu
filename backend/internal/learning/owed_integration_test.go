//go:build integration

package learning_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// owed lists the missed lessons that p sees, as "An 6A 2027-01-05 EXCUSED", with
// the class of the makeup that was dropped or missed too.
func (p *person) owed() []string {
	p.app.t.Helper()

	found := p.must(http.StatusOK, http.MethodGet, p.org+"/owed-makeups", nil)
	lines, dropped := []string{}, 0

	for _, student := range items(found["students"]) {
		for _, lesson := range items(student["lessons"]) {
			line := fmt.Sprintf("%v %v %v", student["full_name"], lesson["class_name"], lesson["date"])

			if lesson["canceled"] == true {
				line += " canceled"
			} else {
				line += fmt.Sprintf(" %v", lesson["status"])
			}

			if gone, ok := lesson["dropped"].(object); ok {
				dropped++

				line += fmt.Sprintf(", dropped %v %v", gone["class_name"], gone["canceled"])
			}

			if again, ok := lesson["makeup"].(object); ok {
				line += fmt.Sprintf(", missed %v", again["class_name"])
			}

			lines = append(lines, line)
		}
	}

	assert.InDelta(p.app.t, dropped, found["dropped"], 0)

	return lines
}

func (p *person) cancelLesson(session object) {
	p.app.t.Helper()
	p.must(http.StatusOK, http.MethodPost, fmt.Sprintf("%s/sessions/%v/cancel", p.org, session["id"]), object{"reason": "Nghỉ lễ"})
}

// ahead has lessons yesterday, tomorrow and the day after.
func ahead() object {
	return object{"schedule": schedule(date(-1), "", slot(-1, "18:00"), slot(1, "18:00"), slot(2, "18:00"))}
}

func (p *person) dropped(missed, student object) string {
	return fmt.Sprintf("%s/%v/dropped-makeup", p.attendance(missed), student["id"])
}

func TestOwedMakeups(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an, binh := p.add(newStudent("An", "0911111111")), p.add(newStudent("Bình", "0922222222"))
	mine, other := p.class("6A", ahead()), p.class("6B", ahead())
	enrolled := items(p.enroll(mine, date(-1), an, binh)["enrollments"])

	missed, there := p.lessons(mine, -1, -1)[0], p.lessons(other, -1, 1)
	require.Empty(t, p.owed())
	p.must(http.StatusOK, http.MethodPost, p.attendance(missed), marking("", mark(an, "EXCUSED", 0), mark(binh, "ABSENT", 0)))

	// Bình was not excused, and can still be given a makeup.
	owes := "An 6A " + date(-1) + " EXCUSED"
	assert.Equal(t, []string{owes}, p.owed())

	// Nobody is owed a lesson that is booked, until they miss that one too.
	p.must(http.StatusOK, http.MethodPut, p.makeup(missed, an), in(there[0]))
	assert.Empty(t, p.owed())
	p.must(http.StatusOK, http.MethodPost, p.attendance(there[0]), marking("", mark(an, "ABSENT", 1)))
	assert.Equal(t, []string{owes + ", missed 6B"}, p.owed())

	// The lesson that the center cancels is owed to both, until the class has another one.
	lesson := p.lessons(mine, 1, 1)[0]
	p.cancelLesson(lesson)
	assert.Len(t, p.owed(), 3)
	p.must(http.StatusCreated, http.MethodPost, p.classPath(mine)+"/sessions",
		object{"date": date(2), "start_time": "05:00", "duration_minutes": 60})
	assert.Equal(t, []string{owes + ", missed 6B"}, p.owed())

	// Who has left is owed nothing.
	for _, enrollment := range enrolled {
		if enrollment["full_name"] == "An" {
			p.change(mine, enrollment, "WITHDRAW", date(-1))
		}
	}

	assert.Empty(t, p.owed())
	p.enroll(mine, date(0), an)
	assert.Contains(t, p.owed(), owes+", missed 6B", "back again")
}

func TestDroppedMakeup(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an, binh := p.add(newStudent("An", "0911111111")), p.add(newStudent("Bình", "0922222222"))
	mine, other, third := p.class("6A", ahead()), p.class("6B", ahead()), p.class("6C", ahead())
	p.enroll(mine, date(-1), an, binh)

	missed, there := p.lessons(mine, -1, -1)[0], p.lessons(other, 1, 2)
	later := p.lessons(third, 1, 1)[0]
	p.must(http.StatusOK, http.MethodPost, p.attendance(missed), marking("", mark(an, "EXCUSED", 0), mark(binh, "ABSENT", 0)))

	for _, student := range []object{an, binh} {
		p.must(http.StatusOK, http.MethodPut, p.makeup(missed, student), in(there[0]))
	}

	// Bình was promised a lesson too, so both have to be told.
	p.cancelLesson(there[0])

	anOwes, binhOwes := "An 6A "+date(-1)+" EXCUSED", "Bình 6A "+date(-1)+" ABSENT"
	assert.Equal(t, []string{anOwes + ", dropped 6B true", binhOwes + ", dropped 6B true"}, p.owed())

	// Told, An is still owed the lesson. Only what was seen is dismissed.
	p.refused(http.StatusBadRequest, "invalid_request", "session_id", http.MethodDelete, p.dropped(missed, an), nil)
	p.must(http.StatusOK, http.MethodDelete, without(p.dropped(missed, an), there[1]), nil)
	assert.Contains(t, p.owed(), anOwes+", dropped 6B true")

	for range 2 {
		p.must(http.StatusOK, http.MethodDelete, without(p.dropped(missed, an), there[0]), nil)
	}

	assert.Equal(t, []string{binhOwes + ", dropped 6B true", anOwes}, p.owed(), "news first")

	// Another makeup ends the notice for good, also when someone calls that one off.
	p.must(http.StatusOK, http.MethodPut, p.makeup(missed, binh), in(later))
	assert.Equal(t, []string{anOwes}, p.owed())
	p.must(http.StatusOK, http.MethodDelete, without(p.makeup(missed, binh), later), nil)
	assert.Equal(t, []string{anOwes}, p.owed())

	// The lesson became An's own, in a class that they join after the canceled one.
	p.must(http.StatusOK, http.MethodPut, p.makeup(missed, an), in(there[1]))
	p.enroll(other, date(2), an)
	assert.Equal(t, []string{anOwes + ", dropped 6B false"}, p.owed())

	// A correction shows that there was nothing to make up for.
	p.must(http.StatusOK, http.MethodPost, p.attendance(missed), marking("Nhầm", mark(an, "PRESENT", 1)))
	assert.Empty(t, p.owed())
}

// Whoever left the class still comes to a makeup that was booked before.
func TestDroppedMakeupOfWhoLeft(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an, binh := p.add(newStudent("An", "0911111111")), p.add(newStudent("Bình", "0922222222"))
	mine, other := p.class("6A", ahead()), p.class("6B", ahead())
	enrolled := items(p.enroll(mine, date(-1), an, binh)["enrollments"])
	missed, there := p.lessons(mine, -1, -1)[0], p.lessons(other, 1, 1)[0]
	p.must(http.StatusOK, http.MethodPost, p.attendance(missed), marking("", mark(an, "EXCUSED", 0), mark(binh, "EXCUSED", 0)))

	for _, student := range []object{an, binh} {
		p.must(http.StatusOK, http.MethodPut, p.makeup(missed, student), in(there))
	}

	for _, enrollment := range enrolled {
		p.change(mine, enrollment, "WITHDRAW", date(-1))
	}

	// Archived by mistake: that is not news about the lesson, which still takes place.
	p.must(http.StatusOK, http.MethodPatch, p.path(binh), object{"archived": true})
	p.must(http.StatusOK, http.MethodPatch, p.path(binh), object{"archived": false})
	assert.Empty(t, p.owed())

	p.cancelLesson(there)
	assert.Equal(t, []string{"An 6A " + date(-1) + " EXCUSED, dropped 6B true"}, p.owed())
	p.must(http.StatusOK, http.MethodDelete, without(p.dropped(missed, an), there), nil)
	assert.Empty(t, p.owed())
}

// A lesson added long ago was for one that is not listed any more.
func TestOwedMakeupsOfLongAgo(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an := p.add(newStudent("An", "0911111111"))
	mine := p.class("6A", ahead())
	p.enroll(mine, date(-1), an)

	add := func(days int, planned, status string) {
		_, err := a.owner.Exec(t.Context(), `
			INSERT INTO learning.class_sessions (organization_id, branch_id, class_id, planned_date, planned_time, starts_at, ends_at, status, cancel_reason)
			SELECT organization_id, branch_id, id, $2::date, nullif($3, '')::time, $2::date + interval '11 hours', $2::date + interval '12 hours', $4,
				CASE WHEN $4 = 'CANCELLED' THEN 'Nghỉ lễ' END FROM learning.classes WHERE id = $1`, mine["id"], date(days), planned, status)
		require.NoError(t, err)
	}
	add(-190, "18:00", "CANCELLED")
	add(-185, "", "SCHEDULED")
	add(-170, "18:00", "CANCELLED")

	_, err := a.owner.Exec(t.Context(), `UPDATE learning.enrollments SET starts_on = $1`, date(-200))
	require.NoError(t, err)
	assert.Equal(t, []string{"An 6A " + date(-170) + " canceled"}, p.owed())
}

func TestWhoSeesOwedMakeups(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	teacher, membership := p.hire("co", "TEACHER")
	accountant, _ := p.hire("ketoan", "ACCOUNTANT")
	stranger := a.center("khac")
	an := p.add(newStudent("An", "0911111111"))

	taught := daily()
	taught["teachers"] = list{object{"membership_id": membership, "role": "MAIN"}}
	mine, other := p.class("6A", taught), p.class("6B", daily())
	p.enroll(mine, date(-1), an)
	p.enroll(other, date(-1), an)

	theirs := p.lessons(other, -1, -1)[0]
	for _, missed := range []object{p.lessons(mine, -1, -1)[0], theirs} {
		p.must(http.StatusOK, http.MethodPost, p.attendance(missed), marking("", mark(an, "EXCUSED", 0)))
	}

	assert.Len(t, p.owed(), 2)
	assert.Len(t, accountant.owed(), 2)
	assert.Equal(t, []string{"An 6A " + date(-1) + " EXCUSED"}, teacher.owed())
	assert.Empty(t, stranger.owed())
	stranger.refused(http.StatusNotFound, "not_found", "", http.MethodGet, p.org+"/owed-makeups", nil)

	path := without(p.dropped(theirs, an), theirs)
	teacher.refused(http.StatusNotFound, "not_found", "", http.MethodDelete, path, nil)
	accountant.refused(http.StatusForbidden, "forbidden", "", http.MethodDelete, path, nil)
	stranger.refused(http.StatusNotFound, "not_found", "", http.MethodDelete, stranger.org+path[len(p.org):], nil)
}
