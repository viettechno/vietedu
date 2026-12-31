package finance

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/learning"
	"github.com/viettechno/vietedu/backend/internal/platform/audit"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/platform/textinput"
)

const (
	methodCash     = "CASH"
	methodTransfer = "BANK_TRANSFER"

	statusPending   = "PENDING"
	statusConfirmed = "CONFIRMED"
	statusRejected  = "REJECTED"
	statusReversed  = "REVERSED"

	actionConfirm = "CONFIRM"
	actionReject  = "REJECT"
	actionReverse = "REVERSE"

	entityPayment  = "payment"
	fieldPayments  = "payments"
	maxPayments    = 100
	recentPayments = 100
)

// payment is money that someone says has come in. It counts once confirmed.
type payment struct {
	ID         uuid.UUID
	studentID  uuid.UUID
	statement  *uuid.UUID
	amount     int64
	status     string
	recordedBy uuid.UUID
}

type paymentView struct {
	learning.StudentName

	ID           uuid.UUID `json:"id"`
	Amount       int64     `json:"amount"`
	Method       string    `json:"method"`
	Status       string    `json:"status"`
	ReceivedOn   string    `json:"received_on"`
	RefCode      string    `json:"ref_code"`
	RecordedBy   string    `json:"recorded_by"`
	RecordedAt   time.Time `json:"recorded_at"`
	Mine         bool      `json:"mine"`
	ConfirmedBy  string    `json:"confirmed_by"`
	ClosedBy     string    `json:"closed_by"`
	ClosedReason string    `json:"closed_reason"`

	recorder          uuid.UUID
	confirmer, closer *uuid.UUID
}

// paymentFilter selects payments. With neither field, it selects those to
// confirm and the latest ones.
type paymentFilter struct {
	ids     []uuid.UUID
	student *uuid.UUID
}

// readPayments lists payments, the latest recorded first.
func readPayments(ctx context.Context, tx pgx.Tx, member identity.Member, filter paymentFilter) ([]paymentView, error) {
	views, err := listPayments(ctx, tx, member.OrganizationID, filter)
	if err != nil {
		return nil, err
	}

	return views, namePayments(ctx, tx, member, views)
}

// listPayments is readPayments without the names of students and staff.
func listPayments(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, filter paymentFilter) ([]paymentView, error) {
	rows, err := tx.Query(ctx, `
		SELECT p.id, p.student_id, p.amount, p.method, p.status, to_char(p.received_on, 'YYYY-MM-DD'), coalesce(s.ref_code, ''),
			p.recorded_by, p.created_at, p.confirmed_by, p.closed_by, coalesce(p.closed_reason, '')
		FROM finance.payments p
		LEFT JOIN finance.tuition_statements s ON s.organization_id = p.organization_id AND s.id = p.statement_id
		WHERE p.organization_id = $1 AND CASE
			WHEN $2::uuid[] IS NOT NULL THEN p.id = ANY ($2)
			WHEN $3::uuid IS NOT NULL THEN p.student_id = $3
			ELSE p.status = 'PENDING' OR p.id IN (
				SELECT id FROM finance.payments WHERE organization_id = $1 ORDER BY created_at DESC, id DESC LIMIT $4) END
		ORDER BY p.created_at DESC, p.id DESC`, orgID, filter.ids, filter.student, recentPayments)
	if err != nil {
		return nil, fmt.Errorf("read payments: %w", err)
	}

	views, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (paymentView, error) {
		var one paymentView

		return one, row.Scan(&one.ID, &one.StudentName.ID, &one.Amount, &one.Method, &one.Status, &one.ReceivedOn, &one.RefCode,
			&one.recorder, &one.RecordedAt, &one.confirmer, &one.closer, &one.ClosedReason)
	})
	if err != nil {
		return nil, fmt.Errorf("read payments: %w", err)
	}

	return views, nil
}

