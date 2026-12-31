package finance

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/learning"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
)

// These are what VietClass's own staff see of the tuition of an organization
// during a support access. The transaction is one of db.InStaff, whose login
// reads neither classes, bank accounts nor names of the center's staff. The types
// name every field on purpose, so that nothing gets here by accident.

// SupportDebt is what one student owes, as support staff see it.
type SupportDebt struct {
	learning.SupportStudent

	Owed    int64  `json:"owed"`
	Overdue int64  `json:"overdue"`
	Credit  int64  `json:"credit"`
	DueOn   string `json:"due_on"`
}

// SupportAdjustment is a change of what a charge costs.
type SupportAdjustment struct {
	Amount int64     `json:"amount"`
	Reason string    `json:"reason"`
	At     time.Time `json:"at"`
}

// SupportCharge is one charge and where its amount comes from.
type SupportCharge struct {
	ID          uuid.UUID           `json:"id"`
	Month       string              `json:"month"`
	Calculation Calculation         `json:"calculation"`
	Original    int64               `json:"original"`
	Cost        int64               `json:"cost"`
	Paid        int64               `json:"paid"`
	Owed        int64               `json:"owed"`
	DueOn       string              `json:"due_on"`
	Overdue     bool                `json:"overdue"`
	Adjustments []SupportAdjustment `json:"adjustments"`
	// SessionsLeft is set for a package: what is left of all packages of its enrollment.
	SessionsLeft *int64 `json:"sessions_left"`
}

// SupportStatement is a statement that was issued.
type SupportStatement struct {
	ID       uuid.UUID `json:"id"`
	RefCode  string    `json:"ref_code"`
	IssuedOn string    `json:"issued_on"`
	DueOn    string    `json:"due_on"`
	Amount   int64     `json:"amount"`
	Owed     int64     `json:"owed"`
}

// SupportPayment is money that the center recorded.
type SupportPayment struct {
	ID           uuid.UUID `json:"id"`
	Amount       int64     `json:"amount"`
	Method       string    `json:"method"`
	Status       string    `json:"status"`
	ReceivedOn   string    `json:"received_on"`
	RefCode      string    `json:"ref_code"`
	RecordedAt   time.Time `json:"recorded_at"`
	ClosedReason string    `json:"closed_reason"`
}

// SupportTuition is everything support staff see of one student's tuition.
type SupportTuition struct {
	SupportDebt

	Charges    []SupportCharge    `json:"charges"`
	Statements []SupportStatement `json:"statements"`
	Payments   []SupportPayment   `json:"payments"`
}

// SupportStudents lists the students of an organization with what they owe.
func (s *Service) SupportStudents(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) ([]SupportDebt, error) {
	return s.supportDebts(ctx, tx, orgID, nil)
}

func (s *Service) supportDebts(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, id *uuid.UUID) ([]SupportDebt, error) {
	students, err := learning.SupportStudents(ctx, tx, orgID, id)
	if err != nil {
		return nil, err
	}

	var ids []uuid.UUID
	if id != nil {
		ids = []uuid.UUID{*id}
	}

	debts, err := s.readDebts(ctx, tx, orgID, ids)
	if err != nil {
		return nil, err
	}

	list := make([]SupportDebt, len(students))

	for i, student := range students {
		owes := debts[student.ID]
		list[i] = SupportDebt{student, owes.Owed, owes.Overdue, owes.Credit, owes.DueOn}
	}

	return list, nil
}

// SupportStudentByID returns the charges, statements and payments of a student.
func (s *Service) SupportStudentByID(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID) (SupportTuition, error) {
	view := SupportTuition{}

	debts, err := s.supportDebts(ctx, tx, orgID, &id)
	if err != nil {
		return view, err
	}

	if len(debts) == 0 {
		return view, httpapi.ErrNotFound
	}

	view.SupportDebt = debts[0]

	charges, err := readCharges(ctx, tx, orgID, chargeFilter{students: []uuid.UUID{id}})
	if err != nil {
		return view, err
	}

	if view.Charges, err = s.supportCharges(ctx, tx, orgID, id, charges); err != nil {
		return view, err
	}

	owed := map[uuid.UUID]int64{}
	for _, c := range charges {
		owed[c.ID] = c.owed()
	}

	statements, err := readStatements(ctx, tx, orgID, id, owed)
	if err != nil {
		return view, err
	}

	view.Statements = make([]SupportStatement, len(statements))
	for i, one := range statements {
		view.Statements[i] = SupportStatement{one.ID, one.RefCode, one.IssuedOn, one.DueOn, one.Amount, one.Owed}
	}

	payments, err := listPayments(ctx, tx, orgID, paymentFilter{student: &id})
	if err != nil {
		return view, err
	}

	view.Payments = make([]SupportPayment, len(payments))
	for i, one := range payments {
		view.Payments[i] = SupportPayment{
			one.ID, one.Amount, one.Method, one.Status, one.ReceivedOn, one.RefCode, one.RecordedAt, one.ClosedReason,
		}
	}

	return view, nil
}

// supportCharges describes charges, the latest first.
func (s *Service) supportCharges(ctx context.Context, tx pgx.Tx, orgID, student uuid.UUID, charges []charge) ([]SupportCharge, error) {
	enrollments := []uuid.UUID{}

	for _, c := range charges {
		if c.packageID != nil {
			enrollments = append(enrollments, c.enrollmentID)
		}
	}

	left, err := countSessions(ctx, tx, `
		SELECT l.enrollment_id, coalesce(sum(l.delta) FILTER (WHERE p.status IS DISTINCT FROM 'CLOSED'), 0)::bigint
		FROM finance.session_ledger_entries l
		LEFT JOIN finance.session_packages p ON p.organization_id = l.organization_id AND p.id = l.package_id
		WHERE l.organization_id = $1 AND l.enrollment_id = ANY ($2) GROUP BY 1`, orgID, enrollments)
	if err != nil {
		return nil, err
	}

	adjustments, err := listAdjustments(ctx, tx, orgID, student)
	if err != nil {
		return nil, err
	}

	today := dayOf(s.today())
	views := make([]SupportCharge, len(charges))

	for i, c := range charges {
		view := SupportCharge{
			ID: c.ID, Month: c.month, Calculation: c.calculation, Original: c.original, Cost: c.cost(), Paid: c.paid - c.credited,
			Owed: c.owed(), DueOn: c.dueOn, Overdue: c.owed() > 0 && c.dueOn < today, Adjustments: []SupportAdjustment{},
		}

		if c.packageID != nil {
			sessions := left[c.enrollmentID]
			view.SessionsLeft = &sessions
		}

		for _, one := range adjustments {
			if one.charge == c.ID {
				view.Adjustments = append(view.Adjustments, SupportAdjustment{one.Amount, one.Reason, one.At})
			}
		}

		views[len(charges)-1-i] = view
	}

	return views, nil
}
