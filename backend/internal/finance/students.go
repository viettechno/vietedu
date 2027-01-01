package finance

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/learning"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/platform/textinput"
)

// lockCharge takes learning.Lock and reads one charge.
func lockCharge(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID) (charge, error) {
	if err := learning.Lock(ctx, tx, orgID); err != nil {
		return charge{}, err
	}

	charges, err := readCharges(ctx, tx, orgID, chargeFilter{id: &id})
	if err != nil {
		return charge{}, err
	}

	if len(charges) == 0 {
		return charge{}, httpapi.ErrNotFound
	}

	return charges[0], nil
}

type adjustmentRequest struct {
	Amount int64  `json:"amount"`
	Cost   int64  `json:"cost"`
	Reason string `json:"reason"`
}

func (s *Service) handleAdjust(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "chargeId")
	if err != nil {
		return err
	}

	request, err := httpapi.ReadJSON[adjustmentRequest](w, r)
	if err != nil {
		return err
	}

	if request.Amount == 0 || request.Amount < -maxAmount || request.Amount > maxAmount {
		return errInvalidAmount.On(fieldAmount)
	}

	if request.Reason, err = textinput.Line("reason", request.Reason, maxReason); err != nil {
		return err
	}

	return answer(s, w, r, http.StatusOK, func(ctx context.Context, tx pgx.Tx, member identity.Member) (studentTuition, error) {
		c, err := lockCharge(ctx, tx, member.OrganizationID, id)
		if err != nil {
			return studentTuition{}, err
		}

		if c.cost() != request.Cost {
			return studentTuition{}, errChanged
		}

		if after := c.cost() + request.Amount; after < 0 || after > maxAmount {
			return studentTuition{}, errInvalidAmount.On(fieldAmount)
		}

		correction := change{by: request.Amount, reason: request.Reason, credit: creditAdjustment}
		if c.kind != methodMonthly {
			// What is given back for sessions not used follows the price after this.
			correction.reprices = request.Amount
		}

		if err := c.apply(ctx, tx, member, correction); err != nil {
			return studentTuition{}, err
		}

		return s.readStudent(ctx, tx, member.OrganizationID, c.studentID)
	})
}

// balances is what one or more students owe, and what the center owes them.
type balances struct {
	Owed    int64 `json:"owed"`
	Overdue int64 `json:"overdue"`
	Credit  int64 `json:"credit"`
}

type debt struct {
	learning.StudentName
	balances

	DueOn string `json:"due_on"` // the earliest one, or ""
}

type debtList struct {
	balances

	Students []debt `json:"students"`
}

// only is a list of one student, or nil for everyone.
func only(student *uuid.UUID) []uuid.UUID {
	if student == nil {
		return nil
	}

	return []uuid.UUID{*student}
}

// readDebts returns what some students owe, or with nil everyone, by ID.
// Students without debt or credit are not in it.
func (s *Service) readDebts(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, students []uuid.UUID) (map[uuid.UUID]debt, error) {
	rows, err := tx.Query(ctx, `
		SELECT student_id, sum(owed)::bigint, sum(overdue)::bigint, sum(credit)::bigint, coalesce(to_char(min(due_on), 'YYYY-MM-DD'), '')
		FROM (
			SELECT student_id, balance AS owed, CASE WHEN due_on < $3 THEN balance ELSE 0 END AS overdue, 0 AS credit, due_on
			FROM finance.receivables
			WHERE organization_id = $1 AND status IN ('OPEN', 'PARTIALLY_PAID') AND ($2::uuid[] IS NULL OR student_id = ANY ($2))
			UNION ALL
			SELECT student_id, 0, 0, delta, NULL FROM finance.student_credit_entries
			WHERE organization_id = $1 AND ($2::uuid[] IS NULL OR student_id = ANY ($2))) b
		GROUP BY 1 HAVING sum(owed) <> 0 OR sum(credit) <> 0`, orgID, students, s.today())
	if err != nil {
		return nil, fmt.Errorf("read debts: %w", err)
	}

	debts := map[uuid.UUID]debt{}

	var (
		id  uuid.UUID
		one debt
	)

	if _, err := pgx.ForEachRow(rows, []any{&id, &one.Owed, &one.Overdue, &one.Credit, &one.DueOn}, func() error {
		debts[id] = one

		return nil
	}); err != nil {
		return nil, fmt.Errorf("read debts: %w", err)
	}

	return debts, nil
}

