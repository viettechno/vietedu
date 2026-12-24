//go:build integration

package finance_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// parentOf returns a new account that may see student.
func (p *person) parentOf(student object, name string) *person {
	p.app.t.Helper()

	parent := p.app.register(name)
	parent.org, parent.orgID = p.org, p.orgID
	contact := items(student["guardians"])[0]

	created := p.must(http.StatusCreated, http.MethodPost,
		fmt.Sprintf("%s/students/%v/guardians/%v/invitation", p.org, student["id"], contact["id"]), nil)
	link := text(created["link"])
	_, token, _ := strings.Cut(link, "#")

	status, answer := parent.send(http.MethodPost, "/v1/guardian-invitations/accept", object{"token": token, "contact": contact["phone"]})
	require.Equal(p.app.t, http.StatusNoContent, status, "%s", answer)

	return parent
}

func (p *person) child(student object) object {
	p.app.t.Helper()

	return p.get(fmt.Sprintf("/children/%v/tuition", student["id"]))
}

func TestChildTuition(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an, _ := p.oweMonth("An")
	binh, _ := p.oweMonth("Bình")
	parent := p.parentOf(an, "me")

	seen := parent.child(an)
	assert.Equal(t, []int64{500_000, 0, 0}, numbers(seen, "owed", "credit", "pending"))
	assert.Nil(t, seen["account"])
	assert.Empty(t, items(seen["statements"])[0]["qr_png"])

	p.useAccount("0011223344")

	statement := items(parent.child(an)["statements"])[0]
	assert.NotEmpty(t, statement["qr_png"])
	assert.Equal(t, "0011223344", parent.child(an)["account"].(object)["account_number"]) //nolint:forcetypeassert,errcheck // A test may panic.
	assert.EqualValues(t, 500_000, number(items(statement["items"])[0]["amount"]))

	// PAY-02 also for what the parent sees: pending money does not lower the debt.
	pending := p.record(false, p.line(an["id"], statement["id"], 200_000))[0]
	assert.Equal(t, []int64{500_000, 200_000}, numbers(parent.child(an), "owed", "pending"))

	p.decide(pending, "CONFIRM")

	seen = parent.child(an)
	assert.Equal(t, []int64{300_000, 0}, numbers(seen, "owed", "pending"))
	require.Len(t, items(seen["payments"]), 1)

	mistake := p.record(false, p.line(an["id"], statement["id"], 100_000))[0]
	p.decide(mistake, "REJECT")

	seen = parent.child(an)
	assert.Len(t, items(seen["payments"]), 1, "what was entered by mistake is not the parent's business")

	encoded, err := json.Marshal(seen)
	require.NoError(t, err)

	for _, hidden := range []string{"Nhầm", "chu", "Bình", "recorded_by", "reason", "reminded_at", "consent"} {
		assert.NotContains(t, string(encoded), hidden)
	}

	parent.refused(http.StatusNotFound, "not_found", http.MethodGet, fmt.Sprintf("/children/%v/tuition", binh["id"]), nil)

	for _, path := range []string{"/students/%v/tuition", "/students/%v/payments", "/debts?x=%v", "/open-statements?x=%v", "/payments?x=%v"} {
		parent.refused(http.StatusNotFound, "not_found", http.MethodGet, fmt.Sprintf(path, an["id"]), nil)
	}

	// PAR-04.
	contact := items(an["guardians"])[0]
	p.must(http.StatusOK, http.MethodDelete, fmt.Sprintf("%s/students/%v/guardians/%v/access", p.org, an["id"], contact["id"]), nil)
	parent.refused(http.StatusNotFound, "not_found", http.MethodGet, fmt.Sprintf("/children/%v/tuition", an["id"]), nil)
	p.refused(http.StatusNotFound, "not_found", http.MethodGet, fmt.Sprintf("/children/%v/tuition", an["id"]), nil)
}

func TestChildSessionsLeft(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	class := p.class("Toán", p.packages(100_000, 12))
	an := p.student("An")
	session := p.lesson(class, today())
	enrollment := p.enroll(class, days(0), an)["An"]
	p.mark(session, an, "PRESENT")

	parent := p.parentOf(an, "me")
	left := items(parent.child(an)["packages"])
	require.Len(t, left, 1)
	assert.Equal(t, "Toán", left[0]["class_name"])
	assert.EqualValues(t, 11, number(left[0]["sessions_left"]))

	// Leaving at a later day: the package is in use until then.
	p.withdraw(class, enrollment, days(7))
	assert.Len(t, items(parent.child(an)["packages"]), 1)
}
