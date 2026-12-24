//go:build integration

package learning_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	lookupPath = "/v1/guardian-invitations/lookup"
	acceptPath = "/v1/guardian-invitations/accept"
)

func (p *person) accessPath(student object, what string) string {
	return fmt.Sprintf("%s/guardians/%v/%s", p.path(student), firstGuardian(student)["id"], what)
}

// invite returns the token of a new link, and the names of whom it is for.
func (p *person) invite(student object) (token string, names any) {
	p.app.t.Helper()

	created := p.must(http.StatusCreated, http.MethodPost, p.accessPath(student, "invitation"), nil)
	link, _ := created["link"].(string)

	token, found := strings.CutPrefix(link, "http://app.test/loi-moi-phu-huynh#")
	require.True(p.app.t, found, link)

	return token, created["students"]
}

func (p *person) accept(token, contact string) {
	p.app.t.Helper()

	body, err := json.Marshal(object{"token": token, "contact": contact})
	require.NoError(p.app.t, err)

	status, answer := p.send(http.MethodPost, acceptPath, body)
	require.Equal(p.app.t, http.StatusNoContent, status, "%s", answer)
}

func (p *person) access(student object) any {
	p.app.t.Helper()

	return firstGuardian(p.must(http.StatusOK, http.MethodGet, p.path(student), nil))["access"]
}

// children lists whom p sees as a parent, as "place: name".
func (p *person) children() []string {
	p.app.t.Helper()

	seen := []string{}

	for _, place := range items(p.must(http.StatusOK, http.MethodGet, "/v1/children", nil)["places"]) {
		if place["suspended"] == true {
			seen = append(seen, fmt.Sprintf("%v: suspended", place["organization_name"]))
		}

		for _, child := range items(place["students"]) {
			seen = append(seen, fmt.Sprintf("%v: %v", place["organization_name"], child["full_name"]))
		}
	}

	return seen
}

func (p *person) childSessions(student object, from, to int) string {
	return fmt.Sprintf("%s/children/%v/sessions?from=%s&to=%s", p.org, student["id"], date(from), date(to))
}

func TestGuardianInvitation(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an := p.add(newStudent("An", "0911111111"))
	parent, other := a.register("me"), a.register("nguoi-la")

	assert.Equal(t, "NONE", p.access(an))
	first, _ := p.invite(an)
	assert.Equal(t, "INVITED", p.access(an))
	assert.Empty(t, parent.children(), "an invitation shows nothing yet")

	// A new link replaces the one before.
	token, names := p.invite(an)
	assert.Equal(t, list{"An"}, names)
	parent.refused(http.StatusNotFound, "link_invalid", "", http.MethodPost, lookupPath, object{"token": first})
	parent.refused(http.StatusNotFound, "link_invalid", "", http.MethodPost, acceptPath, object{"token": first, "contact": "0911111111"})

	// Whoever opens the link learns the name of the center only.
	assert.Equal(t, object{"organization_name": "chu"}, parent.must(http.StatusOK, http.MethodPost, lookupPath, object{"token": token}))

	// A forwarded link is no use without the contact that the center has.
	other.refused(http.StatusConflict, "contact_mismatch", "contact", http.MethodPost, acceptPath,
		object{"token": token, "contact": "0922222222"})
	other.refused(http.StatusConflict, "contact_mismatch", "contact", http.MethodPost, acceptPath,
		object{"token": token, "contact": "la@example.test"})
	assert.Empty(t, other.children())

	parent.accept(token, "+84 911 111 111")
	assert.Equal(t, []string{"chu: An"}, parent.children())

	seen := firstGuardian(p.must(http.StatusOK, http.MethodGet, p.path(an), nil))
	assert.Equal(t, []any{"ACTIVE", "me", ""}, []any{seen["access"], seen["account_name"], seen["invite_expires_at"]})

	// PAR-01: used once.
	other.refused(http.StatusNotFound, "link_invalid", "", http.MethodPost, acceptPath, object{"token": token, "contact": "0911111111"})
	p.refused(http.StatusConflict, "conflict", "", http.MethodPost, p.accessPath(an, "invitation"), nil)

	var audited string

	a.scan(&audited, `SELECT string_agg(coalesce(before::text, '') || coalesce(after::text, ''), '') FROM platform.audit_logs`)

	for _, private := range []string{token, "0911111111", "0922222222", "la@example.test"} {
		assert.NotContains(t, audited+a.logs.String(), private)
	}
}

