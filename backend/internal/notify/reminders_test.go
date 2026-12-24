package notify_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/viettechno/vietedu/backend/internal/notify"
)

func TestReminderText(t *testing.T) {
	t.Parallel()

	reminder := notify.Reminder{
		Center: "Trung tâm Hoa Mai", Student: "Nguyễn Văn An", Total: 2_000_000,
		Items:   []notify.ReminderItem{{"Học phí tháng 12/2026, lớp Toán 6A", 800_000}, {"Gói 12 buổi, lớp Anh 6", 1_200_000}},
		DueOn:   time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
		To:      &notify.BankAccount{Bank: "Vietcombank", Number: "0123456789", Holder: "NGUYEN THI HOA"},
		RefCode: "VCABCDEFGH23",
	}
	assert.Equal(t, `Chào anh/chị, Trung tâm Hoa Mai gửi anh/chị học phí của em An:
- Học phí tháng 12/2026, lớp Toán 6A: 800.000đ
- Gói 12 buổi, lớp Anh 6: 1.200.000đ
Tổng cộng: 2.000.000đ
Hạn đóng: 31/12/2026

Anh/chị quét mã QR kèm theo, hoặc chuyển khoản tới:
Vietcombank, số tài khoản 0123456789
Chủ tài khoản: NGUYEN THI HOA
Nội dung: VCABCDEFGH23

Nếu anh/chị đã đóng rồi thì bỏ qua tin này giúp nhé. Cảm ơn anh/chị!`, reminder.Text())

	reminder.Items, reminder.To, reminder.Overdue, reminder.Student = reminder.Items[:1], nil, true, "An"
	assert.Equal(t, `Chào anh/chị, Trung tâm Hoa Mai gửi anh/chị học phí của em An:
- Học phí tháng 12/2026, lớp Toán 6A: 800.000đ
Hạn đóng: 31/12/2026 (đã quá hạn)

Nếu anh/chị đã đóng rồi thì bỏ qua tin này giúp nhé. Cảm ơn anh/chị!`, reminder.Text())
}

func TestMoney(t *testing.T) {
	t.Parallel()

	for amount, want := range map[int64]string{0: "0đ", 999: "999đ", 1000: "1.000đ", 1_234_567: "1.234.567đ", 100_000: "100.000đ"} {
		assert.Equal(t, want, notify.Money(amount))
	}
}
