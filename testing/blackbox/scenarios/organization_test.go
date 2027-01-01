package scenarios_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Scenario: E2E-ORG-001.
//
// Every operation of the contract is tried, so a new one is covered the day it is written.
func TestOrganizationsAreIsolated(t *testing.T) {
	t.Parallel()

	a := center(t)
	student := a.owing("Nguyễn Kín")
	class := a.get("/classes").items("classes")[0]
	enrollment := a.get("/classes/" + class.text("id")).items("enrollments")[0]
	payment := a.receive(false, student, 100_000)
	teacher := a.hire("Cô Kín", "TEACHER")

	ids := map[string]string{
		"studentId": student.text("id"), "guardianId": student.items("guardians")[0].text("id"),
		"classId": class.text("id"), "enrollmentId": enrollment.text("id"), "sessionId": a.pastLessons(class)[0],
		"statementId": a.statement(student).text("id"), "chargeId": a.tuition(student).items("charges")[0].text("id"),
		"paymentId": payment.text("id"), "membershipId": a.membership(teacher), "month": monthOf(lastMonth(1)),
		"policyId":     a.get("/tuition-policies").items("policies")[0].text("id"),
		"invitationId": a.create("/invitations", object{"email": unique("moi"), "role": "TEACHER"}).obj("invitation").text("id"),
		"refundId":     student.text("id"), "packageId": student.text("id"),
	}

	seen := func() []object {
		return []object{
			a.get("/students/" + ids["studentId"]), a.get("/classes/" + ids["classId"]), a.tuition(student), a.payments(student),
			a.get("/staff"), a.get("/tuition-policies"), a.get(sheetOf(ids["sessionId"])),
		}
	}
	before := seen()

	stranger := register(t, "Người lạ").open("CENTER", "Trung tâm khác")
	tried := 0

	for _, one := range appContract.operations {
		if !strings.Contains(one.path, "{organizationId}") {
			continue
		}

		tried++

		for _, organization := range []string{a.orgID, stranger.orgID} {
			path := strings.ReplaceAll(one.path, "{organizationId}", organization)
			inside := pathParameter.MatchString(path)

			for name, id := range ids {
				path = strings.ReplaceAll(path, "{"+name+"}", id)
			}

			require.NotContains(t, path, "{", "give this parameter an ID above")

			if organization == stranger.orgID && (!inside || strings.Contains(path, "/tuition-months/")) {
				continue // Their own data.
			}

			var body any
			if one.jsonBody {
				body = object{}
			}

			status, answer := stranger.send(one.method, path+queryOf(one), body)
			assert.Contains(t, []int{http.StatusBadRequest, http.StatusNotFound}, status, "%s: %s", one.id, answer)

			if one.method == http.MethodGet {
				assert.Equal(t, http.StatusNotFound, status, "%s: %s", one.id, answer)
			}

			assert.NotContains(t, string(answer), "Kín")
		}
	}

	assert.Greater(t, tried, 60)

	// Whole requests too, which nothing but the organization makes wrong.
	stranger.refused(http.StatusNotFound, notFound, http.MethodPost, a.org+"/students", newStudent("Lạ"))
	stranger.refused(http.StatusNotFound, notFound, http.MethodPatch, a.org+"/students/"+ids["studentId"], object{"full_name": "Đổi"})
	stranger.refused(http.StatusNotFound, notFound, http.MethodPatch, "/students/"+ids["studentId"], object{"full_name": "Đổi"})
	stranger.refused(http.StatusNotFound, notFound, http.MethodPost, "/payments/"+ids["paymentId"]+"/decision",
		object{"action": "CONFIRM", "reason": ""})
	stranger.refused(http.StatusNotFound, notFound, http.MethodPost, sheetOf(ids["sessionId"]), marking("x", student, "PRESENT", 0))

	assert.Zero(t, stranger.get("/students").number("total"))
	assert.Equal(t, before, seen(), "nothing changed")
}

// queryOf is what an operation needs besides its path.
func queryOf(one *operation) string {
	switch one.id {
	case "listSessions", "listChildSessions":
		return "?from=" + days(0) + "&to=" + days(7)
	case "cancelMakeup", "dismissDroppedMakeup":
		return "?session_id=00000000-0000-4000-8000-000000000000"
	default:
		return ""
	}
}