func namePayments(ctx context.Context, tx pgx.Tx, member identity.Member, views []paymentView) error {
	students, users := []uuid.UUID{}, []uuid.UUID{}

	for _, one := range views {
		students, users = append(students, one.StudentName.ID), append(users, one.recorder)

		for _, id := range []*uuid.UUID{one.confirmer, one.closer} {
			if id != nil {
				users = append(users, *id)
			}
		}
	}

	names, err := learning.StudentNames(ctx, tx, member.OrganizationID, students)
	if err != nil {
		return err
	}

	byID := map[uuid.UUID]learning.StudentName{}
	for _, name := range names {
		byID[name.ID] = name
	}

	people, err := identity.DisplayNames(ctx, tx, users)
	if err != nil {
		return err
	}

	for i := range views {
		one := &views[i]
		one.StudentName, one.RecordedBy, one.Mine = byID[one.StudentName.ID], people[one.recorder], one.recorder == member.UserID

		if one.confirmer != nil {
			one.ConfirmedBy = people[*one.confirmer]
		}

		if one.closer != nil {
			one.ClosedBy = people[*one.closer]
		}
	}

	return nil
}

type paymentList struct {
	Payments []paymentView `json:"payments"`
}

func (s *Service) handleListPayments(w http.ResponseWriter, r *http.Request) error {
	return answerFor(s, w, r, http.StatusOK, identity.PaymentRecord,
		func(ctx context.Context, tx pgx.Tx, member identity.Member) (paymentList, error) {
			views, err := readPayments(ctx, tx, member, paymentFilter{})

			return paymentList{views}, err
		})
}

type recordRequest struct {
	Confirmed  bool          `json:"confirmed"`
	Method     string        `json:"method"`
	ReceivedOn string        `json:"received_on"`
	Payments   []paymentLine `json:"payments"`
}

type paymentLine struct {
	StudentID   uuid.UUID  `json:"student_id"`
	StatementID *uuid.UUID `json:"statement_id"`
	Amount      int64      `json:"amount"`
	Revision    string     `json:"revision"`
}

func (r recordRequest) check() error {
	if r.Method != methodCash && r.Method != methodTransfer {
		return httpapi.ErrInvalidRequest.On("method")
	}

	if len(r.Payments) == 0 || len(r.Payments) > maxPayments {
		return httpapi.ErrInvalidRequest.On(fieldPayments)
	}

	type target struct{ student, statement uuid.UUID }

	seen := map[target]bool{}

	for _, line := range r.Payments {
		if line.Amount <= 0 || line.Amount > maxAmount {
			return errInvalidAmount.On(fieldAmount)
		}

		to := target{student: line.StudentID}
		if line.StatementID != nil {
			to.statement = *line.StatementID
		}

		if seen[to] {
			return httpapi.ErrInvalidRequest.On(fieldPayments)
		}

		seen[to] = true
	}

	return nil
}

func (s *Service) handleRecordPayments(w http.ResponseWriter, r *http.Request) error {
	request, err := httpapi.ReadJSON[recordRequest](w, r)
	if err != nil {
		return err
	}

	if err := request.check(); err != nil {
		return err
	}

	received, err := s.parseDay("received_on", request.ReceivedOn, yearOfDays, 0)
	if err != nil {
		return err
	}

	return answerFor(s, w, r, http.StatusCreated, identity.PaymentRecord,
		func(ctx context.Context, tx pgx.Tx, member identity.Member) (paymentList, error) {
			if request.Confirmed && !member.Can(identity.PaymentConfirm) {
				return paymentList{}, httpapi.ErrForbidden
			}

			ids, err := s.recordPayments(ctx, tx, member, request, received)
			if err != nil {
				return paymentList{}, err
			}

			views, err := readPayments(ctx, tx, member, paymentFilter{ids: ids})

			return paymentList{views}, err
		})
}

