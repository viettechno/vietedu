package scenarios_test

import (
	"encoding/base64"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func decisionOf(payment object) string { return "/payments/" + payment.text("id") + "/decision" }

func (a *actor) useAccount(number string) {
	a.t.Helper()
	a.put("/payment-account", object{"bank_bin": "970436", "account_number": number, "account_holder": "Nguyễn Thị Đào"})
}

// Scenario: E2E-PAY-001.
func TestRecordedMoneyWaitsForConfirmation(t *testing.T) {
	t.Parallel()

	a := center(t)
	an := a.owing("An")
	parent, receptionist := a.parentOf(an), a.hire("Lễ tân", "RECEPTIONIST")
	pending := receptionist.create("/payments", a.receiving(false, an, a.statement(an)["id"], 500_000)).items("payments")[0]

	assert.Equal(t, []string{"PENDING", "Lễ tân"}, []string{pending.text("status"), pending.text("recorded_by")})
	assert.Equal(t, []int{500_000, 500_000}, a.statement(an).numbers("owed", "pending"))
	assert.Equal(t, []int{500_000, 500_000}, parent.get(parent.child(an)+"/tuition").numbers("owed", "pending"))
	receptionist.refused(http.StatusForbidden, forbidden, http.MethodPost, decisionOf(pending), object{"action": "CONFIRM", "reason": ""})

	a.decide(pending, "CONFIRM")
	assert.Zero(t, a.payments(an).number("owed"))
	assert.Zero(t, parent.get(parent.child(an)+"/tuition").number("owed"))
}

// Scenario: E2E-PAY-002.
func TestSeveralPaymentsAreAllOrNothing(t *testing.T) {
	t.Parallel()

	a := center(t)
	an, binh := a.owing("An"), a.owing("Bình")
	body := a.receiving(true, an, a.statement(an)["id"], 500_000)
	good := body.items("payments")[0]
	stale := object{"student_id": binh["id"], "statement_id": nil, "amount": 1, "revision": "x"}

	body["payments"] = list{good, stale}
	a.refused(http.StatusConflict, tuitionMoved, http.MethodPost, "/payments", body)
	assert.Empty(t, a.get("/payments").items("payments"))
	assert.Equal(t, 500_000, a.payments(an).number("owed"))

	body["payments"] = list{good, a.receiving(true, binh, a.statement(binh)["id"], 500_000).items("payments")[0]}
	assert.Len(t, a.create("/payments", body).items("payments"), 2)
	assert.Empty(t, a.get("/open-statements").items("statements"))
}

// Scenario: E2E-PAY-003.
func TestConfirmingTwiceCountsOnce(t *testing.T) {
	t.Parallel()

	a := center(t)
	an := a.owing("An")
	pending := a.receive(false, an, 500_000)
	assert.Equal(t, map[int]int{http.StatusOK: 1, http.StatusConflict: 4},
		a.together(http.MethodPost, decisionOf(pending), object{"action": "CONFIRM", "reason": ""}))
	assert.Equal(t, []int{0, 0}, a.payments(an).numbers("owed", "credit"))

	binh := a.owing("Bình")
	assert.Equal(t, map[int]int{http.StatusCreated: 1, http.StatusConflict: 4},
		a.together(http.MethodPost, "/payments", a.receiving(true, binh, a.statement(binh)["id"], 500_000)))
	assert.Equal(t, []int{0, 0}, a.payments(binh).numbers("owed", "credit"))
}

// Scenario: E2E-PAY-004.
func TestPayTooMuch(t *testing.T) {
	t.Parallel()

	a := center(t)
	an := a.owing("An")
	a.receive(true, an, 600_000)
	assert.Equal(t, []int{0, 100_000}, a.payments(an).numbers("owed", "credit"))
	assert.Zero(t, a.tuition(an).items("statements")[0].number("owed"))
	assert.Nil(t, a.statement(an))
}

// Scenario: E2E-PAY-005.
func TestPayInParts(t *testing.T) {
	t.Parallel()

	a := center(t)
	an := a.owing("An")
	a.receive(true, an, 300_000)
	assert.Equal(t, []int{200_000, 0}, a.payments(an).numbers("owed", "credit"))
	assert.Equal(t, 200_000, a.statement(an).number("owed"))
	assert.Equal(t, []int{500_000, 300_000, 200_000}, a.tuition(an).items("charges")[0].numbers("cost", "paid", "owed"))

	a.receive(true, an, 200_000)
	assert.Nil(t, a.statement(an))
}

// Scenario: E2E-PAY-006.
func TestReverseAPayment(t *testing.T) {
	t.Parallel()

	a := center(t)
	an := a.owing("An")
	paid := a.receive(true, an, 600_000)
	a.refused(http.StatusBadRequest, required, http.MethodPost, decisionOf(paid), object{"action": "REVERSE", "reason": " "})

	reversed := a.decide(paid, "REVERSE")
	assert.Equal(t, []string{"REVERSED", "Cô Chủ", "Nhầm"},
		[]string{reversed.text("status"), reversed.text("closed_by"), reversed.text("closed_reason")})
	assert.Equal(t, []int{500_000, 0}, a.payments(an).numbers("owed", "credit"))
	assert.Len(t, a.payments(an).items("payments"), 1, "it stays in the history")
	a.refused(http.StatusConflict, tuitionMoved, http.MethodPost, decisionOf(paid), object{"action": "REVERSE", "reason": "Nhầm"})
}

// Scenario: E2E-PAY-007.
func TestReminderHasWhatIsStillOwed(t *testing.T) {
	t.Parallel()

	a := center(t)
	an := a.owing("An")
	path := "/statements/" + a.statement(an).text("id") + "/reminder"
	assert.Empty(t, a.get(path).text("qr_content"), "no account, no QR")

	a.useAccount("0011 0022 33")
	a.receive(true, an, 300_000)

	draft, code := a.get(path), a.statement(an).text("ref_code")
	for _, part := range []string{"em An", "200.000đ", "Vietcombank", "0011002233", "NGUYEN THI DAO", code} {
		assert.Contains(t, draft.text("text"), part)
	}

	assert.NotContains(t, draft.text("text"), "500.000")

	// Field 54 of the EMV code is the amount, field 62-08 the reference.
	qr := draft.text("qr_content")
	assert.Contains(t, qr, "5406200000")
	assert.Contains(t, qr, "0812"+code)
	assert.Contains(t, qr, "0010A000000727")

	image, err := base64.StdEncoding.DecodeString(draft.text("qr_png"))
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(string(image), "\x89PNG"))

	a.refused(http.StatusConflict, tuitionMoved, http.MethodPost, path, object{"amount": 500_000})
	a.done(http.MethodPost, path, object{"amount": 200_000})
	assert.NotEmpty(t, a.statement(an).text("reminded_at"))
}

