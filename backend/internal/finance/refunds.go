package finance

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/learning"
	"github.com/viettechno/vietedu/backend/internal/platform/audit"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/platform/textinput"
)

// Money is only ever given back out of the credit of a student. What they paid too
// much, or for something that was then given back, is there already; anything else
// has to become credit first, by an adjustment or by closing a package or a course.

const (
	creditRefund = "REFUND"
	entityRefund = "refund"
)

// refundView is money that was handed back. A mistake is undone by a line that
// takes back all of it, which shows here as who did that, and why.
type refundView struct {
	ID             uuid.UUID `json:"id"`
	Amount         int64     `json:"amount"`
	Method         string    `json:"method"`
	RefundedOn     string    `json:"refunded_on"`
	Reason         string    `json:"reason"`
	RefundedBy     string    `json:"refunded_by"`
	Reversed       bool      `json:"reversed"`
	ReversedBy     string    `json:"reversed_by"`
	ReversedReason string    `json:"reversed_reason"`

	by       uuid.UUID
	reverser *uuid.UUID
}

// readRefunds lists what one student got back, the latest first.
func readRefunds(ctx context.Context, tx pgx.Tx, orgID, student uuid.UUID) ([]refundView, error) {
	rows, err := tx.Query(ctx, `
		SELECT r.id, r.amount, r.method, to_char(r.refunded_on, 'YYYY-MM-DD'), r.reason, r.approved_by, v.id IS NOT NULL, v.approved_by,
			coalesce(v.reason, '')
		FROM finance.refunds r
		LEFT JOIN finance.refunds v ON v.organization_id = r.organization_id AND v.reverses_id = r.id
		WHERE r.organization_id = $1 AND r.student_id = $2 AND r.reverses_id IS NULL
		ORDER BY r.created_at DESC, r.id DESC`, orgID, student)
	if err != nil {
		return nil, fmt.Errorf("read refunds: %w", err)
	}

	views, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (refundView, error) {
		var one refundView

		return one, row.Scan(&one.ID, &one.Amount, &one.Method, &one.RefundedOn, &one.Reason, &one.by, &one.Reversed, &one.reverser,
			&one.ReversedReason)
	})
	if err != nil {
		return nil, fmt.Errorf("read refunds: %w", err)
	}

	users := []uuid.UUID{}

	for _, one := range views {
		users = append(users, one.by)

		if one.reverser != nil {
			users = append(users, *one.reverser)
		}
	}

	names, err := identity.DisplayNames(ctx, tx, users)
	if err != nil {
		return nil, err
	}

	for i := range views {
		views[i].RefundedBy = names[views[i].by]

		if views[i].reverser != nil {
			views[i].ReversedBy = names[*views[i].reverser]
		}
	}

	return views, nil
}

type refundRequest struct {
	Amount     int64  `json:"amount"`
	Method     string `json:"method"`
	RefundedOn string `json:"refunded_on"`
	Reason     string `json:"reason"`
	Revision   string `json:"revision"`
}

func (s *Service) handleRefund(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "studentId")
	if err != nil {
		return err
	}

	request, err := httpapi.ReadJSON[refundRequest](w, r)
	if err != nil {
		return err
	}

	day, err := s.checkRefund(&request)
	if err != nil {
		return err
	}

	return answerFor(s, w, r, http.StatusOK, identity.PaymentRefund,
		func(ctx context.Context, tx pgx.Tx, member identity.Member) (studentPayments, error) {
			if err := learning.Lock(ctx, tx, member.OrganizationID); err != nil {
				return studentPayments{}, err
			}

			if err := checkStudents(ctx, tx, member.OrganizationID, []uuid.UUID{id}); err != nil {
				return studentPayments{}, err
			}

			standings, err := s.readStandings(ctx, tx, member.OrganizationID, []uuid.UUID{id})
			if err != nil {
				return studentPayments{}, err
			}

			is := standings[id]
			if is.revision() != request.Revision {
				return studentPayments{}, errChanged
			}

			if request.Amount > is.Credit {
				return studentPayments{}, errInvalidAmount.On(fieldAmount)
			}

			if err := refund(ctx, tx, member, id, request, day); err != nil {
				return studentPayments{}, err
			}

			return s.readStudentPayments(ctx, tx, member, id)
		})
}

