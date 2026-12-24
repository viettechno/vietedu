package vietqr_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/viettechno/vietedu/backend/internal/platform/vietqr"
)

// The codes are examples of the npm package vietnam-qr-pay, which banking apps read.
func TestContent(t *testing.T) {
	t.Parallel()

	transfer := vietqr.Transfer{BankBIN: "970416", Account: "257678859", Amount: 10000, Message: "Chuyen tien"}
	assert.Equal(t, "00020101021238530010A0000007270123000697041601092576788590208QRIBFTTA"+
		"5303704540510000"+"5802VN62150811Chuyen tien630453E6", transfer.Content())

	transfer.Amount, transfer.Message = 999999, "Cam on nhe"
	assert.Equal(t, "00020101021238530010A0000007270123000697041601092576788590208QRIBFTTA"+
		"530370454069999995802VN62140810Cam on nhe6304E786", transfer.Content())
}

func TestBanks(t *testing.T) {
	t.Parallel()

	seen := map[string]bool{}

	for _, bank := range vietqr.Banks() {
		assert.Regexp(t, `^[0-9]{6}$`, bank.BIN)
		assert.False(t, seen[bank.BIN], bank.BIN)
		assert.Equal(t, bank.Name, vietqr.BankName(bank.BIN))

		seen[bank.BIN] = true
	}

	assert.Empty(t, vietqr.BankName("000000"))
}
