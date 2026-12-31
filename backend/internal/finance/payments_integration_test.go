//go:build integration

package finance_test

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image/png"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// line is money from a student, as someone who has just looked at them records it.
func (p *person) line(student, statement any, amount int) object {
	p.app.t.Helper()

	return object{"student_id": student, "statement_id": statement, "amount": amount, "revision": p.payments(student)["revision"]}
}

func (p *person) payments(student any) object {
	p.app.t.Helper()

	return p.get(fmt.Sprintf("/students/%v/payments", student))
}

func batch(confirmed bool, lines ...object) object {
	return object{"confirmed": confirmed, "method": "BANK_TRANSFER", "received_on": days(0), "payments": lines}
}

func (p *person) record(confirmed bool, lines ...object) []object {
	p.app.t.Helper()

	return items(p.must(http.StatusCreated, http.MethodPost, p.org+"/payments", batch(confirmed, lines...))["payments"])
}

func (p *person) decide(payment object, action string) object {
	p.app.t.Helper()

	return p.post(fmt.Sprintf("/payments/%v/decision", payment["id"]), object{"action": action, "reason": "Nhầm"})
}

func (p *person) open() []object {
	p.app.t.Helper()

	return items(p.get("/open-statements")["statements"])
}

// oweMonth charges a student 500.000 for the last month.
func (p *person) oweMonth(name string) (student, class object) {
	p.app.t.Helper()

	class = p.class("Lớp "+name, p.monthly(500_000))
	student = p.student(name)
	p.lessons(class, lastMonth(1))
	p.enroll(class, day(lastMonth(1)), student)
	p.issue(monthOf(lastMonth(1)))

	return student, class
}

func (p *person) useAccount(number string) object {
	p.app.t.Helper()

	return p.put("/payment-account", object{"bank_bin": "970436", "account_number": number, "account_holder": "Nguyễn Thị Đào"})
}

// PAY-02 and PAY-04 to PAY-07.
func TestPayments(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an, _ := p.oweMonth("An")
	statement := p.open()[0]
	assert.EqualValues(t, 500_000, number(statement["owed"]))

	receptionist := p.hire("letan", "RECEPTIONIST")
	pending := receptionist.record(false, receptionist.line(an["id"], statement["id"], 300_000))[0]
	assert.Equal(t, []any{"PENDING", true, "letan", ""}, []any{pending["status"], pending["mine"], pending["recorded_by"], pending["confirmed_by"]})
	assert.Equal(t, []int64{500_000, 300_000}, numbers(p.open()[0], "owed", "pending"))

	confirm := object{"action": "CONFIRM", "reason": ""}
	path := fmt.Sprintf("/payments/%v/decision", pending["id"])
	receptionist.refused(http.StatusForbidden, "forbidden", http.MethodPost, path, confirm)
	assert.Equal(t, map[int]int{http.StatusOK: 1, http.StatusConflict: 4}, p.together(http.MethodPost, path, confirm))
	assert.Equal(t, []int64{200_000, 0}, numbers(p.open()[0], "owed", "pending"))
	assert.Equal(t, "PARTIALLY_PAID", a.status(an))

	// Someone else, or a second press, still sees what is owed from before.
	rest := batch(true, p.line(an["id"], statement["id"], 300_000))
	assert.Equal(t, map[int]int{http.StatusCreated: 1, http.StatusConflict: 4}, p.together(http.MethodPost, "/payments", rest))
	assert.Equal(t, []int64{0, 100_000}, numbers(p.payments(an["id"]), "owed", "credit"))
	assert.Equal(t, "PAID", a.status(an))
	assert.Empty(t, p.open())
	a.sound()

	latest := items(p.payments(an["id"])["payments"])[0]
	reversed := p.decide(latest, "REVERSE")
	assert.Equal(t, []any{"REVERSED", "chu", "Nhầm"}, []any{reversed["status"], reversed["closed_by"], reversed["closed_reason"]})
	assert.Equal(t, []int64{200_000, 0}, numbers(p.payments(an["id"]), "owed", "credit"))
	p.refused(http.StatusConflict, "tuition_changed", http.MethodPost, fmt.Sprintf("/payments/%v/decision", latest["id"]),
		object{"action": "REVERSE", "reason": "x"})

	p.decide(pending, "REVERSE")
	assert.EqualValues(t, 500_000, number(p.payments(an["id"])["owed"]))
	assert.Equal(t, "OPEN", a.status(an))
	assert.Len(t, items(p.get("/payments")["payments"]), 2)
	a.sound()
}