// Overdue returns what is overdue for those of students who should be asked for
// it. Where credit or money that waits to be confirmed covers all of it, the
// center has something to do, not the parent.
func (s *Service) Overdue(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, students []uuid.UUID) (map[uuid.UUID]int64, error) {
	overdue := map[uuid.UUID]int64{}

	if len(students) == 0 {
		return overdue, nil
	}

	// Before the debts: a payment confirmed in between then counts twice for a
	// moment, instead of not at all, which would ask someone who has just paid.
	pending, err := readPending(ctx, tx, orgID, students)
	if err != nil {
		return nil, err
	}

	debts, err := s.readDebts(ctx, tx, orgID, students)
	if err != nil {
		return nil, err
	}

	for id, one := range debts {
		left := one.Overdue - one.Credit
		if left > 0 && len(pending[id]) > 0 {
			if left, err = s.overdueAfter(ctx, tx, orgID, id, one.Credit, pending[id]); err != nil {
				return nil, err
			}
		}

		if left > 0 {
			overdue[id] = one.Overdue
		}
	}

	return overdue, nil
}

// overdueAfter is what would still be overdue of a student once pending were
// confirmed and credit used. It goes where payCharges would put it.
func (s *Service) overdueAfter(ctx context.Context, tx pgx.Tx, orgID, student uuid.UUID, credit int64, pending []payment) (int64, error) {
	charges, err := readCharges(ctx, tx, orgID, chargeFilter{students: []uuid.UUID{student}, open: true})
	if err != nil {
		return 0, err
	}

	for _, p := range pending {
		if err := orderCharges(ctx, tx, orgID, charges, p.statement); err != nil {
			return 0, err
		}

		rest := p.amount

		for i := range charges {
			part := max(min(rest, charges[i].owed()), 0)
			charges[i].paid += part
			rest -= part
		}

		credit += rest
	}

	left, today := -credit, dayOf(s.today())

	for _, c := range charges {
		if c.dueOn < today {
			left += c.owed()
		}
	}

	return left, nil
}

// readPending lists the payments of students that nobody has confirmed yet, the oldest first.
func readPending(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, students []uuid.UUID) (map[uuid.UUID][]payment, error) {
	rows, err := tx.Query(ctx, `
		SELECT student_id, statement_id, amount FROM finance.payments
		WHERE organization_id = $1 AND student_id = ANY ($2) AND status = 'PENDING' ORDER BY created_at, id`, orgID, students)
	if err != nil {
		return nil, fmt.Errorf("read pending payments: %w", err)
	}

	pending := map[uuid.UUID][]payment{}

	var one payment

	if _, err := pgx.ForEachRow(rows, []any{&one.studentID, &one.statement, &one.amount}, func() error {
		pending[one.studentID] = append(pending[one.studentID], one)

		return nil
	}); err != nil {
		return nil, fmt.Errorf("read pending payments: %w", err)
	}

	return pending, nil
}

func (s *Service) handleListDebts(w http.ResponseWriter, r *http.Request) error {
	overdueOnly := false

	if value := r.URL.Query().Get("overdue"); value != "" {
		var err error
		if overdueOnly, err = strconv.ParseBool(value); err != nil {
			return httpapi.ErrInvalidRequest.On("overdue")
		}
	}

	return answer(s, w, r, http.StatusOK, func(ctx context.Context, tx pgx.Tx, member identity.Member) (debtList, error) {
		list := debtList{Students: []debt{}}

		debts, err := s.readDebts(ctx, tx, member.OrganizationID, nil)
		if err != nil {
			return list, err
		}

		ids := make([]uuid.UUID, 0, len(debts))

		for id, one := range debts {
			if one.Overdue > 0 || !overdueOnly {
				ids = append(ids, id)
			}
		}

		names, err := learning.StudentNames(ctx, tx, member.OrganizationID, ids)
		if err != nil {
			return list, err
		}

		for _, name := range names {
			one := debts[name.ID]
			one.StudentName = name
			list.Students = append(list.Students, one)
			list.Owed += one.Owed
			list.Overdue += one.Overdue
			list.Credit += one.Credit
		}

		return list, nil
	})
}

type chargeAdjustment struct {
	Amount int64     `json:"amount"`
	Reason string    `json:"reason"`
	By     string    `json:"by"`
	At     time.Time `json:"at"`
}