// PAR-01.
func TestGuardianInvitationExpires(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	student := newStudent("An", "")
	student["guardian"].(object)["email"] = "Me.An@Example.test" //nolint:forcetypeassert,errcheck // A test may panic.
	an := p.add(student)
	parent := a.register("me")
	token, _ := p.invite(an)

	_, err := a.owner.Exec(t.Context(), `UPDATE learning.guardian_links SET invite_expires_at = now() - interval '1 second'`)
	require.NoError(t, err)

	assert.Equal(t, "EXPIRED", p.access(an))
	parent.refused(http.StatusNotFound, "link_invalid", "", http.MethodPost, lookupPath, object{"token": token})
	parent.refused(http.StatusNotFound, "link_invalid", "", http.MethodPost, acceptPath, object{"token": token, "contact": "me.an@example.test"})

	token, _ = p.invite(an)
	parent.accept(token, "ME.AN@example.test")
	assert.Equal(t, []string{"chu: An"}, parent.children())
}

func TestGuessingTheContactIsLimited(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	token, _ := p.invite(p.add(newStudent("An", "0911111111")))

	for i := range 10 {
		a.register(fmt.Sprintf("la%d", i)).refused(http.StatusConflict, "contact_mismatch", "contact", http.MethodPost, acceptPath,
			object{"token": token, "contact": fmt.Sprintf("092222222%d", i)})
	}

	a.register("la").refused(http.StatusTooManyRequests, "too_many_attempts", "", http.MethodPost, acceptPath,
		object{"token": token, "contact": "0911111111"})
}

func TestGuardianOfSiblings(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	sibling := func(name string) object {
		student := newStudent(name, "0911111111")
		student["guardian"] = guardian("Mẹ", "0911111111")

		return p.add(student)
	}
	an, binh, chi := sibling("An"), sibling("Bình"), sibling("Chi")
	p.must(http.StatusOK, http.MethodPatch, p.path(chi), object{"archived": true})

	parent := a.register("me")

	// Withdrawing a link withdraws it for every child on it.
	token, names := p.invite(an)
	assert.ElementsMatch(t, list{"An", "Bình"}, names, "a student who left needs an invitation of their own")
	p.refused(http.StatusConflict, "conflict", "", http.MethodDelete, p.accessPath(binh, "access"), nil)
	p.must(http.StatusOK, http.MethodDelete, p.accessPath(binh, "invitation"), nil)
	assert.Equal(t, []any{"NONE", "NONE"}, []any{p.access(an), p.access(binh)})
	parent.refused(http.StatusNotFound, "link_invalid", "", http.MethodPost, lookupPath, object{"token": token})

	token, _ = p.invite(an)
	parent.accept(token, "0911111111")
	assert.Equal(t, []string{"chu: An", "chu: Bình"}, parent.children())

	// Too late to withdraw it, and staff must not think that they did.
	p.refused(http.StatusConflict, "invitation_accepted", "", http.MethodDelete, p.accessPath(an, "invitation"), nil)

	// Access is taken away for one child, and does not come back with a sibling's link.
	p.must(http.StatusOK, http.MethodDelete, p.accessPath(binh, "access"), nil)
	assert.Equal(t, []any{"ACTIVE", "REVOKED"}, []any{p.access(an), p.access(binh)})

	shared := firstGuardian(p.must(http.StatusOK, http.MethodGet, p.path(binh), nil))
	assert.Equal(t, true, shared["sibling_access"])
	assert.Equal(t, []string{"chu: An"}, parent.children())

	// Not even after a new invitation that was withdrawn.
	_, names = p.invite(binh)
	assert.Equal(t, list{"Bình"}, names)
	p.must(http.StatusOK, http.MethodDelete, p.accessPath(binh, "invitation"), nil)
	assert.Equal(t, "REVOKED", p.access(binh))

	_, names = p.invite(chi)
	assert.Equal(t, list{"Chi"}, names)
}