func (a *app) status(student object) string {
	a.t.Helper()

	var status string

	a.scan(&status, `SELECT string_agg(status, ', ' ORDER BY due_on, created_at) FROM finance.receivables WHERE student_id = $1`, student["id"])

	return status
}

// Whoever records something by mistake takes it back, until it is confirmed.
func TestTakingBackOwnPayment(t *testing.T) {
	t.Parallel()

	p := start(t).center("chu")
	an, _ := p.oweMonth("An")
	mine, other := p.hire("letan", "RECEPTIONIST"), p.hire("quantri", "ADMIN")
	recorded := mine.record(false, mine.line(an["id"], nil, 500_000))[0]
	path := fmt.Sprintf("/payments/%v/decision", recorded["id"])

	other.refused(http.StatusForbidden, "forbidden", http.MethodPost, path, object{"action": "REJECT", "reason": "x"})
	mine.refused(http.StatusBadRequest, "required", http.MethodPost, path, object{"action": "REJECT", "reason": ""})
	assert.Equal(t, "REJECTED", mine.decide(recorded, "REJECT")["status"])
	mine.refused(http.StatusConflict, "tuition_changed", http.MethodPost, path, object{"action": "REJECT", "reason": "x"})
	mine.refused(http.StatusForbidden, "forbidden", http.MethodPost, path, object{"action": "REVERSE", "reason": "x"})
	other.refused(http.StatusForbidden, "forbidden", http.MethodPost, "/payments", batch(true, other.line(an["id"], nil, 1)))
	assert.Equal(t, []int64{500_000, 0}, numbers(p.payments(an["id"]), "owed", "credit"))
}

// The statement that was paid comes first, then what is due the earliest.
func TestWhatIsPaidFirst(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an, _ := p.oweMonth("An")
	p.enroll(p.class("Gói", p.packages(100_000, 12)), days(0), an)
	a.exec(`UPDATE finance.receivables SET due_on = current_date - 3 WHERE kind = 'MONTHLY'`)

	open := p.open()
	require.Len(t, open, 2)

	bought := open[0]
	if number(bought["owed"]) != 1_200_000 {
		bought = open[1]
	}

	p.record(true, p.line(an["id"], bought["id"], 1_200_000))
	open = p.open()
	require.Len(t, open, 1)
	assert.Equal(t, []int64{500_000, 500_000}, numbers(open[0], "owed", "overdue"))

	// What is left of a statement goes to other debts before it becomes credit.
	p.enroll(p.class("Gói khác", p.packages(100_000, 2)), days(0), an)
	p.record(true, p.line(an["id"], open[0]["id"], 600_000))
	assert.Equal(t, []int64{100_000, 0}, numbers(p.payments(an["id"]), "owed", "credit"))
	a.sound()
}

// An older debt is asked for on the latest statement only.
func TestNobodyIsAskedTwice(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an, class := p.oweMonth("An")
	first := p.open()[0]

	p.lesson(class, today())
	p.issue(monthOf(today()))

	open := p.open()
	require.Len(t, open, 1)
	assert.NotEqual(t, first["id"], open[0]["id"])
	assert.EqualValues(t, 1_000_000, number(open[0]["owed"]))
	assert.Len(t, open[0]["charges"], 2)
	p.refused(http.StatusConflict, "tuition_changed", http.MethodGet, fmt.Sprintf("/statements/%v/reminder", first["id"]), nil)

	// A parent can still pay with the code of the older one.
	p.record(true, p.line(an["id"], first["id"], 500_000))
	assert.Equal(t, monthOf(today()), items(p.open()[0]["charges"])[0]["month"])
	a.sound()
}

