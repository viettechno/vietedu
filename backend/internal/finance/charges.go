package finance

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/learning"
	"github.com/viettechno/vietedu/backend/internal/platform/audit"
)

const entityCharge = "receivable"

// charge is a receivable. What it costs changes only by adding lines.
type charge struct {
	ID           uuid.UUID
	studentID    uuid.UUID
	enrollmentID uuid.UUID // uuid.Nil for an opening debt
	packageID    *uuid.UUID
	kind         string // a method, or methodOpening
	month        string // 2027-01, or ""
	calculation  Calculation
	dueOn        string

	original     int64
	adjusted     int64
	recalculated int64
	agreed       int64  // what someone added to the price, or took off it, when they last did
	declined     *int64 // a recalculated amount that someone chose not to charge
	settled      bool   // what was not used of a course has been given back
	credited     int64  // paid, then moved to the credit of the student
	paid         int64
}

// cost is what the student pays for it in the end.
func (c charge) cost() int64 { return c.original + c.adjusted - c.credited }

// owed is what is still to be paid.
func (c charge) owed() int64 { return c.original + c.adjusted - c.paid }

// price is the amount as computed or agreed, before anything was given back.
func (c charge) price() int64 { return c.original + c.recalculated }

// chargeFilter selects charges. Fields that are not set select all.
type chargeFilter struct {
	id          *uuid.UUID
	students    []uuid.UUID
	enrollments []uuid.UUID
	kind        string
	from        time.Time // months from here on, with kind MONTHLY
	open        bool      // only those with something still to be paid
}

// readCharges lists charges from the oldest to the latest.
func readCharges(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, filter chargeFilter) ([]charge, error) {
	rows, err := tx.Query(ctx, `
		SELECT r.id, r.student_id, coalesce(r.enrollment_id, $8), r.package_id, r.kind, coalesce(to_char(p.month, 'YYYY-MM'), ''), r.calculation,
			to_char(r.due_on, 'YYYY-MM-DD'), r.original_amount, r.adjusted_amount, r.recalculated_by, r.agreed_amount, r.declined_amount, r.settled_at IS NOT NULL,
			(SELECT coalesce(sum(delta), 0)::bigint FROM finance.student_credit_entries c
				WHERE c.organization_id = r.organization_id AND c.receivable_id = r.id), r.paid_amount
		FROM finance.receivables r
		LEFT JOIN finance.billing_periods p ON p.organization_id = r.organization_id AND p.id = r.period_id
		WHERE r.organization_id = $1 AND ($2::uuid IS NULL OR r.id = $2)
		  AND ($3::uuid[] IS NULL OR r.student_id = ANY ($3)) AND ($4::uuid[] IS NULL OR r.enrollment_id = ANY ($4))
		  AND ($5 = '' OR r.kind = $5) AND ($5 <> 'MONTHLY' OR p.month >= $6)
		  AND (NOT $7 OR r.status IN ('OPEN', 'PARTIALLY_PAID'))
		ORDER BY r.created_at, r.due_on, r.id`,
		orgID, filter.id, filter.students, filter.enrollments, filter.kind, filter.from, filter.open, uuid.Nil)
	if err != nil {
		return nil, fmt.Errorf("read charges: %w", err)
	}

	charges, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (charge, error) {
		var c charge

		return c, row.Scan(&c.ID, &c.studentID, &c.enrollmentID, &c.packageID, &c.kind, &c.month, &c.calculation, &c.dueOn,
			&c.original, &c.adjusted, &c.recalculated, &c.agreed, &c.declined, &c.settled, &c.credited, &c.paid)
	})
	if err != nil {
		return nil, fmt.Errorf("read charges: %w", err)
	}

	return charges, nil
}

// newCharge is a charge to issue.
type newCharge struct {
	enrollment  learning.EnrollmentTuition
	version     uuid.UUID
	calculation Calculation
	sourceKey   string // the database refuses a second charge for the same thing
	dueOn       time.Time
	period      *uuid.UUID
	packageID   *uuid.UUID
}

