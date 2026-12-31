package finance

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/learning"
)

// Unfinished is part of learning.Billing. What finance has about an erased
// student stays as it is: the ledgers have amounts and reasons, not names.
func (s *Service) Unfinished(ctx context.Context, tx pgx.Tx, orgID, studentID uuid.UUID) (learning.Unfinished, error) {
	var found learning.Unfinished

	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT FROM finance.receivables WHERE organization_id = $1 AND student_id = $2)
			OR EXISTS (SELECT FROM finance.tuition_statements WHERE organization_id = $1 AND student_id = $2)
			OR EXISTS (SELECT FROM finance.payments WHERE organization_id = $1 AND student_id = $2)
			OR EXISTS (SELECT FROM finance.refunds WHERE organization_id = $1 AND student_id = $2)
			OR EXISTS (SELECT FROM finance.student_credit_entries WHERE organization_id = $1 AND student_id = $2),
			EXISTS (SELECT FROM finance.payments WHERE organization_id = $1 AND student_id = $2 AND status = 'PENDING')`,
		orgID, studentID).Scan(&found.Ledger, &found.PendingPayment); err != nil {
		return found, fmt.Errorf("find money of student: %w", err)
	}

	tuition, err := s.readStudent(ctx, tx, orgID, studentID)
	if err != nil {
		return found, err
	}

	found.Owed, found.Credit = tuition.Owed > 0, tuition.Credit != 0

	for _, one := range tuition.Settlements {
		found.UnusedSessions = found.UnusedSessions || one.asked()
	}

	for _, kept := range tuition.Reserved {
		found.Reserved += kept.Sessions
	}

	return found, nil
}