func TestSeveralAtOnce(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an, _ := p.oweMonth("An")
	binh, _ := p.oweMonth("Bình")
	of := map[any]object{}

	for _, one := range p.open() {
		of[one["student_id"]] = one
	}

	lines := []object{p.line(an["id"], of[an["id"]]["id"], 500_000), p.line(binh["id"], of[binh["id"]]["id"], 500_000)}

	// PAY-03: all of it, or nothing.
	stale := object{"student_id": binh["id"], "statement_id": nil, "amount": 1, "revision": "x"}
	p.refused(http.StatusConflict, "tuition_changed", http.MethodPost, "/payments", batch(true, lines[0], stale))
	wrong := p.line(binh["id"], of[an["id"]]["id"], 1)
	p.refused(http.StatusNotFound, "not_found", http.MethodPost, "/payments", batch(true, lines[0], wrong))
	p.refused(http.StatusBadRequest, "invalid_request", http.MethodPost, "/payments", batch(true, lines[0], lines[0]))
	p.refused(http.StatusBadRequest, "invalid_amount", http.MethodPost, "/payments", batch(true, p.line(an["id"], nil, 0)))
	assert.Zero(t, a.count("payments"))
	assert.Zero(t, a.count("payment_allocations"))

	assert.Len(t, p.record(true, lines...), 2)
	assert.Empty(t, p.open())
	a.sound()
}

func TestCreditIsUsed(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an, class := p.oweMonth("An")
	over := p.record(true, p.line(an["id"], p.open()[0]["id"], 900_000))[0]
	path := fmt.Sprintf("/students/%v/credit-use", an["id"])

	p.refused(http.StatusConflict, "tuition_changed", http.MethodPost, path, object{"revision": p.payments(an["id"])["revision"]})
	p.lesson(class, today())
	p.issue(monthOf(today()))

	seen := object{"revision": p.payments(an["id"])["revision"]}
	p.hire("quantri", "ADMIN").refused(http.StatusForbidden, "forbidden", http.MethodPost, path, seen)
	assert.Equal(t, map[int]int{http.StatusOK: 1, http.StatusConflict: 4}, p.together(http.MethodPost, path, seen))
	assert.Equal(t, []int64{100_000, 0}, numbers(p.payments(an["id"]), "owed", "credit"))
	a.sound()

	// The money was not there after all, so what the credit paid is owed again too.
	p.decide(over, "REVERSE")
	assert.Equal(t, []int64{1_000_000, 0}, numbers(p.payments(an["id"]), "owed", "credit"))
	assert.Equal(t, "OPEN, OPEN", a.status(an))
	a.sound()
}

// A payment is taken back after part of it became credit because the charge got
// cheaper: the student owes the new price, and has no credit.
func TestReversingAfterACorrection(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an, class := p.oweMonth("An")
	charge := items(p.tuition(an)["charges"])[0]
	paid := p.record(true, p.line(an["id"], p.open()[0]["id"], 500_000))[0]
	of := p.post(fmt.Sprintf("/charges/%v/adjustments", charge["id"]), object{"amount": -200_000, "cost": 500_000, "reason": "Hỗ trợ"})
	assert.Equal(t, []int64{0, 200_000}, numbers(of, "owed", "credit"))

	// That credit pays for the next month in part.
	p.lesson(class, today())
	p.issue(monthOf(today()))
	p.post(fmt.Sprintf("/students/%v/credit-use", an["id"]), object{"revision": p.payments(an["id"])["revision"]})

	p.decide(paid, "REVERSE")

	of = p.tuition(an)
	assert.Equal(t, []int64{800_000, 0}, numbers(of, "owed", "credit"))
	assert.Equal(t, []int64{300_000, 0, 300_000}, numbers(items(of["charges"])[1], "cost", "paid", "owed"))
	a.sound()
}

// Only what is missing is owed again: credit from elsewhere still pays its part.
func TestReversingPartOfTheCredit(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an := p.student("An")
	first := p.record(true, p.line(an["id"], nil, 100_000))[0]
	p.record(true, p.line(an["id"], nil, 400_000))

	class := p.class("6A", p.monthly(500_000))
	p.lessons(class, lastMonth(1))
	p.enroll(class, day(lastMonth(1)), an)
	p.issue(monthOf(lastMonth(1)))
	p.post(fmt.Sprintf("/students/%v/credit-use", an["id"]), object{"revision": p.payments(an["id"])["revision"]})
	assert.Equal(t, []int64{0, 0}, numbers(p.payments(an["id"]), "owed", "credit"))

	p.decide(first, "REVERSE")
	assert.Equal(t, []int64{100_000, 0}, numbers(p.payments(an["id"]), "owed", "credit"))
	assert.Equal(t, "PARTIALLY_PAID", a.status(an))
	a.sound()
}