func insertCharge(ctx context.Context, tx pgx.Tx, member identity.Member, c newCharge) (uuid.UUID, error) {
	var id uuid.UUID

	if err := tx.QueryRow(ctx, `
		INSERT INTO finance.receivables (organization_id, branch_id, student_id, enrollment_id, period_id, package_id, policy_version_id,
			kind, source_key, original_amount, calculation, due_on, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, CASE WHEN $10::bigint = 0 THEN 'PAID' ELSE 'OPEN' END) RETURNING id`,
		member.OrganizationID, c.enrollment.BranchID, c.enrollment.ID, c.enrollment.EnrollmentID, c.period, c.packageID, c.version,
		c.calculation.Method, c.sourceKey, c.calculation.Amount, c.calculation, c.dueOn).Scan(&id); err != nil {
		return id, fmt.Errorf("insert charge: %w", err)
	}

	return id, audit.Record(ctx, tx, audit.Entry{
		Action: "tuition.charge", EntityType: entityCharge, EntityID: id,
		After: map[string]any{"enrollment_id": c.enrollment.EnrollmentID, "calculation": c.calculation},
	})
}

// statementItem is a charge on a statement, with what is owed for it that day.
type statementItem struct {
	charge uuid.UUID
	amount int64
}

type statement struct {
	branch, student uuid.UUID
	period          *uuid.UUID
	issueKey        string // the database refuses to issue the same one twice
	dueOn           time.Time
	items           []statementItem
}

// insertStatement issues a statement, unless nothing on it has to be paid.
func insertStatement(ctx context.Context, tx pgx.Tx, member identity.Member, of statement) error {
	if !slices.ContainsFunc(of.items, func(item statementItem) bool { return item.amount > 0 }) {
		return nil
	}

	charges, amounts := make([]uuid.UUID, len(of.items)), make([]int64, len(of.items))
	for i, item := range of.items {
		charges[i], amounts[i] = item.charge, item.amount
	}

	if _, err := tx.Exec(ctx, `
		WITH issued AS (
			INSERT INTO finance.tuition_statements (organization_id, branch_id, student_id, period_id, ref_code, issue_key, issued_by, due_on)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id)
		INSERT INTO finance.statement_items (organization_id, statement_id, receivable_id, amount_at_issue)
		SELECT $1, issued.id, i.charge, i.amount FROM issued, unnest($9::uuid[], $10::bigint[]) i(charge, amount)`,
		member.OrganizationID, of.branch, of.student, of.period, newRefCode(), of.issueKey, member.UserID, of.dueOn,
		charges, amounts); err != nil {
		return fmt.Errorf("insert statement: %w", err)
	}

	return nil
}

// ensureStatement gives a charge that was free, and no longer is, the statement
// it did not need before. Without one, nobody could be asked to pay it.
func (c *charge) ensureStatement(ctx context.Context, tx pgx.Tx, member identity.Member) error {
	if c.owed() <= 0 {
		return nil
	}

	of := statement{student: c.studentID, issueKey: "charge:" + c.ID.String(), items: []statementItem{{c.ID, c.owed()}}}

	err := tx.QueryRow(ctx, `
		SELECT branch_id, period_id, due_on FROM finance.receivables r WHERE organization_id = $1 AND id = $2 AND NOT EXISTS (
			SELECT FROM finance.statement_items i WHERE i.organization_id = r.organization_id AND i.receivable_id = r.id)`,
		member.OrganizationID, c.ID).Scan(&of.branch, &of.period, &of.dueOn)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("find statement of charge: %w", err)
	}

	names, err := learning.StudentNames(ctx, tx, member.OrganizationID, []uuid.UUID{c.studentID})
	if err != nil {
		return err
	}

	if names[0].Refused() {
		return errConsentRefused // No new statements (CON-04).
	}

	return insertStatement(ctx, tx, member, of)
}

