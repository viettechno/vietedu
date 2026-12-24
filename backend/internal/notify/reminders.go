package notify

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Reminder is what a parent is asked to pay. The center sends it by hand.
type Reminder struct {
	Center  string
	Student string // full name; the message has only the given name
	Items   []ReminderItem
	Total   int64
	DueOn   time.Time
	Overdue bool
	To      *BankAccount // nil: the center has not said where to transfer to
	RefCode string
}

// ReminderItem is one of the things to pay for.
type ReminderItem struct {
	Name   string
	Amount int64
}

// BankAccount is where parents transfer to.
type BankAccount struct {
	Bank, Number, Holder string
}

// Text is the message in Vietnamese.
func (r Reminder) Text() string {
	var text strings.Builder

	given := r.Student[strings.LastIndex(r.Student, " ")+1:]
	fmt.Fprintf(&text, "Chào anh/chị, %s gửi anh/chị học phí của em %s:\n", r.Center, given)

	for _, item := range r.Items {
		fmt.Fprintf(&text, "- %s: %s\n", item.Name, Money(item.Amount))
	}

	if len(r.Items) > 1 {
		fmt.Fprintf(&text, "Tổng cộng: %s\n", Money(r.Total))
	}

	fmt.Fprintf(&text, "Hạn đóng: %s", r.DueOn.Format("02/01/2006"))

	if r.Overdue {
		text.WriteString(" (đã quá hạn)")
	}

	if r.To != nil {
		fmt.Fprintf(&text, "\n\nAnh/chị quét mã QR kèm theo, hoặc chuyển khoản tới:\n%s, số tài khoản %s\nChủ tài khoản: %s\nNội dung: %s",
			r.To.Bank, r.To.Number, r.To.Holder, r.RefCode)
	}

	text.WriteString("\n\nNếu anh/chị đã đóng rồi thì bỏ qua tin này giúp nhé. Cảm ơn anh/chị!")

	return text.String()
}

// Money writes 800000 as 800.000đ.
func Money(amount int64) string {
	digits := strconv.FormatInt(amount, 10)

	for at := len(digits) - 3; at > 0; at -= 3 {
		digits = digits[:at] + "." + digits[at:]
	}

	return digits + "đ"
}

// LogOpened records that the user in tx opened the reminder of a statement to
// send it. Whether they did send it, nobody knows.
func LogOpened(ctx context.Context, tx pgx.Tx, orgID, statement, by uuid.UUID, amount int64) error {
	if _, err := tx.Exec(ctx, `
		INSERT INTO platform.reminder_logs (organization_id, statement_id, opened_by, amount_shown) VALUES ($1, $2, $3, $4)`,
		orgID, statement, by, amount); err != nil {
		return fmt.Errorf("log reminder: %w", err)
	}

	return nil
}

// LastOpened returns when the reminder of each statement was last opened. Those
// that never were are not in it.
func LastOpened(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, statements []uuid.UUID) (map[uuid.UUID]time.Time, error) {
	rows, err := tx.Query(ctx, `
		SELECT statement_id, max(opened_at) FROM platform.reminder_logs
		WHERE organization_id = $1 AND statement_id = ANY ($2) GROUP BY 1`, orgID, statements)
	if err != nil {
		return nil, fmt.Errorf("read reminders: %w", err)
	}

	opened := map[uuid.UUID]time.Time{}

	var (
		id uuid.UUID
		at time.Time
	)

	if _, err := pgx.ForEachRow(rows, []any{&id, &at}, func() error {
		opened[id] = at

		return nil
	}); err != nil {
		return nil, fmt.Errorf("read reminders: %w", err)
	}

	return opened, nil
}
