package scenarios_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Scenario: E2E-ADM-001.
func TestStaffSignInWithTwoSteps(t *testing.T) {
	t.Parallel()

	admin := administrator(t)
	invited := admin.staff("Hà")
	path := "/v1/staff/" + invited.text("id")
	assert.Equal(t, "INVITED", invited.text("status"))

	guest := staffVisitor(t)
	setup := object{"token": tokenOf(invited.text("link")), "password": password, "code": "000000"}
	guest.post("/v1/setup/lookup", object{"token": setup["token"]})
	guest.refused(http.StatusBadRequest, "wrong_code", http.MethodPost, "/v1/setup", setup)

	// Another link ends the first one.
	again := admin.create(path+"/setup-link", nil).text("link")

	guest.refused(http.StatusNotFound, linkInvalid, http.MethodPost, "/v1/setup/lookup", object{"token": setup["token"]})

	ha, secret := setUp(t, again)
	assert.Empty(t, ha.get("/v1/me")["permissions"], "in no group yet")
	ha.done(http.MethodPost, "/v1/auth/logout", nil)
	ha.refused(http.StatusUnauthorized, unauthorized, http.MethodGet, "/v1/me", nil)

	signIn := object{"email": ha.email, "password": password, "code": "000000"}
	ha.refused(http.StatusUnauthorized, "wrong_credentials", http.MethodPost, "/v1/auth/login", signIn)

	signIn["code"] = codeOf(t, secret, 1)
	ha.post("/v1/auth/login", signIn)
	guest.refused(http.StatusUnauthorized, "wrong_credentials", http.MethodPost, "/v1/auth/login", signIn)

	assert.Equal(t, "DISABLED", admin.patch(path, object{"disabled": true}).text("status"))
	ha.refused(http.StatusUnauthorized, unauthorized, http.MethodGet, "/v1/me", nil)
}

// Scenario: E2E-ADM-002.
func TestSupportNeedsAReason(t *testing.T) {
	t.Parallel()

	owner, other := center(t), center(t)
	an, hidden := owner.owing("An"), other.owing("Bình")
	class := owner.get("/classes").items("classes")[0]
	lesson := owner.pastLessons(class)[0]
	owner.mark(lesson, an, "PRESENT")

	mai := support(t)
	place := "/v1/organizations/" + owner.orgID
	mai.refused(http.StatusBadRequest, "reason_too_short", http.MethodPost, place+"/support-accesses",
		object{"scope": "LEARNING", "reason": "xem"})

	learning := mai.looking(owner.orgID, "LEARNING")
	assert.InDelta(t, 3600, mai.get(learning).number("seconds_left"), 60)
	mai.closed(learning + "/students")

	assert.Len(t, mai.get(learning+"/classes").items("classes"), 1)
	assert.Equal(t, 1, mai.get(learning+"/classes/"+class.text("id")).number("students"))
	sheet := mai.get(learning + "/sessions/" + lesson)
	assert.Equal(t, "PRESENT", sheet.items("students")[0].text("status"))

	money := mai.looking(owner.orgID, "FINANCE")
	assert.Equal(t, 500_000, mai.get(money + "/students").items("students")[0].number("owed"))
	tuition := mai.get(money + "/students/" + an.text("id"))
	assert.Equal(t, 500_000, tuition.items("charges")[0].number("owed"))
	mai.refused(http.StatusNotFound, notFound, http.MethodGet, money+"/students/"+hidden.text("id"), nil)

	for _, private := range []string{phoneOf(an), "Mẹ An", owner.email} {
		assert.NotContains(t, fmt.Sprint(sheet, tuition), private)
	}

	// Another colleague cannot use it, and it ends: by hand or after an hour.
	administrator(t).closed(learning + "/classes")
	mai.done(http.MethodPost, learning+"/close", nil)
	mai.closed(learning + "/classes")
	shift(t, supportAccessExpired, money[len("/v1/support-accesses/"):])
	mai.closed(money + "/students")
}

// Scenario: E2E-ADM-003.
func TestSupportIsLogged(t *testing.T) {
	t.Parallel()

	owner := center(t)
	owner.student("An")

	admin, mai := administrator(t), support(t)
	admin.get(admin.looking(owner.orgID, "LEARNING") + "/classes")
	mai.get(mai.looking(owner.orgID, "FINANCE") + "/students")

	opened := map[string]string{}

	for _, entry := range admin.get("/v1/audit-logs?organization_id=" + owner.orgID).items("entries") {
		assert.NotEmpty(t, entry.text("at"))

		if entry.text("action") == "support.open" {
			opened[entry.text("staff_name")] = entry.obj("details").text("reason")
		}
	}

	assert.Equal(t, map[string]string{"Quản trị": supportReason, "Mai": supportReason}, opened, "administrators too")
	mai.refused(http.StatusForbidden, forbidden, http.MethodGet, "/v1/audit-logs", nil)
}