// newRefCode returns the code a parent sends with a transfer. It is unique among
// all organizations, which row-level security keeps from being checked here: of
// 32^10 codes, two are never drawn alike in practice, and the database refuses
// it if they are. The letters cannot be taken for digits.
func newRefCode() string {
	const letters = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

	code := make([]byte, 10)
	_, _ = rand.Read(code) // It never fails.

	for i, value := range code {
		code[i] = letters[int(value)%len(letters)]
	}

	return "VC" + string(code)
}

// change is a correction of what a charge costs.
type change struct {
	by int64
	// reprices is set when by also changes the price, and not only gives back
	// a part that was not used.
	reprices int64
	reason   string
	credit   string // the kind of the credit entry, if one is needed
}

const (
	creditLeftover   = "PACKAGE_LEFTOVER"
	creditAdjustment = "ADJUSTMENT"
)

func (c *charge) insertAdjustment(ctx context.Context, tx pgx.Tx, member identity.Member, amount int64, reason string) error {
	if amount == 0 {
		return nil
	}

	if amount > 0 {
		if err := refuseErased(ctx, tx, member.OrganizationID, c.studentID); err != nil {
			return err
		}
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO finance.adjustments (organization_id, receivable_id, amount, reason, source_key, approved_by, created_at)
		VALUES ($1, $2, $3, $4, 'adjust:' || uuidv7(), $5, clock_timestamp())`,
		member.OrganizationID, c.ID, amount, reason, member.UserID); err != nil {
		return fmt.Errorf("insert adjustment: %w", err)
	}

	return nil
}

// apply corrects c, in the database and in memory. What is taken off beyond what
// is still owed was paid, and goes to the credit of the student: the payment and
// what it paid for stay as they were.
func (c *charge) apply(ctx context.Context, tx pgx.Tx, member identity.Member, correction change) error {
	adjustment, credit := correction.by, int64(0)
	if correction.by < 0 {
		adjustment, credit = giveBack(-correction.by, c.owed(), c.cost())
		adjustment = -adjustment
	}

	if adjustment == 0 && credit == 0 && correction.reprices == 0 {
		return nil
	}

	if err := c.insertAdjustment(ctx, tx, member, adjustment, correction.reason); err != nil {
		return err
	}

	if credit != 0 {
		if _, err := tx.Exec(ctx, `
			INSERT INTO finance.student_credit_entries (organization_id, student_id, receivable_id, delta, kind, reason, source_key,
				created_by, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, 'adjust:' || uuidv7(), $7, clock_timestamp())`,
			member.OrganizationID, c.studentID, c.ID, credit, correction.credit, correction.reason, member.UserID); err != nil {
			return fmt.Errorf("insert credit: %w", err)
		}
	}

	c.adjusted += adjustment
	c.credited += credit
	c.recalculated += correction.reprices

	// A new price keeps what was agreed, also if that was more than it for a while.
	if correction.reprices == 0 {
		c.agreed = c.cost() - c.price()
	}

	if _, err := tx.Exec(ctx, `
		UPDATE finance.receivables SET adjusted_amount = adjusted_amount + $3, recalculated_by = recalculated_by + $4, agreed_amount = $5,
			status = CASE WHEN original_amount + adjusted_amount + $3 = paid_amount THEN 'PAID'
				WHEN paid_amount > 0 THEN 'PARTIALLY_PAID' ELSE 'OPEN' END
		WHERE organization_id = $1 AND id = $2`, member.OrganizationID, c.ID, adjustment, correction.reprices, c.agreed); err != nil {
		return fmt.Errorf("update charge: %w", err)
	}

	if err := c.ensureStatement(ctx, tx, member); err != nil {
		return err
	}

	return audit.Record(ctx, tx, audit.Entry{
		Action: "tuition.adjust", EntityType: entityCharge, EntityID: c.ID,
		After: map[string]int64{"adjusted": adjustment, "credited": credit, "repriced": correction.reprices},
	})
}
