//go:build integration

package finance_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func opening(due string, debts ...object) object { return object{"due_on": due, "debts": debts} }

func oldDebt(student object, amount int, note string) object {
	return object{"student_id": student["id"], "amount": amount, "note": note}
}

// What was owed before the center came is asked for, paid and corrected like the rest.
func TestOpeningDebts(t *testing.T) {
	t.Parallel()

	p := start(t).center("chu")
	an, binh := p.student("An"), p.student("Bình")
	assert.Empty(t, items(p.get("/opening-debts")["debts"]))

	added := items(p.must(http.StatusCreated, http.MethodPost, p.org+"/opening-debts",
		opening(days(-30), oldDebt(an, 700_000, "  tháng 11 "), oldDebt(binh, 1, "")))["debts"])
	require.Len(t, added, 2)
	assert.Equal(t, []any{"An", "tháng 11", 700_000.0, 700_000.0, days(-30)},
		[]any{added[0]["full_name"], added[0]["note"], added[0]["cost"], added[0]["owed"], added[0]["due_on"]})
	assert.Equal(t, []int64{700_001, 700_001, 0}, numbers(p.get("/debts"), "owed", "overdue", "credit"))

	// A parent can be asked for it.
	statements := p.open()
	require.Len(t, statements, 2)

	text := p.get(fmt.Sprintf("/statements/%v/reminder", statements[0]["id"]))["text"]
	assert.Contains(t, text, "Nợ cũ (tháng 11)")
	assert.NotContains(t, text, "lớp")

	// It goes on the statement of the next month too, and is paid with that.
	class := p.class("6A", p.monthly(500_000))
	p.lessons(class, lastMonth(1))
	p.enroll(class, day(lastMonth(1)), an)
	p.issue(monthOf(lastMonth(1)))

	statements = items(p.payments(an["id"])["statements"])
	require.Len(t, statements, 1)
	assert.EqualValues(t, 1_200_000, number(statements[0]["owed"]))

	paid := p.record(true, p.line(an["id"], statements[0]["id"], 1_200_000))[0]
	assert.Zero(t, number(p.tuition(an)["owed"]))
	p.decide(paid, "REVERSE")

	// A mistake is corrected with a reason.
	charge := p.openingOf(an)
	assert.Equal(t, []any{"", 700_000.0}, []any{charge["class_name"], charge["owed"]})
	p.post(fmt.Sprintf("/charges/%v/adjustments", charge["id"]), object{"amount": -200_000, "cost": 700_000, "reason": "Nhập nhầm"})
	assert.EqualValues(t, 500_000, number(p.openingOf(an)["cost"]))
	assert.EqualValues(t, 1_000_000, number(p.tuition(an)["owed"]))
	assert.EqualValues(t, 500_000, number(items(p.get("/opening-debts")["debts"])[0]["cost"]))
}

func (p *person) openingOf(student object) object {
	p.app.t.Helper()

	for _, charge := range items(p.tuition(student)["charges"]) {
		if charge["calculation"].(object)["method"] == "OPENING" { //nolint:forcetypeassert,errcheck // A test may panic.
			return charge
		}
	}

	p.app.t.Fatal("no opening debt")

	return nil
}

func TestOpeningDebtsAreAddedOnce(t *testing.T) {
	t.Parallel()

	a := start(t)
	p, other := a.center("chu"), a.center("khac")
	an, binh, chi, la := p.student("An"), p.student("Bình"), p.student("Chi"), other.student("Lạ")
	p.consent(chi, "DECLINED")
	p.must(http.StatusCreated, http.MethodPost, p.org+"/opening-debts", opening(days(0), oldDebt(an, 100_000, "")))

	for _, test := range []struct {
		status int
		code   string
		body   object
	}{
		{http.StatusConflict, "tuition_changed", opening(days(0), oldDebt(binh, 1, ""), oldDebt(an, 100_000, ""))},
		{http.StatusConflict, "consent_refused", opening(days(0), oldDebt(binh, 1, ""), oldDebt(chi, 1, ""))},
		{http.StatusNotFound, "not_found", opening(days(0), oldDebt(binh, 1, ""), oldDebt(la, 1, ""))},
		{http.StatusBadRequest, "invalid_request", opening(days(0), oldDebt(binh, 1, ""), oldDebt(binh, 1, ""))},
		{http.StatusBadRequest, "invalid_request", opening(days(0))},
		{http.StatusBadRequest, "invalid_amount", opening(days(0), oldDebt(binh, 0, ""))},
		{http.StatusBadRequest, "invalid_amount", opening(days(0), oldDebt(binh, -5, ""))},
		{http.StatusBadRequest, "invalid_date", opening("", oldDebt(binh, 1, ""))},
	} {
		p.refused(test.status, test.code, http.MethodPost, "/opening-debts", test.body)
	}

	refusal := p.must(http.StatusConflict, http.MethodPost, p.org+"/opening-debts", opening(days(0), oldDebt(binh, 1, ""), oldDebt(chi, 1, "")))
	assert.Equal(t, chi["id"], refusal["field"], "whom to take off the list")

	assert.Equal(t, 1, a.count("receivables"), "all of a list or nothing")
	assert.Equal(t, 1, a.count("tuition_statements"))
	assert.Empty(t, items(other.get("/opening-debts")["debts"]))
}