// A charge that was free gets a statement once it costs something.
func TestStatementForWhatWasFree(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	class := p.class("6A", p.monthly(500_000))
	an := p.student("An")
	p.lessons(class, lastMonth(1))
	enrolled := p.enroll(class, day(lastMonth(1)), an)
	p.put("/enrollments/"+enrolled["An"]+"/tuition",
		object{"policy_id": nil, "discount_percent": 100, "discount_amount": 0, "discount_reason": "Con cô giáo", "discount_until": ""})
	p.issue(monthOf(lastMonth(1)))
	assert.Empty(t, p.open())

	charge := items(p.tuition(an)["charges"])[0]
	adjust := fmt.Sprintf("/charges/%v/adjustments", charge["id"])

	p.consent(an, "DECLINED")
	p.refused(http.StatusConflict, "consent_refused", http.MethodPost, adjust, object{"amount": 50_000, "cost": 0, "reason": "Tiền sách"})
	p.consent(an, "GRANTED")
	p.post(adjust, object{"amount": 50_000, "cost": 0, "reason": "Tiền sách"})
	p.post(adjust, object{"amount": 10_000, "cost": 50_000, "reason": "Tiền sách"})
	assert.EqualValues(t, 60_000, number(p.open()[0]["owed"]))
	assert.Len(t, p.tuition(an)["statements"], 1)
	a.sound()
}

// PAY-01 as far as it goes without a phone, and REM-01.
func TestReminder(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an, _ := p.oweMonth("An")
	statement := p.open()[0]
	path := fmt.Sprintf("/statements/%v/reminder", statement["id"])

	draft := p.get(path)
	assert.Equal(t, []any{nil, "", ""}, []any{draft["account"], draft["qr_content"], draft["qr_png"]})
	assert.NotContains(t, draft["text"], "quét mã")

	p.useAccount("0011 0022 33")
	p.record(true, p.line(an["id"], statement["id"], 300_000))

	draft = p.hire("letan", "RECEPTIONIST").get(path)
	message, code := text(draft["text"]), text(draft["qr_content"])
	assert.Contains(t, message, "chu gửi anh/chị học phí của em An")
	assert.Contains(t, message, fmt.Sprintf("Học phí tháng %d/%d, lớp Lớp An: 200.000đ", lastMonth(1).Month(), lastMonth(1).Year()))
	assert.Contains(t, message, "Vietcombank, số tài khoản 0011002233\nChủ tài khoản: NGUYEN THI DAO\nNội dung: "+text(statement["ref_code"]))
	assert.True(t, strings.HasPrefix(code, "00020101021238540010A00000072701240006970436011000110022330208QRIBFTTA53037045406200000"), code)
	assert.Contains(t, code, "0812"+text(statement["ref_code"]))

	image, err := base64.StdEncoding.DecodeString(text(draft["qr_png"]))
	require.NoError(t, err)
	size, err := png.DecodeConfig(bytes.NewReader(image))
	require.NoError(t, err)
	assert.Greater(t, size.Width, 300)

	p.refused(http.StatusConflict, "tuition_changed", http.MethodPost, path, object{"amount": 500_000})
	assert.Empty(t, p.open()[0]["reminded_at"])

	status, _ := p.send(http.MethodPost, p.org+path, object{"amount": 200_000})
	assert.Equal(t, http.StatusNoContent, status)
	assert.NotEmpty(t, p.open()[0]["reminded_at"])

	p.record(true, p.line(an["id"], statement["id"], 200_000))
	p.refused(http.StatusConflict, "tuition_changed", http.MethodGet, path, nil)
}