// Scenario: E2E-ORG-002.
func TestInviteStaff(t *testing.T) {
	t.Parallel()

	owner := center(t)
	guest := visitor(t)
	guest.email = unique("co")
	created := owner.create("/invitations", object{"email": guest.email, "role": "TEACHER"})
	token := tokenOf(created.text("link"))
	assert.True(t, strings.HasPrefix(created.text("link"), webURL+"/loi-moi#"), created.text("link"))

	shown := guest.post("/v1/invitations/lookup", object{"token": token})
	assert.Equal(t, []string{"Trung tâm Sao Mai", "TEACHER", "false"},
		[]string{shown.text("organization_name"), shown.text("role"), shown.text("has_account")})

	me := guest.post("/v1/invitations/accept", object{"token": token, "display_name": "Cô Hoa", "password": password})
	assert.Equal(t, "TEACHER", me.items("memberships")[0].text("role"))
	assert.Equal(t, "ACTIVE", where(owner.get("/staff").items("members"), "email", guest.email).text("status"))
	guest.refused(http.StatusNotFound, linkInvalid, http.MethodPost, "/v1/invitations/accept", object{"token": token})

	// Someone with an account has to sign in: the link alone does not open it.
	second := center(t)
	again := object{"token": tokenOf(second.create("/invitations", object{"email": guest.email, "role": "ADMIN"}).text("link"))}
	visitor(t).refused(http.StatusConflict, "login_required", http.MethodPost, "/v1/invitations/accept",
		object{"token": again["token"], "display_name": "Kẻ trộm", "password": password})
	assert.Len(t, guest.post("/v1/invitations/accept", again).items("memberships"), 2)
}

// Scenario: E2E-ORG-003.
func TestInvitationsThatNoLongerWork(t *testing.T) {
	t.Parallel()

	owner := center(t)
	invite := object{"email": unique("co"), "role": "TEACHER"}
	lookup := func(created object) {
		t.Helper()
		visitor(t).refused(http.StatusNotFound, linkInvalid, http.MethodPost, "/v1/invitations/lookup",
			object{"token": tokenOf(created.text("link"))})
	}

	first := owner.create("/invitations", invite)
	second := owner.create("/invitations", invite)

	lookup(first)
	owner.done(http.MethodDelete, "/invitations/"+second.obj("invitation").text("id"), nil)
	lookup(second)

	third := owner.create("/invitations", invite)
	shift(t, staffInvitationExpired, third.obj("invitation").text("id"))
	lookup(third)
	assert.Equal(t, true, owner.get("/staff").items("invitations")[0]["expired"])
}

// Scenario: E2E-ORG-004.
func TestRevokedStaffLoseAccessAtOnce(t *testing.T) {
	t.Parallel()

	owner := center(t)
	receptionist := owner.hire("Lễ tân", "RECEPTIONIST")
	receptionist.get("/students")

	path := "/staff/" + owner.membership(receptionist)
	owner.patch(path, object{"status": "REVOKED"})
	receptionist.refused(http.StatusNotFound, notFound, http.MethodGet, "/students", nil)
	assert.Empty(t, receptionist.get("/v1/me").items("memberships"))

	owner.patch(path, object{"status": "ACTIVE", "role": "TEACHER"})
	receptionist.refused(http.StatusForbidden, forbidden, http.MethodPost, "/students", newStudent("An"))
	owner.refused(http.StatusForbidden, forbidden, http.MethodPatch, "/staff/"+owner.membership(owner), object{"status": "REVOKED"})
}