// A student who leaves is taken off the link that waits.
func TestLinkLeavesOutWhoLeft(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	students := []object{}

	for _, name := range []string{"An", "Bình"} {
		student := newStudent(name, "0911111111")
		student["guardian"] = guardian("Mẹ", "0911111111")
		students = append(students, p.add(student))
	}

	token, names := p.invite(students[0])
	assert.Len(t, names, 2)
	p.must(http.StatusOK, http.MethodPatch, p.path(students[1]), object{"archived": true})
	assert.Equal(t, []any{"INVITED", "NONE"}, []any{p.access(students[0]), p.access(students[1])})

	parent := a.register("me")
	parent.accept(token, "0911111111")
	assert.Equal(t, []string{"chu: An"}, parent.children())

	var recorded int

	a.scan(&recorded, `SELECT count(*) FROM platform.audit_logs WHERE action = 'student.guardian_withdraw'`)
	assert.Equal(t, 1, recorded)
}

// PAR-04 for an account that accepted the links of both contacts of a student.
func TestRevokingEndsTheWholeAccount(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")

	for name, end := range map[string]func(student, contact object){
		"revoke": func(student, contact object) {
			p.must(http.StatusOK, http.MethodDelete, fmt.Sprintf("%s/guardians/%v/access", p.path(student), contact["id"]), nil)
		},
		"remove": func(student, contact object) {
			p.must(http.StatusOK, http.MethodDelete, fmt.Sprintf("%s/guardians/%v", p.path(student), contact["id"]), nil)
		},
	} {
		student := p.add(newStudent(name, "0911111111"))
		both := items(p.must(http.StatusCreated, http.MethodPost, p.path(student)+"/guardians", guardian("Bố", "0922222222"))["guardians"])
		parent := a.register(name)

		for _, contact := range both {
			token, _ := p.invite(object{"id": student["id"], "guardians": list{contact}})
			parent.accept(token, fmt.Sprint(contact["phone"]))
		}

		assert.Equal(t, []string{"chu: " + name}, parent.children())
		end(student, both[0])
		assert.Empty(t, parent.children(), name)
		parent.refused(http.StatusNotFound, "not_found", "", http.MethodGet, p.childSessions(student, 0, 6), nil)
	}
}

// PAR-02 and PAR-04.
func TestWhatAParentSees(t *testing.T) {
	t.Parallel()

	a := start(t)
	p, q := a.center("mot"), a.center("hai")
	an, binh := p.add(newStudent("An", "0911111111")), p.add(newStudent("Bình", "0922222222"))
	chi, dung := q.add(newStudent("Chi", "0911111111")), q.add(newStudent("Dũng", "0933333333"))
	parent, stranger := a.register("me"), a.register("nguoi-la")

	for _, invited := range []struct {
		by      *person
		student object
	}{{p, an}, {q, chi}} {
		token, _ := invited.by.invite(invited.student)
		parent.accept(token, "0911111111")
	}

	assert.Equal(t, []string{"hai: Chi", "mot: An"}, parent.children())
	assert.Empty(t, stranger.children())

	in := func(p *person) *person { return &person{app: a, client: parent.client, org: p.org, orgID: p.orgID} }
	in(p).must(http.StatusOK, http.MethodGet, in(p).childSessions(an, 0, 6), nil)
	in(q).must(http.StatusOK, http.MethodGet, in(q).childSessions(chi, 0, 6), nil)

	hidden := func(who *person, path string) {
		t.Helper()
		who.refused(http.StatusNotFound, "not_found", "", http.MethodGet, path, nil)
	}
	hidden(parent, p.childSessions(binh, 0, 6))
	hidden(parent, q.childSessions(dung, 0, 6))
	hidden(parent, p.childSessions(chi, 0, 6))
	hidden(stranger, p.childSessions(an, 0, 6))
	hidden(p, p.childSessions(an, 0, 6))

	// Being a parent opens nothing that the staff uses.
	for _, path := range []string{"/students", "/classes", "/staff", "/sessions?from=" + date(0) + "&to=" + date(1)} {
		hidden(parent, p.org+path)
	}

	hidden(parent, p.path(an))
	parent.refused(http.StatusNotFound, "not_found", "", http.MethodPost, p.accessPath(binh, "invitation"), nil)
	parent.refused(http.StatusNotFound, "not_found", "", http.MethodDelete, p.accessPath(an, "access"), nil)

	_, err := a.owner.Exec(t.Context(), `UPDATE identity.organizations SET suspended_at = now() WHERE id = $1`, q.orgID)
	require.NoError(t, err)
	assert.Equal(t, []string{"hai: suspended", "mot: An"}, parent.children())
	parent.refused(http.StatusForbidden, "organization_suspended", "", http.MethodGet, q.childSessions(chi, 0, 6), nil)

	p.must(http.StatusOK, http.MethodDelete, p.accessPath(an, "access"), nil)
	hidden(parent, p.childSessions(an, 0, 6))
	assert.Equal(t, []string{"hai: suspended"}, parent.children())
}