// Scenario: E2E-PAY-008.
func TestUseCreditForTheNextMonth(t *testing.T) {
	t.Parallel()

	a := center(t)
	an := a.owing("An")
	a.receive(true, an, 900_000)

	class := a.get("/classes").items("classes")[0]
	a.create("/classes/"+class.text("id")+"/sessions", timeOf(days(0), "08:00"))
	a.issue(today())
	assert.Equal(t, []int{500_000, 400_000}, a.payments(an).numbers("owed", "credit"), "never used by itself")

	seen := object{"revision": a.payments(an)["revision"]}
	assert.Equal(t, map[int]int{http.StatusOK: 1, http.StatusConflict: 4},
		a.together(http.MethodPost, "/students/"+an.text("id")+"/credit-use", seen))
	assert.Equal(t, []int{100_000, 0}, a.payments(an).numbers("owed", "credit"))
}

// Scenario: E2E-PAY-009.
func TestRefundCredit(t *testing.T) {
	t.Parallel()

	a := center(t)
	an := a.owing("An")
	paid := a.receive(true, an, 900_000)
	path := "/students/" + an.text("id") + "/refunds"
	refund := func(amount int) object {
		return object{"amount": amount, "method": "CASH", "refunded_on": days(0), "reason": "Em nghỉ học", "revision": a.payments(an)["revision"]}
	}

	a.refused(http.StatusBadRequest, "invalid_amount", http.MethodPost, path, refund(400_001))
	assert.Equal(t, map[int]int{http.StatusOK: 1, http.StatusConflict: 4}, a.together(http.MethodPost, path, refund(300_000)))
	assert.Equal(t, 100_000, a.payments(an).number("credit"))
	a.refused(http.StatusConflict, "credit_refunded", http.MethodPost, decisionOf(paid), object{"action": "REVERSE", "reason": "Nhầm"})

	made := a.payments(an).items("refunds")[0]
	a.post("/refunds/"+made.text("id")+"/reversal", object{"reason": "Chưa trả"})
	assert.Equal(t, 400_000, a.payments(an).number("credit"))
	assert.Equal(t, true, a.payments(an).items("refunds")[0]["reversed"])
	a.hire("Quản trị", "ADMIN").refused(http.StatusForbidden, forbidden, http.MethodPost, path, refund(1))
}