func TestPaymentAccount(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	assert.Nil(t, p.get("/payment-account")["account"])

	an := p.student("An")
	first := p.useAccount("0011002233")["account"].(object) //nolint:forcetypeassert,errcheck // A test may panic.
	p.record(true, p.line(an["id"], nil, 100_000))

	before := batch(true, p.line(an["id"], nil, 50_000)) // Before the center told us its account.
	before["received_on"] = days(-1)
	p.must(http.StatusCreated, http.MethodPost, p.org+"/payments", before)
	p.useAccount("0011002244")
	p.record(true, p.line(an["id"], nil, 200_000)) // Perhaps with an old code: nobody knows into which account.

	var into string

	a.scan(&into, `SELECT string_agg(coalesce(payment_account_id::text, ''), ',' ORDER BY amount) FROM finance.payments`)
	assert.Equal(t, ","+text(first["id"])+",", into)

	again := p.useAccount("0011002233")["account"].(object) //nolint:forcetypeassert,errcheck // A test may panic.
	assert.Equal(t, first, again)
	assert.Equal(t, 2, a.count("payment_accounts"))

	var logged int

	a.scan(&logged, `SELECT count(*) FROM platform.audit_logs WHERE concat(before, after) LIKE '%001100%'`)
	assert.Zero(t, logged)

	account := func(bin, number, holder string) object {
		return object{"bank_bin": bin, "account_number": number, "account_holder": holder}
	}
	p.refused(http.StatusBadRequest, "invalid_request", http.MethodPut, "/payment-account", account("000000", "0011002233", "A"))
	p.refused(http.StatusBadRequest, "invalid_account_number", http.MethodPut, "/payment-account", account("970436", "12-34", "A"))
	p.refused(http.StatusBadRequest, "required", http.MethodPut, "/payment-account", account("970436", "0011002233", " "))
	p.hire("ketoan", "ACCOUNTANT").refused(http.StatusForbidden, "forbidden", http.MethodPut, "/payment-account",
		account("970436", "0011002255", "A"))
}

// Teachers see no money, and nobody sees that of another organization.
func TestWhoHandlesPayments(t *testing.T) {
	t.Parallel()

	a := start(t)
	p, other := a.center("chu"), a.center("khac")
	an, _ := p.oweMonth("An")
	statement := p.open()[0]["id"]
	line := p.line(an["id"], statement, 500_000)
	recorded := p.record(false, line)[0]

	requests := []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "/payment-account", nil},
		{http.MethodPut, "/payment-account", object{"bank_bin": "970436", "account_number": "0011", "account_holder": "A"}},
		{http.MethodGet, "/open-statements", nil},
		{http.MethodGet, "/payments", nil},
		{http.MethodPost, "/payments", batch(true, object{"student_id": an["id"], "statement_id": statement, "amount": 1, "revision": "0-0-0"})},
		{http.MethodGet, fmt.Sprintf("/statements/%v/reminder", statement), nil},
		{http.MethodPost, fmt.Sprintf("/statements/%v/reminder", statement), object{"amount": 500_000}},
		{http.MethodPost, fmt.Sprintf("/payments/%v/decision", recorded["id"]), object{"action": "CONFIRM", "reason": ""}},
		{http.MethodGet, fmt.Sprintf("/students/%v/payments", an["id"]), nil},
		{http.MethodPost, fmt.Sprintf("/students/%v/credit-use", an["id"]), object{"revision": "0-0-0"}},
	}
	teacher := p.hire("giaovien", "TEACHER")

	for at, request := range requests {
		teacher.refused(http.StatusForbidden, "forbidden", request.method, request.path, request.body)

		status, _ := other.send(request.method, p.org+request.path, request.body)
		assert.Equal(t, http.StatusNotFound, status, "%s %s from outside", request.method, request.path)

		if at >= 4 {
			other.refused(http.StatusNotFound, "not_found", request.method, request.path, request.body)
		}
	}

	assert.Empty(t, other.open())
	assert.EqualValues(t, 500_000, number(p.payments(an["id"])["owed"]))
}