// Removing the contact of a parent removes what they see too.
func TestRemovedGuardianSeesNothing(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an := p.add(newStudent("An", "0911111111"))
	parent := a.register("me")
	token, _ := p.invite(an)
	parent.accept(token, "0911111111")

	p.must(http.StatusCreated, http.MethodPost, p.path(an)+"/guardians", guardian("Bố", "0922222222"))
	p.must(http.StatusOK, http.MethodDelete, strings.TrimSuffix(p.accessPath(an, ""), "/"), nil)
	assert.Empty(t, parent.children())
	parent.refused(http.StatusNotFound, "not_found", "", http.MethodGet, p.childSessions(an, 0, 6), nil)
}

func TestWhoInvitesParents(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an := p.add(newStudent("An", "0911111111"))

	for role, may := range map[string]bool{"ADMIN": true, "RECEPTIONIST": true, "ACCOUNTANT": false, "TEACHER": false} {
		hired, _ := p.hire(strings.ToLower(role), role)

		status, answer := hired.send(http.MethodPost, p.accessPath(an, "invitation"), nil)
		if may {
			assert.Equal(t, http.StatusCreated, status, "%s: %s", role, answer)
		} else {
			assert.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, status, role)

			status, _ = hired.send(http.MethodDelete, p.accessPath(an, "access"), nil)
			assert.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, status, role)
		}
	}

	assert.Equal(t, "INVITED", p.access(an))

	q := a.center("khac")
	q.refused(http.StatusNotFound, "not_found", "", http.MethodPost, p.accessPath(an, "invitation"), nil)
	q.refused(http.StatusNotFound, "not_found", "", http.MethodPost, q.accessPath(an, "invitation"), nil)
}

func TestChildSessions(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an, binh := p.add(newStudent("An", "0911111111")), p.add(newStudent("Bình", "0922222222"))
	weekly := object{"schedule": schedule(date(-1), "", slot(-1, "18:00"), slot(0, "23:30"), slot(1, "18:00"))}
	mine, other := p.class("6A", weekly), p.class("6B", weekly)
	p.enroll(mine, date(-1), an, binh)
	p.enroll(other, date(-1), binh)

	parent := a.register("me")
	token, _ := p.invite(an)
	parent.accept(token, "0911111111")

	lessons := p.lessons(mine, -1, 1)
	there := p.lessons(other, 1, 1)[0]

	p.must(http.StatusOK, http.MethodPost, p.attendance(lessons[0]), marking("", mark(an, "EXCUSED", 0), mark(binh, "ABSENT", 0)))
	p.must(http.StatusOK, http.MethodPut, p.makeup(lessons[0], an), in(there))
	p.must(http.StatusOK, http.MethodPost, fmt.Sprintf("%s/sessions/%v/cancel", p.org, lessons[2]["id"]), object{"reason": "Cô ốm"})

	answer := parent.must(http.StatusOK, http.MethodGet, p.childSessions(an, -1, 1), nil)
	found := map[string]object{}

	for _, session := range items(answer["sessions"]) {
		found[fmt.Sprintf("%v %v", session["class_name"], session["date"])] = session
	}

	require.Len(t, found, 4, "the lessons of An, and the one to make up")
	assert.Equal(t, "EXCUSED", found["6A "+date(-1)]["attendance"])
	assert.Equal(t, there["id"], found["6A "+date(-1)]["makeup"].(object)["session_id"]) //nolint:forcetypeassert,errcheck // A test may panic.
	assert.Equal(t, "NOT_MARKED", found["6A "+date(0)]["attendance"])
	assert.Equal(t, true, found["6A "+date(1)]["canceled"])
	assert.NotNil(t, found["6B "+date(1)]["makeup_for"])

	encoded, err := json.Marshal(answer)
	require.NoError(t, err)

	for _, hidden := range []string{"Cô ốm", "reason", "Bình", "ABSENT", "teacher", "chu"} {
		assert.NotContains(t, string(encoded), hidden)
	}

	parent.refused(http.StatusBadRequest, "invalid_date", "to", http.MethodGet, p.childSessions(an, 1, 0), nil)
}
