package finance

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/platform/audit"
)

// This file moves confirmed money between payments, charges and the credit of a
// student. Lines are only ever added. The caller holds learning.Lock.

// moneyFrom is what an allocation is paid with: a payment, or an entry that took
// the same amount off the credit of the student.
type moneyFrom struct {
	payment, credit *uuid.UUID
}

// allocation is money that went to a charge and was not taken back.
type allocation struct {
	id, charge uuid.UUID
	from       moneyFrom
	amount     int64
}

type creditEntry struct {
	student uuid.UUID
	delta   int64
	kind    string
	payment *uuid.UUID
	refund  *uuid.UUID
	charge  *uuid.UUID // with a reason: this changes what the charge costs
	reason  string
}

func insertCredit(ctx context.Context, tx pgx.Tx, member identity.Member, entry creditEntry) (uuid.UUID, error) {
	var id uuid.UUID

	if err := tx.QueryRow(ctx, `
		INSERT INTO finance.student_credit_entries (organization_id, student_id, delta, kind, payment_id, receivable_id, reason, source_key,
			created_by, refund_id, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, nullif($7, ''), 'pay:' || uuidv7(), $8, $9, clock_timestamp()) RETURNING id`,
		member.OrganizationID, entry.student, entry.delta, entry.kind, entry.payment, entry.charge, entry.reason, member.UserID, entry.refund).
		Scan(&id); err != nil {
		return id, fmt.Errorf("insert credit: %w", err)
	}

	return id, nil
}

// allocate adds a line that pays amount of a charge, or takes back the line
// called reverses, and makes the charge follow.
func allocate(
	ctx context.Context, tx pgx.Tx, member identity.Member, charge uuid.UUID, from moneyFrom, amount int64, reverses *uuid.UUID,
) error {
	if _, err := tx.Exec(ctx, `
		INSERT INTO finance.payment_allocations (organization_id, receivable_id, payment_id, credit_entry_id, amount, reverses_id, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		member.OrganizationID, charge, from.payment, from.credit, amount, reverses, member.UserID); err != nil {
		return fmt.Errorf("insert allocation: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE finance.receivables SET paid_amount = paid_amount + $3,
			status = CASE WHEN original_amount + adjusted_amount = paid_amount + $3 THEN 'PAID'
				WHEN paid_amount + $3 > 0 THEN 'PARTIALLY_PAID' ELSE 'OPEN' END
		WHERE organization_id = $1 AND id = $2`, member.OrganizationID, charge, amount); err != nil {
		return fmt.Errorf("update charge: %w", err)
	}

	return nil
}

// payCharges puts amount towards what a student owes and returns what is left of
// it.
func payCharges(
	ctx context.Context, tx pgx.Tx, member identity.Member, student uuid.UUID, statement *uuid.UUID, amount int64,
	take func(part int64) (moneyFrom, error),
) (int64, error) {
	charges, err := readCharges(ctx, tx, member.OrganizationID, chargeFilter{students: []uuid.UUID{student}, open: true})
	if err != nil {
		return amount, err
	}

	if err := orderCharges(ctx, tx, member.OrganizationID, charges, statement); err != nil {
		return amount, err
	}

	for _, c := range charges {
		part := min(amount, c.owed())
		if part <= 0 {
			continue
		}

		from, err := take(part)
		if err != nil {
			return amount, err
		}

		if err := allocate(ctx, tx, member, c.ID, from, part, nil); err != nil {
			return amount, err
		}

		amount -= part
	}

	return amount, nil
}

// orderCharges sorts charges in the order in which money for statement pays them.
// Those that it asks for come first, then others on it, and then the rest; among
// those, the earliest due.
func orderCharges(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, charges []charge, statement *uuid.UUID) error {
	rank, err := rankCharges(ctx, tx, orgID, charges, statement)
	if err != nil {
		return err
	}

	slices.SortStableFunc(charges, func(a, b charge) int {
		return cmp.Or(cmp.Compare(rank[a.ID], rank[b.ID]), cmp.Compare(a.dueOn, b.dueOn))
	})

	return nil
}