// Scenario: E2E-ORG-005.
//
// The table of section 4 of the PRD. The requests are complete, so that only the role decides.
func TestWhatEachRoleMayDo(t *testing.T) {
	t.Parallel()

	owner := center(t)
	student := owner.owing("An")
	roles := map[string]*actor{"OWNER": owner}

	for _, role := range []string{"ADMIN", "ACCOUNTANT", "RECEPTIONIST", "TEACHER"} {
		roles[role] = owner.hire("Nhân viên "+role, role)
	}

	account := object{"bank_bin": "970436", "account_number": "0011002233", "account_holder": "Nguyen Thi Dao"}
	policies := 0

	for _, one := range []struct {
		what    string
		allowed string
		try     func(who *actor) (int, []byte)
	}{
		{"change the organization", "OWNER", func(who *actor) (int, []byte) {
			return who.send(http.MethodPatch, "", object{"name": "Trung tâm Sao Mai"})
		}},
		{"set the bank account", "OWNER", func(who *actor) (int, []byte) {
			return who.send(http.MethodPut, "/payment-account", account)
		}},
		{"export everything", "OWNER", func(who *actor) (int, []byte) {
			return who.send(http.MethodGet, "/exports/finance", nil)
		}},
		{"invite staff", "OWNER ADMIN", func(who *actor) (int, []byte) {
			return who.send(http.MethodPost, "/invitations", object{"email": unique("moi"), "role": "TEACHER"})
		}},
		{"see the plan", "OWNER ADMIN", func(who *actor) (int, []byte) {
			return who.send(http.MethodGet, "/subscription", nil)
		}},
		{"add a student", "OWNER ADMIN RECEPTIONIST", func(who *actor) (int, []byte) {
			return who.send(http.MethodPost, "/students", newStudent("Em của "+who.name))
		}},
		{"add a class", "OWNER ADMIN RECEPTIONIST", func(who *actor) (int, []byte) {
			return who.send(http.MethodPost, "/classes", object{"name": "Lớp của " + who.name, "subject": "Toán", "teachers": list{}})
		}},
		{"set tuition", "OWNER ADMIN ACCOUNTANT", func(who *actor) (int, []byte) {
			policies++

			return who.send(http.MethodPost, "/tuition-policies", object{
				"name": "Giá của " + who.name, "method": "PACKAGE", "terms": object{"amount": 1000 * policies, "package_sessions": 10},
			})
		}},
		{"see a month of tuition", "OWNER ADMIN ACCOUNTANT", func(who *actor) (int, []byte) {
			return who.send(http.MethodGet, "/tuition-months/"+monthOf(lastMonth(1)), nil)
		}},
		{"record money", "OWNER ADMIN ACCOUNTANT RECEPTIONIST", func(who *actor) (int, []byte) {
			return who.send(http.MethodPost, "/payments", owner.receiving(false, student, nil, 1000))
		}},
		{"confirm money", "OWNER ACCOUNTANT", func(who *actor) (int, []byte) {
			return who.send(http.MethodPost, "/payments", owner.receiving(true, student, nil, 1000))
		}},
	} {
		for role, who := range roles {
			status, answer := one.try(who)
			if strings.Contains(" "+one.allowed+" ", " "+role+" ") {
				assert.Less(t, status, 300, "%s may %s: %s", role, one.what, answer)
			} else {
				assert.Equal(t, http.StatusForbidden, status, "%s may not %s: %s", role, one.what, answer)
			}
		}
	}

	// An administrator cannot give more than they have: confirming money needs the owner.
	roles["ADMIN"].refused(http.StatusForbidden, forbidden, http.MethodPost, "/invitations",
		object{"email": unique("ketoan"), "role": "ACCOUNTANT"})
}

// Scenario: E2E-ORG-006.
func TestTeacherAloneBecomesACenter(t *testing.T) {
	t.Parallel()

	a := register(t, "Thầy Minh").open("INDIVIDUAL", "Lớp thầy Minh")
	invite := object{"email": unique("co"), "role": "TEACHER"}
	status, _ := a.send(http.MethodPost, "/invitations", invite)
	assert.GreaterOrEqual(t, status, 400, "only a center has staff")

	student := a.student("An")
	a.patch("", object{"kind": "CENTER", "name": "Trung tâm thầy Minh"})
	a.create("/invitations", invite)
	assert.Equal(t, "An", a.get("/students/"+student.text("id")).text("full_name"), "what was there stays")

	status, _ = a.send(http.MethodPatch, "", object{"kind": "INDIVIDUAL"})
	assert.GreaterOrEqual(t, status, 400, "there is no way back")
}

// Scenario: E2E-ORG-007.
func TestEverythingNeedsASession(t *testing.T) {
	t.Parallel()

	const nobody = "00000000-0000-4000-8000-000000000000"

	open := []string{
		"register", "login", "logout", "forgotPassword", "resetPassword",
		"lookupInvitation", "acceptInvitation", "lookupGuardianInvitation", "getHealth", "getReadiness", "lookupSetup", "finishSetup",
	}

	for _, site := range []struct {
		url string
		api *contract
	}{{apiURL, appContract}, {opsURL, opsContract}} {
		for _, one := range site.api.operations {
			a := visitor(t)
			a.site, a.api = site.url, site.api

			if strings.Contains(" "+strings.Join(open, " ")+" ", " "+one.id+" ") {
				continue
			}

			a.refused(http.StatusUnauthorized, unauthorized, one.method, pathParameter.ReplaceAllString(one.path, nobody), object{})
		}
	}
}
