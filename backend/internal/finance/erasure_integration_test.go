//go:build integration

package finance_test

import (
	"bytes"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"
)

// Nobody could be asked about open money afterwards, so it comes first. What
// was booked stays as it was.
func TestEraseStudentWithMoney(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an, class := p.oweMonth("An")
	p.oweMonth("Bình")

	path := fmt.Sprintf("/students/%v/erasure", an["id"])
	blockers := func() any { return p.get(path)["blockers"] }
	assert.Equal(t, list{"ENROLLED", "OWED"}, blockers())

	p.withdraw(class, p.enrollmentOf(class, an), days(-1))
	statement := p.open()[0]["id"]

	for _, one := range p.open() {
		if one["student_id"] == an["id"] {
			statement = one["id"]
		}
	}

	paid := p.record(false, p.line(an["id"], statement, 600_000))[0]

	assert.Equal(t, list{"OWED", "PENDING_PAYMENT"}, blockers())
	p.decide(paid, "CONFIRM")
	assert.Equal(t, list{"CREDIT"}, blockers())
	p.refused(http.StatusConflict, "erasure_blocked", http.MethodPost, path, object{"code": an["code"]})
	p.post(refundPath(an), refundOf(100_000, p.payments(an["id"])["revision"]))

	status, file := p.send(http.MethodGet, fmt.Sprintf("%s/students/%v/export", p.org, an["id"]), nil)
	require.Equal(t, http.StatusOK, status, "%s", file)

	book, err := excelize.OpenReader(bytes.NewReader(file), excelize.Options{RawCellValue: true})
	require.NoError(t, err)

	for sheet, lines := range map[string]int{"Học phí": 1, "Tiền đã nhận": 1, "Hoàn tiền": 1, "Số dư": 2, "Công nợ": 0} {
		rows, err := book.GetRows(sheet)
		require.NoError(t, err)
		assert.Len(t, rows, 1+lines, sheet)
		assert.NotContains(t, fmt.Sprint(rows), "Bình", sheet)
	}

	ledger := func() string {
		var sum string

		a.scan(&sum, `SELECT md5(string_agg(line, '|' ORDER BY line)) FROM (
			SELECT t::text AS line FROM finance.receivables t UNION ALL SELECT t::text FROM finance.payments t
			UNION ALL SELECT t::text FROM finance.payment_allocations t UNION ALL SELECT t::text FROM finance.refunds t
			UNION ALL SELECT t::text FROM finance.student_credit_entries t UNION ALL SELECT t::text FROM finance.tuition_statements t) x`)

		return sum
	}
	before := ledger()

	assert.Equal(t, object{"outcome": "ANONYMIZE", "blockers": list{}, "reserved_sessions": 0.0}, p.post(path, object{"code": an["code"]}))
	assert.Equal(t, before, ledger())
	a.sound()
	assert.Equal(t, "Học sinh đã xóa", p.tuition(an)["full_name"])

	// Nothing new starts for them.
	p.refused(http.StatusConflict, "consent_refused", http.MethodPost, "/opening-debts", openingDebt(an))
}

// Sessions already paid for are given back, or not, before the student is gone.
func TestEraseStudentWithUnusedSessions(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	class, an := p.class("6A", p.packages(100_000, 10)), p.student("An")
	p.lessons(class, lastMonth(1))
	p.enroll(class, day(lastMonth(1)), an)
	p.pay(items(p.tuition(an)["charges"])[0]["id"], 1_000_000)
	p.withdraw(class, p.enrollmentOf(class, an), days(-1))

	assert.Equal(t, list{"UNUSED_SESSIONS"}, p.get(fmt.Sprintf("/students/%v/erasure", an["id"]))["blockers"])
}

// Money without a class, such as a debt from before, is reason enough to keep the line.
func TestEraseStudentWithOnlyOpeningDebt(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an := p.student("An")
	path := fmt.Sprintf("/students/%v/erasure", an["id"])
	assert.Equal(t, "DELETE", p.get(path)["outcome"])

	p.must(http.StatusCreated, http.MethodPost, p.org+"/opening-debts", openingDebt(an))
	assert.Equal(t, list{"OWED"}, p.get(path)["blockers"])
	p.post(fmt.Sprintf("/charges/%v/adjustments", items(p.tuition(an)["charges"])[0]["id"]),
		object{"amount": -100_000, "cost": 100_000, "reason": "Xóa nợ"})
	assert.Empty(t, p.get(path)["blockers"])
	assert.Equal(t, "ANONYMIZE", p.get(path)["outcome"])
}

func (p *person) enrollmentOf(class, student object) string {
	p.app.t.Helper()

	var id string

	p.app.scan(&id, `SELECT id::text FROM learning.enrollments WHERE class_id = $1 AND student_id = $2`, class["id"], student["id"])

	return id
}

func openingDebt(student object) object {
	return object{"due_on": days(7), "debts": list{object{"student_id": student["id"], "amount": 100_000, "note": ""}}}
}