// Scenario: E2E-PAY-010.
func TestDebtsAddUp(t *testing.T) {
	t.Parallel()

	a := center(t)
	an, binh := a.owing("An"), a.owing("Bình")
	a.owing("Chi")
	a.receive(true, an, 200_000)
	a.receive(true, binh, 650_000)
	a.receive(false, binh, 1000)

	debts, sum := a.get("/debts"), 0
	for _, statement := range a.get("/open-statements").items("statements") {
		sum += statement.number("owed")
	}

	perStudent := 0
	for _, student := range debts.items("students") {
		perStudent += student.number("owed")
	}

	assert.Equal(t, []int{800_000, 150_000}, debts.numbers("owed", "credit"))
	assert.Equal(t, []int{800_000, 800_000}, []int{sum, perStudent})
	assert.Contains(t, strings.Join(valuesOf(a.sheets("/exports/finance")), " "), "300000")
}

func valuesOf(sheets map[string]string) []string {
	found := []string{}
	for _, text := range sheets {
		found = append(found, text)
	}

	return found
}

// Scenario: E2E-PAY-011.
func TestOnlyTheOwnerSetsTheAccount(t *testing.T) {
	t.Parallel()

	a := center(t)
	assert.Nil(t, a.get("/payment-account")["account"])
	a.useAccount("0011 0022 33")
	assert.Equal(t, "0011002233", a.get("/payment-account").obj("account").text("account_number"))

	account := object{"bank_bin": "970436", "account_number": "9999999999", "account_holder": "Kẻ gian"}
	for _, role := range []string{"ADMIN", "ACCOUNTANT"} {
		a.hire(role, role).refused(http.StatusForbidden, forbidden, http.MethodPut, "/payment-account", account)
	}

	account["account_number"] = "12-34"
	a.refused(http.StatusBadRequest, "invalid_account_number", http.MethodPut, "/payment-account", account)
	assert.Equal(t, "0011002233", a.get("/payment-account").obj("account").text("account_number"))
}

// Scenario: E2E-PAY-012.
func TestTakeBackAMistakeBeforeConfirmation(t *testing.T) {
	t.Parallel()

	a := center(t)
	an := a.owing("An")
	receptionist := a.hire("Lễ tân", "RECEPTIONIST")
	recorded := receptionist.create("/payments", a.receiving(false, an, a.statement(an)["id"], 500_000)).items("payments")[0]
	a.hire("Quản trị", "ADMIN").refused(http.StatusForbidden, forbidden, http.MethodPost, decisionOf(recorded),
		object{"action": "REJECT", "reason": "Nhầm"})
	assert.Equal(t, "REJECTED", receptionist.decide(recorded, "REJECT").text("status"))
	assert.Equal(t, []int{500_000, 0}, a.statement(an).numbers("owed", "pending"))
}