// Scenario: E2E-ADM-004.
func TestGroupsGivePermissionsAtOnce(t *testing.T) {
	t.Parallel()

	admin := administrator(t)
	name := unique("Nhóm")
	group := where(admin.create("/v1/groups", object{"name": name, "description": ""}).items("groups"), "name", name)
	an, _ := setUp(t, admin.staff("An").text("link"))
	id := an.get("/v1/me").obj("staff").text("id")
	path := "/v1/groups/" + group.text("id")
	role := where(admin.get("/v1/groups").items("roles"), "code", "SUPPORT").text("id")

	admin.put(path+"/members/"+id, nil)
	an.refused(http.StatusForbidden, forbidden, http.MethodGet, "/v1/organizations", nil)

	// The role of a group is for everyone in it, from the next request on.
	admin.put(path+"/roles/"+role, nil)
	an.get("/v1/organizations")
	admin.remove(path + "/roles/" + role)
	an.refused(http.StatusForbidden, forbidden, http.MethodGet, "/v1/organizations", nil)

	// Two groups add up.
	other := "/v1/groups/" + admin.group(supportGroup).text("id") + "/members/" + id
	admin.put(other, nil)
	an.get("/v1/organizations")
	admin.remove(path + "/members/" + id)
	an.get("/v1/organizations")
	admin.remove(other)
	an.refused(http.StatusForbidden, forbidden, http.MethodGet, "/v1/organizations", nil)

	logged := []string{}

	for _, entry := range admin.get("/v1/audit-logs").items("entries") {
		if entry.text("subject_name") == name {
			logged = append(logged, entry.text("action"))
		}
	}

	assert.Subset(t, logged, []string{"group.add_member", "group.add_role", "group.remove_role", "group.remove_member"})
}

// Scenario: E2E-ADM-005.
func TestOneAdministratorStays(t *testing.T) {
	t.Parallel()

	admin, mai := administrator(t), support(t)
	id := admin.get("/v1/me").obj("staff").text("id")
	group := admin.group(adminGroup)
	path := "/v1/groups/" + group.text("id")
	admin.refused(http.StatusConflict, "last_admin", http.MethodDelete, path+"/members/"+id, nil)
	admin.refused(http.StatusConflict, "last_admin", http.MethodDelete, path+"/roles/"+group["role_ids"].(list)[0].(string), nil) //nolint:errcheck,forcetypeassert // A test may panic.
	admin.refused(http.StatusConflict, "last_admin", http.MethodPatch, "/v1/staff/"+id, object{"disabled": true})

	// Nobody makes themselves an administrator.
	mine := mai.get("/v1/me").obj("staff").text("id")
	mai.refused(http.StatusForbidden, forbidden, http.MethodPut, path+"/members/"+mine, nil)
	mai.refused(http.StatusForbidden, forbidden, http.MethodPost, "/v1/staff",
		object{"email": unique("noibo"), "display_name": "Bạn", "group_ids": list{group["id"]}})
}

// Scenario: E2E-ADM-006.
func TestSuspendACenter(t *testing.T) {
	t.Parallel()

	owner := center(t)
	an := owner.owing("An")
	parent, admin, mai := owner.parentOf(an), administrator(t), support(t)
	path := "/v1/organizations/" + owner.orgID
	suspend := func(suspended bool) object { return object{"suspended": suspended, "reason": supportReason} }

	mai.refused(http.StatusForbidden, forbidden, http.MethodPut, path+"/suspension", suspend(true))
	assert.NotNil(t, admin.put(path+"/suspension", suspend(true))["suspended_at"])
	owner.refused(http.StatusForbidden, "organization_suspended", http.MethodGet, "/students", nil)
	parent.refused(http.StatusForbidden, "organization_suspended", http.MethodGet, parent.child(an)+"/tuition", nil)
	assert.Equal(t, true, owner.get("/v1/me").items("memberships")[0]["suspended"])

	assert.Nil(t, admin.put(path+"/suspension", suspend(false))["suspended_at"])
	assert.Equal(t, 1, owner.get("/students").number("total"), "nothing was lost")

	found := mai.get("/v1/organizations?q=sao%20mai").items("organizations")
	require.NotEmpty(t, found)
	assert.Equal(t, "Trung tâm Sao Mai", mai.get(path).text("name"))
}