// rankCharges tells which charges the money of a statement goes to first.
func rankCharges(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, charges []charge, statement *uuid.UUID) (map[uuid.UUID]int, error) {
	rank := map[uuid.UUID]int{}
	if statement == nil {
		return rank, nil
	}

	asked, err := readAskedOn(ctx, tx, orgID, charges)
	if err != nil {
		return nil, err
	}

	rows, err := tx.Query(ctx, `SELECT receivable_id FROM finance.statement_items WHERE organization_id = $1 AND statement_id = $2`,
		orgID, *statement)
	if err != nil {
		return nil, fmt.Errorf("read statement: %w", err)
	}

	on, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, fmt.Errorf("read statement: %w", err)
	}

	for _, c := range charges {
		switch {
		case asked[c.ID].statement == *statement:
			rank[c.ID] = 0
		case slices.Contains(on, c.ID):
			rank[c.ID] = 1
		default:
			rank[c.ID] = 2
		}
	}

	return rank, nil
}

// useCredit pays what a student owes with their credit, as far as it goes.
func useCredit(ctx context.Context, tx pgx.Tx, member identity.Member, student uuid.UUID, credit int64) error {
	rest, err := payCharges(ctx, tx, member, student, nil, credit, func(part int64) (moneyFrom, error) {
		id, err := insertCredit(ctx, tx, member, creditEntry{student: student, delta: -part, kind: "APPLIED"})

		return moneyFrom{credit: &id}, err
	})
	if err != nil {
		return err
	}

	return audit.Record(ctx, tx, audit.Entry{
		Action: "credit.use", EntityType: "student", EntityID: student, After: map[string]int64{fieldAmount: credit - rest},
	})
}

// reverse takes back a confirmed payment, and whatever it led to: what it paid
// is owed again (PAY-07), and credit that came from it is gone, also if that has
// paid for something else since. What was handed back to the parent is not taken
// back with it: that refund has to be undone first.
func (p payment) reverse(ctx context.Context, tx pgx.Tx, member identity.Member, reason string) error {
	if err := p.close(ctx, tx, member, statusReversed, reason); err != nil {
		return err
	}

	paid, err := readAllocations(ctx, tx, member.OrganizationID, `a.payment_id = $2`, p.ID)
	if err != nil {
		return err
	}

	for _, one := range paid {
		if err := one.takeBack(ctx, tx, member, reason); err != nil {
			return err
		}
	}

	var overpaid int64
	if err := tx.QueryRow(ctx, `
		SELECT coalesce(sum(delta), 0)::bigint FROM finance.student_credit_entries WHERE organization_id = $1 AND payment_id = $2`,
		member.OrganizationID, p.ID).Scan(&overpaid); err != nil {
		return fmt.Errorf("read overpayment: %w", err)
	}

	if overpaid > 0 {
		if _, err := insertCredit(ctx, tx, member, creditEntry{
			student: p.studentID, delta: -overpaid, kind: creditReverse, payment: &p.ID,
		}); err != nil {
			return err
		}
	}

	if err := coverCredit(ctx, tx, member, p.studentID, reason); err != nil {
		return err
	}

	credit, err := readCredit(ctx, tx, member.OrganizationID, p.studentID)
	if err != nil {
		return err
	}

	if credit < 0 {
		return errRefunded // The parent has the rest of this money.
	}

	return nil
}

const creditReverse = "REVERSE"

// coverCredit takes back what credit paid for, the latest first, until there is
// no more spent than there was. A line is taken back as a whole; what is left of
// the credit then pays the same charge again.
func coverCredit(ctx context.Context, tx pgx.Tx, member identity.Member, student uuid.UUID, reason string) error {
	spent, err := readAllocations(ctx, tx, member.OrganizationID,
		`a.credit_entry_id IN (SELECT id FROM finance.student_credit_entries WHERE organization_id = $1 AND student_id = $2)`, student)
	if err != nil {
		return err
	}

	for _, one := range spent {
		credit, err := readCredit(ctx, tx, member.OrganizationID, student)
		if err != nil || credit >= 0 {
			return err
		}

		if _, err := insertCredit(ctx, tx, member, creditEntry{student: student, delta: one.amount, kind: creditReverse}); err != nil {
			return err
		}

		if err := one.takeBack(ctx, tx, member, reason); err != nil {
			return err
		}

		if err := payAgain(ctx, tx, member, student, one.charge); err != nil {
			return err
		}
	}

	return nil
}