type chargeView struct {
	ID          uuid.UUID          `json:"id"`
	ClassName   string             `json:"class_name"`
	Month       string             `json:"month"`
	Calculation Calculation        `json:"calculation"`
	Original    int64              `json:"original"`
	Cost        int64              `json:"cost"`
	Paid        int64              `json:"paid"`
	Owed        int64              `json:"owed"`
	DueOn       string             `json:"due_on"`
	Overdue     bool               `json:"overdue"`
	Adjustments []chargeAdjustment `json:"adjustments"`
}

type statementView struct {
	ID       uuid.UUID   `json:"id"`
	RefCode  string      `json:"ref_code"`
	IssuedOn string      `json:"issued_on"`
	DueOn    string      `json:"due_on"`
	Amount   int64       `json:"amount"`
	Owed     int64       `json:"owed"`
	Charges  []uuid.UUID `json:"charges"`
}

type packageEnrollment struct {
	EnrollmentID uuid.UUID `json:"enrollment_id"`
	ClassName    string    `json:"class_name"`
	SessionsLeft int64     `json:"sessions_left"`

	Opening *openingSessions `json:"opening"`
}

type reservedLessons struct {
	EnrollmentID uuid.UUID `json:"enrollment_id"`
	ClassName    string    `json:"class_name"`
	CourseName   string    `json:"course_name"`
	Sessions     int64     `json:"sessions"`
}

type studentTuition struct {
	learning.StudentName
	balances

	Enrollments []packageEnrollment `json:"enrollments"`
	Charges     []chargeView        `json:"charges"`
	Statements  []statementView     `json:"statements"`
	Settlements []settlement        `json:"settlements"`
	Reserved    []reservedLessons   `json:"reserved"`
}

func (s *Service) handleGetStudent(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "studentId")
	if err != nil {
		return err
	}

	return answer(s, w, r, http.StatusOK, func(ctx context.Context, tx pgx.Tx, member identity.Member) (studentTuition, error) {
		return s.readStudent(ctx, tx, member.OrganizationID, id)
	})
}

func (s *Service) readStudent(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID) (studentTuition, error) {
	view := studentTuition{Enrollments: []packageEnrollment{}, Settlements: []settlement{}, Reserved: []reservedLessons{}}

	names, err := learning.StudentNames(ctx, tx, orgID, []uuid.UUID{id})
	if err != nil {
		return view, err
	}

	if len(names) == 0 {
		return view, httpapi.ErrNotFound
	}

	debts, err := s.readDebts(ctx, tx, orgID, []uuid.UUID{id})
	if err != nil {
		return view, err
	}

	view.StudentName, view.balances = names[0], debts[id].balances

	accounts, err := s.readAccounts(ctx, tx, orgID, learning.EnrollmentFilter{StudentID: &id})
	if err != nil {
		return view, err
	}

	had, err := lessonsHad(ctx, tx, orgID, accounts)
	if err != nil {
		return view, err
	}

	classes := map[uuid.UUID]string{}

	for _, a := range accounts {
		classes[a.EnrollmentID] = a.ClassName

		if a.method() == methodPackage || len(a.packages) > 0 {
			view.Enrollments = append(view.Enrollments, packageEnrollment{a.EnrollmentID, a.ClassName, a.left(), a.openingSessions()})
		}

		if found, ok := s.settle(a, had[a.EnrollmentID]); ok {
			view.Settlements = append(view.Settlements, found)
		}
	}

	reserves, err := readReserves(ctx, tx, orgID, []uuid.UUID{id})
	if err != nil {
		return view, err
	}

	for _, kept := range reserves {
		at := slices.IndexFunc(accounts, func(a account) bool { return a.EnrollmentID == kept.enrollmentID })
		view.Reserved = append(view.Reserved,
			reservedLessons{kept.enrollmentID, accounts[at].ClassName, kept.course.Name, kept.sessions})
	}

	if view.Charges, err = s.readChargeViews(ctx, tx, orgID, id, classes); err != nil {
		return view, err
	}

	view.Statements, err = readStatements(ctx, tx, orgID, id, owedOf(view.Charges))

	return view, err
}

func owedOf(charges []chargeView) map[uuid.UUID]int64 {
	owed := make(map[uuid.UUID]int64, len(charges))
	for _, c := range charges {
		owed[c.ID] = c.Owed
	}

	return owed
}