// The attendance sheet says who is overdue, and only those who take payments see how much.
func TestOverdueAtAttendance(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an, class := p.oweMonth("An")
	binh := p.student("Bình")
	p.enroll(class, day(lastMonth(1)), binh)

	other := p.class("khác", nil)
	p.enroll(other, days(0), an)

	receptionist, accountant := p.hire("letan", "RECEPTIONIST"), p.hire("ketoan", "ACCOUNTANT")
	teacher, stranger := p.hire("giaovien", "TEACHER"), p.hire("nguoila", "TEACHER")

	var membership string

	a.scan(&membership, `SELECT m.id::text FROM identity.memberships m JOIN identity.users u ON u.id = m.user_id
		WHERE u.email = 'giaovien@example.test'`)
	p.must(http.StatusOK, http.MethodPatch, fmt.Sprintf("%s/classes/%v", p.org, other["id"]),
		object{"teachers": list{object{"membership_id": membership, "role": "MAIN"}}})

	session, canceled := p.lesson(other, today()), p.lesson(other, today().AddDate(0, 0, 1))
	path := "/sessions/" + session + "/attendance"
	seen := func(by *person, path string) []any {
		on := items(by.get(path)["students"])[0]

		return []any{on["full_name"], on["overdue"], on["overdue_amount"]}
	}
	fine, late, lateUnpriced := []any{"An", false, nil}, []any{"An", true, float64(500_000)}, []any{"An", true, nil}

	assert.Equal(t, fine, seen(p, path), "not due yet")
	a.exec(`UPDATE finance.receivables SET due_on = $1::date`, days(0))
	assert.Equal(t, fine, seen(p, path), "the last day to pay")
	a.exec(`UPDATE finance.receivables SET due_on = $1::date`, days(-1))

	for _, by := range []*person{p, receptionist, accountant} {
		assert.Equal(t, late, seen(by, path))
	}

	// The debt is that of another class, which the teacher does not see.
	assert.Equal(t, lateUnpriced, seen(teacher, path))
	stranger.refused(http.StatusNotFound, "not_found", http.MethodGet, path, nil)

	// It stops nobody, and saving answers with the same sheet.
	saved := teacher.post(path, object{"reason": "Sửa", "marks": list{object{"student_id": an["id"], "status": "PRESENT", "version": 0}}})
	on := items(saved["students"])[0]
	assert.Equal(t, []any{"PRESENT", true, nil}, []any{on["status"], on["overdue"], on["overdue_amount"]})

	p.cancel(canceled)
	assert.Equal(t, fine, seen(p, "/sessions/"+canceled+"/attendance"))

	// Money that waits for the accountant is not the parent's to pay again.
	statement := p.open()[0]["id"]
	part := receptionist.record(false, receptionist.line(an["id"], statement, 200_000))[0]

	assert.Equal(t, late, seen(p, path))

	rest := receptionist.record(false, receptionist.line(an["id"], statement, 300_000))[0]

	assert.Equal(t, fine, seen(p, path))
	assert.Equal(t, fine, seen(teacher, path))

	p.decide(rest, "REJECT")
	assert.Equal(t, late, seen(p, path))
	p.decide(part, "CONFIRM")
	assert.Equal(t, []any{"An", true, float64(300_000)}, seen(p, path))

	// Money for another statement, which is not due yet, leaves this one overdue.
	p.enroll(p.class("Gói", p.packages(100_000, 3)), days(0), an)
	a.exec(`UPDATE finance.receivables SET due_on = $1::date WHERE kind = 'PACKAGE'`, days(5))

	open := p.open()
	bought := open[slices.IndexFunc(open, func(of object) bool { return of["id"] != statement })]
	forBought := receptionist.record(false, receptionist.line(an["id"], bought["id"], 300_000))[0]

	assert.Equal(t, []any{"An", true, float64(300_000)}, seen(p, path))
	p.decide(forBought, "REJECT")

	more := receptionist.record(false, receptionist.line(an["id"], bought["id"], 600_000))[0]

	assert.Equal(t, fine, seen(p, path), "what is left goes to the overdue one")
	p.decide(more, "REJECT")
	assert.Equal(t, []any{"An", true, float64(300_000)}, seen(p, path))

	// Neither is what credit covers, although someone still has to use it.
	a.exec(`INSERT INTO finance.student_credit_entries (organization_id, student_id, delta, kind, source_key)
		SELECT organization_id, id, 300000, 'OPENING', 'test' FROM learning.students WHERE id = $1`, an["id"])
	assert.Equal(t, fine, seen(p, path))
}
