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

	assert.Equal(t, object{"outcome": "ANONYMIZE", "blockers": list{}, "reserved_sessions": 0.0, "uncharged": false}, p.post(path, object{"code": an["code"]}))
	assert.Equal(t, before, ledger())
	a.sound()
	assert.Equal(t, "Học sinh đã xóa", p.tuition(an)["full_name"])

	// Nothing new starts for them.
	p.refused(http.StatusConflict, "consent_refused", http.MethodPost, "/opening-debts", openingDebt(an))
	assert.Equal(t, true, p.payments(an["id"])["erased"])
	p.refused(http.StatusConflict, "student_erased", http.MethodPost, "/payments", batch(true, p.line(an["id"], nil, 100_000)))

	p.refused(http.StatusConflict, "student_erased", http.MethodPut, "/enrollments/"+p.enrollmentOf(class, an)+"/tuition",
		object{"policy_id": nil, "discount_percent": 10, "discount_amount": 0, "discount_reason": "Con chị Hoa", "discount_until": ""})

	adjust := fmt.Sprintf("/charges/%v/adjustments", items(p.tuition(an)["charges"])[0]["id"])
	p.refused(http.StatusConflict, "student_erased", http.MethodPost, adjust, object{"amount": 50_000, "cost": 500_000, "reason": "Tiền sách"})

	// What was booked by mistake can still be put right.
	p.post(fmt.Sprintf("/refunds/%v/reversal", items(p.payments(an["id"])["refunds"])[0]["id"]), object{"reason": "Chưa hoàn"})
	p.decide(paid, "REVERSE")
	p.post(adjust, object{"amount": -500_000, "cost": 500_000, "reason": "Không thu nữa"})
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

// Lessons that nobody charged for are the owner's to forget, so this only warns.
func TestEraseStudentWithUnchargedLessons(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")

	for name, policy := range map[string]object{
		"tháng": p.monthly(500_000), "gói": p.packages(100_000, 1), "chưa đặt": nil, "khóa": p.policy("COURSE", object{
			"amount": 1_000_000, "course_sessions": 10, "installments": list{object{"amount": 1_000_000, "due_on": days(20)}},
		}),
	} {
		class, an, refused := p.class("Lớp "+name, nil), p.student("An "+name), p.student("Bình "+name)
		lessons := p.lessons(class, firstDays(2)...)
		p.enroll(class, day(firstDays(1)[0]), an, refused)

		uncharged := func(student object) []any {
			view := p.get(fmt.Sprintf("/students/%v/erasure", student["id"]))

			return []any{view["uncharged"], view["blockers"]}
		}

		for _, lesson := range lessons {
			p.mark(lesson, an, "PRESENT")
			p.mark(lesson, refused, "PRESENT")
		}

		// Set late, so that a course is not charged on enrolling.
		if policy != nil {
			p.put(fmt.Sprintf("/classes/%v/tuition", class["id"]), object{"policy_id": policy["id"], "period_day": 1})
		}

		p.withdraw(class, p.enrollmentOf(class, an), days(-1))
		p.withdraw(class, p.enrollmentOf(class, refused), days(-1))
		p.consent(refused, "DECLINED")
		assert.Equal(t, true, uncharged(an)[0], name)
		assert.Equal(t, false, uncharged(refused)[0], name)
	}
}

// A package only knows of lessons that were marked.
func TestEraseStudentWithUnmarkedLesson(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	class, an := p.class("6A", nil), p.student("An")
	lesson := p.lesson(class, lastMonth(1))
	p.enroll(class, day(lastMonth(1)), an)
	p.put(fmt.Sprintf("/classes/%v/tuition", class["id"]), object{"policy_id": p.packages(100_000, 1)["id"], "period_day": 1})
	p.withdraw(class, p.enrollmentOf(class, an), days(-1))

	path := fmt.Sprintf("/students/%v/erasure", an["id"])
	assert.Equal(t, true, p.get(path)["uncharged"])
	p.mark(lesson, an, "ABSENT")
	assert.Equal(t, false, p.get(path)["uncharged"], "an absence does not use up a session")
}

// The family may be due some of an issued month after leaving in it.
func TestEraseStudentWithChangedMonth(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	class, an := p.class("6A", p.monthly(500_000)), p.student("An")
	p.lessons(class, lastMonth(1), lastMonth(2))
	p.enroll(class, day(lastMonth(1)), an)
	p.issue(monthOf(lastMonth(1)))
	p.pay(items(p.tuition(an)["charges"])[0]["id"], 500_000)
	p.withdraw(class, p.enrollmentOf(class, an), day(lastMonth(1)))

	path := fmt.Sprintf("/students/%v/erasure", an["id"])
	assert.Equal(t, list{"TUITION_CHANGED"}, p.get(path)["blockers"])

	change := items(p.tasks()["changed"])[0]
	after := change["after"].(object) //nolint:forcetypeassert,errcheck // A test may panic.
	p.post(fmt.Sprintf("/charges/%v/recalculation", change["charge_id"]), object{"amount": after["amount"], "apply": true})
	assert.Equal(t, list{"CREDIT"}, p.get(path)["blockers"])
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