// recordPayments records every line of request, or none if one of the students
// is not where the user saw them.
func (s *Service) recordPayments(
	ctx context.Context, tx pgx.Tx, member identity.Member, request recordRequest, received time.Time,
) ([]uuid.UUID, error) {
	orgID := member.OrganizationID

	if err := learning.Lock(ctx, tx, orgID); err != nil {
		return nil, err
	}

	students := make([]uuid.UUID, len(request.Payments))
	for i, line := range request.Payments {
		students[i] = line.StudentID
	}

	if err := checkStudents(ctx, tx, orgID, students); err != nil {
		return nil, err
	}

	if err := refuseErased(ctx, tx, orgID, students...); err != nil {
		return nil, err
	}

	standings, err := s.readStandings(ctx, tx, orgID, nil)
	if err != nil {
		return nil, err
	}

	for _, line := range request.Payments {
		if standings[line.StudentID].revision() != line.Revision {
			return nil, errChanged
		}
	}

	account, err := accountFor(ctx, tx, orgID, request.Method, received)
	if err != nil {
		return nil, err
	}

	ids := make([]uuid.UUID, len(request.Payments))

	for i, line := range request.Payments {
		recorded, err := insertPayment(ctx, tx, member, line, request.Method, received, account)
		if err != nil {
			return nil, err
		}

		if request.Confirmed {
			if err := recorded.confirm(ctx, tx, member); err != nil {
				return nil, err
			}
		}

		ids[i] = recorded.ID
	}

	return ids, nil
}

// accountFor returns which account of the center a payment came in on. That is
// known from the day the center set one, while that is the only one ever: codes
// sent before a change still pay into the old account.
func accountFor(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, method string, received time.Time) (*uuid.UUID, error) {
	if method != methodTransfer {
		return nil, nil //nolint:nilnil // Cash comes in on none.
	}

	rows, err := tx.Query(ctx, `
		SELECT id FROM finance.payment_accounts a
		WHERE organization_id = $1 AND (created_at AT TIME ZONE 'Asia/Ho_Chi_Minh')::date <= $2::date
		  AND NOT EXISTS (SELECT FROM finance.payment_accounts o WHERE o.organization_id = a.organization_id AND o.id <> a.id)`,
		orgID, received)
	if err != nil {
		return nil, fmt.Errorf("find payment account: %w", err)
	}

	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, fmt.Errorf("find payment account: %w", err)
	}

	if len(ids) != 1 {
		return nil, nil //nolint:nilnil // A bank statement will tell.
	}

	return &ids[0], nil
}

// checkStudents makes sure that all of these are students of the organization.
func checkStudents(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, ids []uuid.UUID) error {
	names, err := learning.StudentNames(ctx, tx, orgID, ids)
	if err != nil {
		return err
	}

	known := map[uuid.UUID]bool{}
	for _, name := range names {
		known[name.ID] = true
	}

	for _, id := range ids {
		if !known[id] {
			return httpapi.ErrNotFound
		}
	}

	return nil
}

// refuseErased keeps new money and higher prices away from students whose data
// was erased. What was booked by mistake can still be taken back.
func refuseErased(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, ids ...uuid.UUID) error {
	names, err := learning.StudentNames(ctx, tx, orgID, ids)
	if err != nil {
		return err
	}

	if slices.ContainsFunc(names, func(name learning.StudentName) bool { return name.Erased }) {
		return errStudentErased
	}

	return nil
}

func insertPayment(
	ctx context.Context, tx pgx.Tx, member identity.Member, line paymentLine, method string, received time.Time, account *uuid.UUID,
) (payment, error) {
	recorded := payment{
		studentID: line.StudentID, statement: line.StatementID, amount: line.Amount, status: statusPending, recordedBy: member.UserID,
	}

	branch, err := identity.DefaultBranch(ctx, tx, member.OrganizationID)
	if err != nil {
		return recorded, err
	}

	if line.StatementID != nil {
		var student uuid.UUID
		if student, branch, err = studentOf(ctx, tx, member.OrganizationID, *line.StatementID); err != nil {
			return recorded, err
		}

		if student != line.StudentID {
			return recorded, httpapi.ErrNotFound
		}
	}

	if err := tx.QueryRow(ctx, `
		INSERT INTO finance.payments (organization_id, branch_id, student_id, statement_id, method, amount, received_on,
			payment_account_id, status, recorded_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'PENDING', $9) RETURNING id`,
		member.OrganizationID, branch, line.StudentID, line.StatementID, method, line.Amount, received, account, member.UserID).
		Scan(&recorded.ID); err != nil {
		return recorded, fmt.Errorf("insert payment: %w", err)
	}

	return recorded, audit.Record(ctx, tx, audit.Entry{
		Action: "payment.record", EntityType: entityPayment, EntityID: recorded.ID,
		After: map[string]any{fieldAmount: line.Amount, "method": method, "received_on": dayOf(received)},
	})
}