// checkRefund checks what can be checked without the database, and returns the day.
func (s *Service) checkRefund(request *refundRequest) (time.Time, error) {
	if request.Method != methodCash && request.Method != methodTransfer {
		return time.Time{}, httpapi.ErrInvalidRequest.On("method")
	}

	if request.Amount <= 0 {
		return time.Time{}, errInvalidAmount.On(fieldAmount)
	}

	var err error

	if request.Reason, err = textinput.Line("reason", request.Reason, maxReason); err != nil {
		return time.Time{}, err
	}

	return s.parseDay("refunded_on", request.RefundedOn, yearOfDays, 0)
}

// refund records that money was handed back, and takes it off the credit.
func refund(ctx context.Context, tx pgx.Tx, member identity.Member, student uuid.UUID, of refundRequest, day time.Time) error {
	var id uuid.UUID

	if err := tx.QueryRow(ctx, `
		INSERT INTO finance.refunds (organization_id, student_id, amount, method, refunded_on, reason, approved_by, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, clock_timestamp()) RETURNING id`,
		member.OrganizationID, student, of.Amount, of.Method, day, of.Reason, member.UserID).Scan(&id); err != nil {
		return fmt.Errorf("insert refund: %w", err)
	}

	if _, err := insertCredit(ctx, tx, member, creditEntry{
		student: student, delta: -of.Amount, kind: creditRefund, refund: &id,
	}); err != nil {
		return err
	}

	return audit.Record(ctx, tx, audit.Entry{
		Action: "payment.refund", EntityType: entityRefund, EntityID: id,
		After: map[string]any{fieldAmount: of.Amount, "method": of.Method, "refunded_on": dayOf(day)},
	})
}

type refundReversalRequest struct {
	Reason string `json:"reason"`
}

func (s *Service) handleReverseRefund(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "refundId")
	if err != nil {
		return err
	}

	request, err := httpapi.ReadJSON[refundReversalRequest](w, r)
	if err != nil {
		return err
	}

	if request.Reason, err = textinput.Line("reason", request.Reason, maxReason); err != nil {
		return err
	}

	return answerFor(s, w, r, http.StatusOK, identity.PaymentRefund,
		func(ctx context.Context, tx pgx.Tx, member identity.Member) (studentPayments, error) {
			if err := learning.Lock(ctx, tx, member.OrganizationID); err != nil {
				return studentPayments{}, err
			}

			student, err := reverseRefund(ctx, tx, member, id, request.Reason)
			if err != nil {
				return studentPayments{}, err
			}

			return s.readStudentPayments(ctx, tx, member, student)
		})
}

// reverseRefund puts a refund that did not happen back into the credit.
func reverseRefund(ctx context.Context, tx pgx.Tx, member identity.Member, id uuid.UUID, reason string) (uuid.UUID, error) {
	var (
		student  uuid.UUID
		amount   int64
		reversed bool
	)

	err := tx.QueryRow(ctx, `
		SELECT r.student_id, r.amount, EXISTS (
			SELECT FROM finance.refunds v WHERE v.organization_id = r.organization_id AND v.reverses_id = r.id)
		FROM finance.refunds r WHERE r.organization_id = $1 AND r.id = $2 AND r.reverses_id IS NULL`, member.OrganizationID, id).
		Scan(&student, &amount, &reversed)
	if errors.Is(err, pgx.ErrNoRows) {
		return student, httpapi.ErrNotFound
	}

	if err != nil {
		return student, fmt.Errorf("read refund: %w", err)
	}

	if reversed {
		return student, errChanged
	}

	var reversal uuid.UUID

	if err := tx.QueryRow(ctx, `
		INSERT INTO finance.refunds (organization_id, student_id, payment_id, amount, method, refunded_on, reason, reverses_id, approved_by,
			created_at)
		SELECT organization_id, student_id, payment_id, -amount, method, refunded_on, $3, id, $4, clock_timestamp()
		FROM finance.refunds WHERE organization_id = $1 AND id = $2 RETURNING id`,
		member.OrganizationID, id, reason, member.UserID).Scan(&reversal); err != nil {
		return student, fmt.Errorf("reverse refund: %w", err)
	}

	if _, err := insertCredit(ctx, tx, member, creditEntry{
		student: student, delta: amount, kind: creditReverse, refund: &reversal,
	}); err != nil {
		return student, err
	}

	return student, audit.Record(ctx, tx, audit.Entry{
		Action: "payment.refund_reverse", EntityType: entityRefund, EntityID: id, After: map[string]int64{fieldAmount: amount},
	})
}
