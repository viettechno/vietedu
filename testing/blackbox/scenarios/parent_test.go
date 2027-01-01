package scenarios_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	parentLookup = "/v1/guardian-invitations/lookup"
	parentAccept = "/v1/guardian-invitations/accept"
)

func (a *actor) access(student object) string {
	a.t.Helper()

	return a.get("/students/" + student.text("id")).items("guardians")[0].text("access")
}

// Scenario: E2E-PAR-001.
func TestParentLinkWorksOnce(t *testing.T) {
	t.Parallel()

	a := center(t)
	an := a.student("An")
	assert.Equal(t, "NONE", a.access(an))

	token := a.parentLink(an)
	assert.Equal(t, "INVITED", a.access(an))
	assert.Equal(t, object{"organization_name": "Trung tâm Sao Mai"}, visitor(t).post(parentLookup, object{"token": token}))

	parent := register(t, "Mẹ An")
	accept := object{"token": token, "contact": phoneOf(an)}
	visitor(t).refused(http.StatusUnauthorized, unauthorized, http.MethodPost, parentAccept, accept)
	parent.done(http.MethodPost, parentAccept, accept)
	assert.Equal(t, []string{"Trung tâm Sao Mai: An"}, parent.children())
	assert.Equal(t, "ACTIVE", a.access(an))

	stranger := register(t, "Người lạ")
	stranger.refused(http.StatusNotFound, linkInvalid, http.MethodPost, parentAccept, accept)
	assert.Empty(t, stranger.children())
}

// Scenario: E2E-PAR-002.
func TestParentLinksThatNoLongerWork(t *testing.T) {
	t.Parallel()

	a := center(t)
	an, parent := a.student("An"), register(t, "Mẹ An")
	refused := func(token string) {
		t.Helper()
		parent.refused(http.StatusNotFound, linkInvalid, http.MethodPost, parentAccept, object{"token": token, "contact": phoneOf(an)})
	}

	first, second := a.parentLink(an), a.parentLink(an)
	refused(first)
	a.remove(contactOf(an) + "/invitation")
	refused(second)

	third := a.parentLink(an)
	shift(t, parentInvitationExpired, an.text("id"))
	refused(third)
	assert.Equal(t, "EXPIRED", a.access(an))
	assert.Empty(t, parent.children())
}

// Scenario: E2E-PAR-003.
func TestChildrenAtTwoCenters(t *testing.T) {
	t.Parallel()

	first, second := center(t), register(t, "Thầy Minh").open("INDIVIDUAL", "Lớp thầy Minh")
	an, chi := first.owing("An"), second.student("Chi")
	hidden := first.student("Bình")

	parent := first.parentOf(an)
	parent.done(http.MethodPost, parentAccept, object{"token": second.parentLink(chi), "contact": phoneOf(chi)})
	assert.Equal(t, []string{"Lớp thầy Minh: Chi", "Trung tâm Sao Mai: An"}, parent.children())

	parent.get(parent.child(an) + "/sessions?from=" + days(0) + "&to=" + days(6))
	parent.get(second.org + "/children/" + chi.text("id") + "/tuition")

	for _, path := range []string{
		first.org + "/children/" + hidden.text("id") + "/tuition", first.org + "/children/" + chi.text("id") + "/tuition",
		first.org + "/students", first.org + "/students/" + an.text("id"), first.org + "/debts",
	} {
		parent.refused(http.StatusNotFound, notFound, http.MethodGet, path, nil)
	}
}

// Scenario: E2E-PAR-004.
func TestRevokedParentsSeeNothing(t *testing.T) {
	t.Parallel()

	a := center(t)
	an := a.owing("An")
	parent := a.parentOf(an)
	parent.get(parent.child(an) + "/tuition")

	a.remove(contactOf(an) + "/access")
	parent.refused(http.StatusNotFound, notFound, http.MethodGet, parent.child(an)+"/tuition", nil)
	parent.refused(http.StatusNotFound, notFound, http.MethodGet, parent.child(an)+"/sessions?from="+days(0)+"&to="+days(6), nil)
	assert.Empty(t, parent.children())
}

// Scenario: E2E-PAR-005.
func TestForwardedLinkNeedsTheContact(t *testing.T) {
	t.Parallel()

	a := center(t)
	an, stranger := a.student("An"), register(t, "Người lạ")
	token := a.parentLink(an)
	stranger.refused(http.StatusConflict, "contact_mismatch", http.MethodPost, parentAccept, object{"token": token, "contact": "0911999888"})
	assert.Empty(t, stranger.children())

	parent := register(t, "Mẹ An")
	parent.done(http.MethodPost, parentAccept, object{"token": token, "contact": "+84" + strings.TrimPrefix(phoneOf(an), "0")})
	assert.Len(t, parent.children(), 1, "the same number, written in another way")
}

// Scenario: E2E-PAR-006.
func TestWhatParentsSee(t *testing.T) {
	t.Parallel()

	a := center(t)
	a.useAccount("0011002233")

	an := a.owing("An")
	class := a.get("/classes").items("classes")[0]
	a.post(sheetOf(a.pastLessons(class)[0]), marking("", an, "PRESENT", 0))
	a.post(sheetOf(a.pastLessons(class)[0]), marking("Ghi chú nội bộ", an, "EXCUSED", 1))

	mistake := a.receive(false, an, 1000)
	a.post(decisionOf(mistake), object{"action": "REJECT", "reason": "Ghi chú nội bộ"})
	a.receive(true, an, 200_000)

	parent := a.parentOf(an)
	seen := parent.get(parent.child(an) + "/tuition")
	require.Len(t, seen.items("payments"), 1, "without the mistake")
	assert.Equal(t, []int{300_000, 0}, seen.numbers("owed", "pending"))
	assert.NotEmpty(t, seen.items("statements")[0].text("qr_png"))

	lessons := parent.get(parent.child(an) + "/sessions?from=" + day(lastMonth(1)) + "&to=" + day(lastMonth(7)))
	assert.Equal(t, "EXCUSED", lessons.items("sessions")[0].text("attendance"))

	for _, hidden := range []string{"Ghi chú nội bộ", "Cô Chủ", "recorded_by", "marked_by"} {
		assert.NotContains(t, fmt.Sprint(seen, lessons), hidden)
	}
}