// lockPayment takes learning.Lock and reads one payment.
func lockPayment(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID) (payment, error) {
	found := payment{ID: id}

	if err := learning.Lock(ctx, tx, orgID); err != nil {
		return found, err
	}

	err := tx.QueryRow(ctx, `
		SELECT student_id, statement_id, amount, status, recorded_by FROM finance.payments WHERE organization_id = $1 AND id = $2`,
		orgID, id).Scan(&found.studentID, &found.statement, &found.amount, &found.status, &found.recordedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return found, httpapi.ErrNotFound
	}

	if err != nil {
		return found, fmt.Errorf("read payment: %w", err)
	}

	return found, nil
}

type decisionRequest struct {
	Action string `json:"action"`
	Reason string `json:"reason"`
}

func (s *Service) handleDecidePayment(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "paymentId")
	if err != nil {
		return err
	}

	request, err := httpapi.ReadJSON[decisionRequest](w, r)
	if err != nil {
		return err
	}

	switch request.Action {
	case actionConfirm:
	case actionReject, actionReverse:
		if request.Reason, err = textinput.Line("reason", request.Reason, maxReason); err != nil {
			return err
		}
	default:
		return httpapi.ErrInvalidRequest.On("action")
	}

	return answerFor(s, w, r, http.StatusOK, identity.PaymentRecord,
		func(ctx context.Context, tx pgx.Tx, member identity.Member) (paymentView, error) {
			if err := decidePayment(ctx, tx, member, id, request); err != nil {
				return paymentView{}, err
			}

			views, err := readPayments(ctx, tx, member, paymentFilter{ids: []uuid.UUID{id}})
			if err != nil {
				return paymentView{}, err
			}

			return views[0], nil
		})
}

func decidePayment(ctx context.Context, tx pgx.Tx, member identity.Member, id uuid.UUID, request decisionRequest) error {
	of, err := lockPayment(ctx, tx, member.OrganizationID, id)
	if err != nil {
		return err
	}

	// Whoever recorded something by mistake can take it back while it does not count.
	own := request.Action == actionReject && of.recordedBy == member.UserID
	if !own && !member.Can(identity.PaymentConfirm) {
		return httpapi.ErrForbidden
	}

	expected := statusPending
	if request.Action == actionReverse {
		expected = statusConfirmed
	}

	if of.status != expected {
		return errChanged
	}

	switch request.Action {
	case actionConfirm:
		return of.confirm(ctx, tx, member)
	case actionReverse:
		return of.reverse(ctx, tx, member, request.Reason)
	default:
		return of.close(ctx, tx, member, statusRejected, request.Reason)
	}
}

// confirm makes a pending payment count. Everything that finds money, such as an
// API of a bank later on, comes through here. The caller holds learning.Lock.
func (p payment) confirm(ctx context.Context, tx pgx.Tx, member identity.Member) error {
	if _, err := tx.Exec(ctx, `
		UPDATE finance.payments SET status = 'CONFIRMED', confirmed_by = $3, confirmed_at = clock_timestamp()
		WHERE organization_id = $1 AND id = $2`, member.OrganizationID, p.ID, member.UserID); err != nil {
		return fmt.Errorf("confirm payment: %w", err)
	}

	rest, err := payCharges(ctx, tx, member, p.studentID, p.statement, p.amount,
		func(int64) (moneyFrom, error) { return moneyFrom{payment: &p.ID}, nil })
	if err != nil {
		return err
	}

	if rest > 0 {
		if _, err := insertCredit(ctx, tx, member, creditEntry{
			student: p.studentID, delta: rest, kind: "OVERPAYMENT", payment: &p.ID,
		}); err != nil {
			return err
		}
	}

	return audit.Record(ctx, tx, audit.Entry{
		Action: "payment.confirm", EntityType: entityPayment, EntityID: p.ID,
		After: map[string]int64{fieldAmount: p.amount, "credited": rest},
	})
}