// payAgain pays a charge with the credit that is left, if any.
func payAgain(ctx context.Context, tx pgx.Tx, member identity.Member, student, id uuid.UUID) error {
	credit, err := readCredit(ctx, tx, member.OrganizationID, student)
	if err != nil {
		return err
	}

	charges, err := readCharges(ctx, tx, member.OrganizationID, chargeFilter{id: &id})
	if err != nil {
		return err
	}

	part := min(credit, charges[0].owed())
	if part <= 0 {
		return nil
	}

	entry, err := insertCredit(ctx, tx, member, creditEntry{student: student, delta: -part, kind: "APPLIED"})
	if err != nil {
		return err
	}

	return allocate(ctx, tx, member, id, moneyFrom{credit: &entry}, part, nil)
}

func readCredit(ctx context.Context, tx pgx.Tx, orgID, student uuid.UUID) (int64, error) {
	var credit int64
	if err := tx.QueryRow(ctx, `
		SELECT coalesce(sum(delta), 0)::bigint FROM finance.student_credit_entries WHERE organization_id = $1 AND student_id = $2`,
		orgID, student).Scan(&credit); err != nil {
		return 0, fmt.Errorf("read credit: %w", err)
	}

	return credit, nil
}

// readAllocations lists the lines that were not taken back, the latest first.
func readAllocations(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, condition string, of uuid.UUID) ([]allocation, error) {
	rows, err := tx.Query(ctx, `
		SELECT a.id, a.receivable_id, a.payment_id, a.credit_entry_id, a.amount FROM finance.payment_allocations a
		WHERE a.organization_id = $1 AND a.amount > 0 AND `+condition+` AND NOT EXISTS (
			SELECT FROM finance.payment_allocations r WHERE r.organization_id = a.organization_id AND r.reverses_id = a.id)
		ORDER BY a.id DESC`, orgID, of)
	if err != nil {
		return nil, fmt.Errorf("read allocations: %w", err)
	}

	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (allocation, error) {
		var one allocation

		return one, row.Scan(&one.id, &one.charge, &one.from.payment, &one.from.credit, &one.amount)
	})
	if err != nil {
		return nil, fmt.Errorf("read allocations: %w", err)
	}

	return found, nil
}

// takeBack makes a charge owed again. Part of what was paid may have become
// credit since, because the charge got cheaper: without the money there is no
// such credit, so the charge gets cheaper by a line of its own instead.
func (a allocation) takeBack(ctx context.Context, tx pgx.Tx, member identity.Member, reason string) error {
	if err := allocate(ctx, tx, member, a.charge, a.from, -a.amount, &a.id); err != nil {
		return err
	}

	charges, err := readCharges(ctx, tx, member.OrganizationID, chargeFilter{id: &a.charge})
	if err != nil {
		return err
	}

	c := charges[0]

	unpaid := c.credited - c.paid
	if unpaid <= 0 {
		return nil
	}

	if _, err := insertCredit(ctx, tx, member, creditEntry{
		student: c.studentID, delta: -unpaid, kind: creditReverse, charge: &c.ID, reason: reason,
	}); err != nil {
		return err
	}

	return c.lower(ctx, tx, member, unpaid, reason)
}

// lower takes amount off what is owed for c.
func (c *charge) lower(ctx context.Context, tx pgx.Tx, member identity.Member, amount int64, reason string) error {
	if _, err := tx.Exec(ctx, `
		INSERT INTO finance.adjustments (organization_id, receivable_id, amount, reason, source_key, approved_by, created_at)
		VALUES ($1, $2, $3, $4, 'adjust:' || uuidv7(), $5, clock_timestamp())`,
		member.OrganizationID, c.ID, -amount, reason, member.UserID); err != nil {
		return fmt.Errorf("insert adjustment: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE finance.receivables SET adjusted_amount = adjusted_amount - $3,
			status = CASE WHEN original_amount + adjusted_amount - $3 = paid_amount THEN 'PAID'
				WHEN paid_amount > 0 THEN 'PARTIALLY_PAID' ELSE 'OPEN' END
		WHERE organization_id = $1 AND id = $2`, member.OrganizationID, c.ID, amount); err != nil {
		return fmt.Errorf("update charge: %w", err)
	}

	return nil
}
