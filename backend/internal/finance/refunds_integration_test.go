//go:build integration

package finance_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func refundPath(student object) string { return fmt.Sprintf("/students/%v/refunds", student["id"]) }

func refundOf(amount int, revision any) object {
	return object{"amount": amount, "method": "CASH", "refunded_on": days(0), "reason": "Em nghỉ học", "revision": revision}
}

// Money that was paid too much goes back to the parent once, and out of the credit.
func TestRefund(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an, _ := p.oweMonth("An")
	parent := p.parentOf(an, "me")
	over := p.record(true, p.line(an["id"], p.open()[0]["id"], 900_000))[0]
	seen := p.payments(an["id"])["revision"]

	p.refused(http.StatusBadRequest, "invalid_amount", http.MethodPost, refundPath(an), refundOf(400_001, seen))
	p.refused(http.StatusBadRequest, "invalid_amount", http.MethodPost, refundPath(an), refundOf(0, seen))
	p.refused(http.StatusBadRequest, "invalid_amount", http.MethodPost, refundPath(an), refundOf(-1, seen))
	assert.Equal(t, map[int]int{http.StatusOK: 1, http.StatusConflict: 4}, p.together(http.MethodPost, refundPath(an), refundOf(300_000, seen)))

	of := p.payments(an["id"])
	assert.Equal(t, []int64{0, 100_000}, numbers(of, "owed", "credit"))

	refunds := items(of["refunds"])
	require.Len(t, refunds, 1)
	assert.Equal(t, []any{300_000.0, "CASH", days(0), "Em nghỉ học", "chu", false},
		[]any{refunds[0]["amount"], refunds[0]["method"], refunds[0]["refunded_on"], refunds[0]["reason"], refunds[0]["refunded_by"], refunds[0]["reversed"]})
	a.sound()

	back := parent.child(an)
	assert.EqualValues(t, 100_000, number(back["credit"]))
	assert.Equal(t, object{"id": refunds[0]["id"], "amount": 300_000.0, "method": "CASH", "refunded_on": days(0)}, items(back["refunds"])[0])

	// The payment cannot be taken back while the parent has some of that money.
	reverse := object{"action": "REVERSE", "reason": "Nhầm"}
	p.refused(http.StatusConflict, "credit_refunded", http.MethodPost, fmt.Sprintf("/payments/%v/decision", over["id"]), reverse)
	assert.Equal(t, []int64{0, 100_000}, numbers(p.payments(an["id"]), "owed", "credit"))
	a.sound()

	undo := fmt.Sprintf("/refunds/%v/reversal", refunds[0]["id"])
	p.refused(http.StatusBadRequest, "required", http.MethodPost, undo, object{"reason": " "})
	assert.Equal(t, map[int]int{http.StatusOK: 1, http.StatusConflict: 4}, p.together(http.MethodPost, undo, object{"reason": "Chưa trả"}))

	of = p.payments(an["id"])
	assert.EqualValues(t, 400_000, number(of["credit"]))
	assert.Equal(t, []any{true, "chu", "Chưa trả"},
		[]any{items(of["refunds"])[0]["reversed"], items(of["refunds"])[0]["reversed_by"], items(of["refunds"])[0]["reversed_reason"]})
	assert.NotEqual(t, seen, of["revision"], "an old form does not refund again")
	assert.Empty(t, items(parent.child(an)["refunds"]), "it never happened")

	p.decide(over, "REVERSE")
	assert.Equal(t, []int64{500_000, 0}, numbers(p.payments(an["id"]), "owed", "credit"))
	a.sound()
}

// Credit from another payment can cover what was handed back.
func TestReversingNextToARefund(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an := p.student("An")
	first := p.record(true, p.line(an["id"], nil, 300_000))[0]
	p.record(true, p.line(an["id"], nil, 500_000))
	p.post(refundPath(an), refundOf(400_000, p.payments(an["id"])["revision"]))

	p.decide(first, "REVERSE")
	assert.EqualValues(t, 100_000, number(p.payments(an["id"])["credit"]))
	a.sound()
}

func TestWhoRefunds(t *testing.T) {
	t.Parallel()

	a := start(t)
	p, other := a.center("chu"), a.center("khac")
	an := p.student("An")
	p.record(true, p.line(an["id"], nil, 300_000))
	seen := p.payments(an["id"])["revision"]

	accountant := p.hire("ketoan", "ACCOUNTANT")
	refund := items(accountant.post(refundPath(an), refundOf(100_000, seen))["refunds"])[0]
	undo := fmt.Sprintf("/refunds/%v/reversal", refund["id"])

	for _, role := range []string{"ADMIN", "RECEPTIONIST", "TEACHER"} {
		hired := p.hire(strings.ToLower(role), role)
		hired.refused(http.StatusForbidden, "forbidden", http.MethodPost, refundPath(an), refundOf(1, seen))
		hired.refused(http.StatusForbidden, "forbidden", http.MethodPost, undo, object{"reason": "x"})
	}

	other.refused(http.StatusNotFound, "not_found", http.MethodPost, refundPath(an), refundOf(1, seen))
	other.refused(http.StatusNotFound, "not_found", http.MethodPost, undo, object{"reason": "x"})

	status, _ := other.send(http.MethodPost, p.org+undo, object{"reason": "x"})
	assert.Equal(t, http.StatusNotFound, status)
	assert.EqualValues(t, 200_000, number(p.payments(an["id"])["credit"]))
}
