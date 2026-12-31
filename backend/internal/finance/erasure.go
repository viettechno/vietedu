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

	// Before anything that locks the student.
	if err := s.extendMonths(ctx, tx, orgID); err != nil {
		return found, err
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

	accounts, err := s.readAccounts(ctx, tx, orgID, learning.EnrollmentFilter{StudentID: &studentID})
	if err != nil {
		return found, err
	}

	changes, err := s.readChanges(ctx, tx, orgID, accounts)
	if err != nil {
		return found, err
	}

	found.Changed = len(changes) > 0
	found.Uncharged, err = s.uncharged(ctx, tx, orgID, accounts)

	return found, err
}

// uncharged reports whether there were lessons, in a class that the student has
// left, that could still be marked or charged. Without consent, none could (CON-04).
func (s *Service) uncharged(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, accounts []account) (bool, error) {
	attended, unmarked, monthly := []uuid.UUID{}, []uuid.UUID{}, []account{}

	for _, a := range accounts {
		if !a.Over || a.Refused() {
			continue
		}

		if _, ok := s.chargeTask(a, 0); ok {
			return true, nil
		}

		switch {
		case a.policy == nil, a.method() == methodCourse && len(a.courses) == 0:
			attended = append(attended, a.EnrollmentID)
		case a.method() == methodPackage:
			unmarked = append(unmarked, a.EnrollmentID)
		case a.method() == methodMonthly:
			monthly = append(monthly, a)
		}
	}

	had, err := learning.LessonsHad(ctx, tx, orgID, attended)
	if err != nil {
		return false, err
	}

	missing, err := learning.LessonsUnmarked(ctx, tx, orgID, unmarked)
	if err != nil {
		return false, err
	}

	// Both only have who had any.
	if len(had) > 0 || len(missing) > 0 {
		return true, nil
	}

	return s.unissued(ctx, tx, orgID, monthly)
}

// unissued reports whether a month that can still be issued costs something for
// one of accounts, and was not issued.
func (s *Service) unissued(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, accounts []account) (bool, error) {
	if len(accounts) == 0 {
		return false, nil
	}

	now := monthStart(s.today())
	from := now.AddDate(0, -monthsBack, 0)

	planned, err := readLessons(ctx, tx, orgID, from, lastDayOf(now))
	if err != nil {
		return false, err
	}

	ids := make([]uuid.UUID, len(accounts))
	for i, a := range accounts {
		ids[i] = a.EnrollmentID
	}

	charges, err := readCharges(ctx, tx, orgID, chargeFilter{enrollments: ids, kind: methodMonthly, from: from})
	if err != nil {
		return false, err
	}

	issued := map[inMonth]bool{}
	for _, c := range charges {
		issued[inMonth{c.enrollmentID, c.month}] = true
	}

	for _, a := range accounts {
		for first := from; !first.After(now); first = first.AddDate(0, 1, 0) {
			of := inMonth{a.EnrollmentID, first.Format(monthOnly)}
			if !issued[of] && planned.enrollments[of].Attends > 0 && s.monthLine(a, first, planned).Calculation.Amount > 0 {
				return true, nil
			}
		}
	}

	return false, nil
}