// close ends a payment that does not count, or no longer does.
func (p payment) close(ctx context.Context, tx pgx.Tx, member identity.Member, status, reason string) error {
	if _, err := tx.Exec(ctx, `
		UPDATE finance.payments SET status = $3, closed_by = $4, closed_at = clock_timestamp(), closed_reason = $5
		WHERE organization_id = $1 AND id = $2`, member.OrganizationID, p.ID, status, member.UserID, reason); err != nil {
		return fmt.Errorf("close payment: %w", err)
	}

	action := "payment.reject"
	if status == statusReversed {
		action = "payment.reverse"
	}

	return audit.Record(ctx, tx, audit.Entry{
		Action: action, EntityType: entityPayment, EntityID: p.ID, After: map[string]int64{fieldAmount: p.amount},
	})
}

type studentPayments struct {
	learning.StudentName

	Erased     bool            `json:"erased"`
	Owed       int64           `json:"owed"`
	Credit     int64           `json:"credit"`
	Revision   string          `json:"revision"`
	Statements []openStatement `json:"statements"`
	Payments   []paymentView   `json:"payments"`
	Refunds    []refundView    `json:"refunds"`
}

func (s *Service) readStudentPayments(ctx context.Context, tx pgx.Tx, member identity.Member, id uuid.UUID) (studentPayments, error) {
	var view studentPayments

	names, err := learning.StudentNames(ctx, tx, member.OrganizationID, []uuid.UUID{id})
	if err != nil {
		return view, err
	}

	if len(names) == 0 {
		return view, httpapi.ErrNotFound
	}

	standings, err := s.readStandings(ctx, tx, member.OrganizationID, &id)
	if err != nil {
		return view, err
	}

	is := standings[id]
	view.StudentName, view.Erased = names[0], names[0].Erased
	view.Owed, view.Credit, view.Revision = is.Owed, is.Credit, is.revision()

	if view.Statements, err = s.readOpen(ctx, tx, member.OrganizationID, &id); err != nil {
		return view, err
	}

	if view.Payments, err = readPayments(ctx, tx, member, paymentFilter{student: &id}); err != nil {
		return view, err
	}

	view.Refunds, err = readRefunds(ctx, tx, member.OrganizationID, id)

	return view, err
}

func (s *Service) handleGetPayments(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "studentId")
	if err != nil {
		return err
	}

	return answerFor(s, w, r, http.StatusOK, identity.PaymentRecord,
		func(ctx context.Context, tx pgx.Tx, member identity.Member) (studentPayments, error) {
			return s.readStudentPayments(ctx, tx, member, id)
		})
}

type useCreditRequest struct {
	Revision string `json:"revision"`
}

func (s *Service) handleUseCredit(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "studentId")
	if err != nil {
		return err
	}

	request, err := httpapi.ReadJSON[useCreditRequest](w, r)
	if err != nil {
		return err
	}

	return answerFor(s, w, r, http.StatusOK, identity.PaymentConfirm,
		func(ctx context.Context, tx pgx.Tx, member identity.Member) (studentPayments, error) {
			if err := learning.Lock(ctx, tx, member.OrganizationID); err != nil {
				return studentPayments{}, err
			}

			if err := checkStudents(ctx, tx, member.OrganizationID, []uuid.UUID{id}); err != nil {
				return studentPayments{}, err
			}

			standings, err := s.readStandings(ctx, tx, member.OrganizationID, &id)
			if err != nil {
				return studentPayments{}, err
			}

			is := standings[id]
			if is.revision() != request.Revision || is.Credit <= 0 || is.Owed <= 0 {
				return studentPayments{}, errChanged
			}

			if err := useCredit(ctx, tx, member, id, is.Credit); err != nil {
				return studentPayments{}, err
			}

			return s.readStudentPayments(ctx, tx, member, id)
		})
}