func (s *Service) readChargeViews(
	ctx context.Context, tx pgx.Tx, orgID, student uuid.UUID, classes map[uuid.UUID]string,
) ([]chargeView, error) {
	charges, err := readCharges(ctx, tx, orgID, chargeFilter{students: []uuid.UUID{student}})
	if err != nil {
		return nil, err
	}

	adjustments, err := readAdjustments(ctx, tx, orgID, student)
	if err != nil {
		return nil, err
	}

	views := make([]chargeView, 0, len(charges))
	today := dayOf(s.today())

	for _, c := range slices.Backward(charges) {
		view := chargeView{
			ID: c.ID, ClassName: classes[c.enrollmentID], Month: c.month, Calculation: c.calculation,
			Original: c.original, Cost: c.cost(), Paid: c.paid - c.credited, Owed: c.owed(), DueOn: c.dueOn,
			Overdue: c.owed() > 0 && c.dueOn < today, Adjustments: adjustments[c.ID],
		}
		if view.Adjustments == nil {
			view.Adjustments = []chargeAdjustment{}
		}

		views = append(views, view)
	}

	return views, nil
}

// foundAdjustment is a chargeAdjustment without the name of who made it.
type foundAdjustment struct {
	charge, by uuid.UUID
	chargeAdjustment
}

// readAdjustments returns what changed the cost of each charge, the oldest first.
// What was given back after it was paid is among the credit of the student.
func readAdjustments(ctx context.Context, tx pgx.Tx, orgID, student uuid.UUID) (map[uuid.UUID][]chargeAdjustment, error) {
	list, err := listAdjustments(ctx, tx, orgID, student)
	if err != nil {
		return nil, err
	}

	users := make([]uuid.UUID, len(list))
	for i, one := range list {
		users[i] = one.by
	}

	names, err := identity.DisplayNames(ctx, tx, users)
	if err != nil {
		return nil, err
	}

	adjustments := map[uuid.UUID][]chargeAdjustment{}

	for _, one := range list {
		one.By = names[one.by]
		adjustments[one.charge] = append(adjustments[one.charge], one.chargeAdjustment)
	}

	return adjustments, nil
}

func listAdjustments(ctx context.Context, tx pgx.Tx, orgID, student uuid.UUID) ([]foundAdjustment, error) {
	rows, err := tx.Query(ctx, `
		SELECT a.receivable_id, a.amount, a.reason, a.approved_by, a.created_at FROM finance.adjustments a
		JOIN finance.receivables r ON r.organization_id = a.organization_id AND r.id = a.receivable_id
		WHERE a.organization_id = $1 AND r.student_id = $2
		UNION ALL
		SELECT receivable_id, -delta, reason, created_by, created_at FROM finance.student_credit_entries
		WHERE organization_id = $1 AND student_id = $2 AND receivable_id IS NOT NULL
		ORDER BY 5`, orgID, student)
	if err != nil {
		return nil, fmt.Errorf("read adjustments: %w", err)
	}

	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (foundAdjustment, error) {
		var one foundAdjustment

		return one, row.Scan(&one.charge, &one.Amount, &one.Reason, &one.by, &one.At)
	})
	if err != nil {
		return nil, fmt.Errorf("read adjustments: %w", err)
	}

	return list, nil
}

// readStatements lists the statements of a student, the latest first. owed is
// what is still to be paid of each charge.
func readStatements(ctx context.Context, tx pgx.Tx, orgID, student uuid.UUID, owed map[uuid.UUID]int64) ([]statementView, error) {
	rows, err := tx.Query(ctx, `
		SELECT s.id, s.ref_code, to_char(s.issued_at AT TIME ZONE 'Asia/Ho_Chi_Minh', 'YYYY-MM-DD'), to_char(s.due_on, 'YYYY-MM-DD'),
			sum(i.amount_at_issue)::bigint, array_agg(i.receivable_id ORDER BY i.receivable_id)
		FROM finance.tuition_statements s
		JOIN finance.statement_items i ON i.organization_id = s.organization_id AND i.statement_id = s.id
		WHERE s.organization_id = $1 AND s.student_id = $2
		GROUP BY s.organization_id, s.id ORDER BY s.issued_at DESC, s.id DESC`, orgID, student)
	if err != nil {
		return nil, fmt.Errorf("read statements: %w", err)
	}

	statements, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (statementView, error) {
		var one statementView
		if err := row.Scan(&one.ID, &one.RefCode, &one.IssuedOn, &one.DueOn, &one.Amount, &one.Charges); err != nil {
			return one, err
		}

		for _, id := range one.Charges {
			one.Owed += owed[id]
		}

		return one, nil
	})
	if err != nil {
		return nil, fmt.Errorf("read statements: %w", err)
	}

	return statements, nil
}
