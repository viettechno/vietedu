//go:build integration

package learning_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func idsOf(sessions ...object) list {
	ids := list{}
	for _, session := range sessions {
		ids = append(ids, session["id"])
	}

	return ids
}

func TestCancelSeveralSessions(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an := p.add(newStudent("An", "0911111111"))
	mine, other := p.class("6A", ahead()), p.class("6B", ahead())
	p.enroll(mine, date(-1), an)

	path := p.org + "/session-cancellations"
	closing := func(reason string, ids list) object { return object{"session_ids": ids, "reason": reason} }

	// An makes up for yesterday in a lesson of the holiday.
	missed, there := p.lessons(mine, -1, -1)[0], p.lessons(other, 1, 1)[0]
	p.must(http.StatusOK, http.MethodPost, p.attendance(missed), marking("", mark(an, "EXCUSED", 0)))
	p.must(http.StatusOK, http.MethodPut, p.makeup(missed, an), in(there))

	holiday := p.sessions(1, 2, "")
	require.Len(t, holiday, 4)

	p.refused(http.StatusBadRequest, "required", "session_ids", http.MethodPost, path, closing("Tết", list{}))
	p.refused(http.StatusBadRequest, "required", "reason", http.MethodPost, path, closing(" ", idsOf(holiday...)))

	// One that was marked or is not there keeps all of them.
	for _, wrong := range []any{missed["id"], uuid.New()} {
		p.refused(http.StatusConflict, "sessions_changed", "", http.MethodPost, path, closing("Tết", append(idsOf(holiday...), wrong)))
	}

	assert.Equal(t, 0, count(p.sessions(1, 2, ""), "CANCELLED"))

	// Naming one twice is naming it once.
	done := p.must(http.StatusOK, http.MethodPost, path, closing("Cô Lan nghỉ Tết", append(idsOf(holiday...), holiday[0]["id"])))
	assert.InDelta(t, 4, done["canceled"], 0)

	after := p.sessions(1, 9, "")
	assert.Len(t, after, 10, "the weeks after go on")
	assert.Equal(t, 4, count(after, "CANCELLED"))
	assert.Equal(t, "Cô Lan nghỉ Tết", after[0]["cancel_reason"])

	assert.Equal(t, []string{
		"An 6A " + date(-1) + " EXCUSED, dropped 6B true",
		"An 6A " + date(1) + " canceled",
		"An 6A " + date(2) + " canceled",
	}, p.owed())

	p.refused(http.StatusConflict, "sessions_changed", "", http.MethodPost, path, closing("Tết", idsOf(holiday...)))

	var logged int

	a.scan(&logged, `SELECT count(*) FROM platform.audit_logs WHERE action = 'session.cancel'`)
	assert.Equal(t, 4, logged)
	assert.NotContains(t, a.logs.String(), "Cô Lan")
}

// A lesson that was added over a weekly one hides it. Without the added one, the
// weekly one is back, and has to be canceled as well.
func TestCancelShowsWhatWasHidden(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	class := p.class("6A", nil)
	added := p.must(http.StatusCreated, http.MethodPost, p.classPath(class)+"/sessions",
		object{"date": date(3), "start_time": "18:00", "duration_minutes": 60})
	p.must(http.StatusOK, http.MethodPut, p.classPath(class)+"/schedule", schedule(date(1), "", slot(3, "18:30")))
	require.Equal(t, []string{date(3) + " 18:00"}, times(p.sessions(1, 5, "")))

	p.must(http.StatusOK, http.MethodPost, p.org+"/session-cancellations", object{"session_ids": idsOf(added), "reason": "Tết"})
	assert.Equal(t, []string{date(3) + " 18:00 CANCELLED", date(3) + " 18:30"}, times(p.sessions(1, 5, "")))
}

func TestWhoCancelsSeveralSessions(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	teacher, membership := p.hire("co", "TEACHER")
	accountant, _ := p.hire("ketoan", "ACCOUNTANT")
	receptionist, _ := p.hire("letan", "RECEPTIONIST")
	stranger := a.center("khac")

	weekly := ahead()
	weekly["teachers"] = list{object{"membership_id": membership, "role": "MAIN"}}
	p.class("6A", weekly)

	body := object{"session_ids": idsOf(p.sessions(1, 1, "")...), "reason": "Tết"}
	path := p.org + "/session-cancellations"

	teacher.refused(http.StatusForbidden, "forbidden", "", http.MethodPost, path, body)
	accountant.refused(http.StatusForbidden, "forbidden", "", http.MethodPost, path, body)
	stranger.refused(http.StatusNotFound, "not_found", "", http.MethodPost, path, body)
	stranger.refused(http.StatusConflict, "sessions_changed", "", http.MethodPost, stranger.org+"/session-cancellations", body)
	assert.Equal(t, 0, count(p.sessions(1, 1, ""), "CANCELLED"))

	receptionist.must(http.StatusOK, http.MethodPost, path, body)
	assert.Equal(t, 1, count(p.sessions(1, 1, ""), "CANCELLED"))
}
