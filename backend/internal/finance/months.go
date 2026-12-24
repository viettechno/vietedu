package finance

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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
)

const (
	// monthsBack is how long a month can be issued or corrected.
	monthsBack = 12

	stateReady   = "READY"
	stateWaiting = "WAITING"
	stateRefused = "REFUSED"
)

// inMonth names what a class or an enrollment has in a month.
type inMonth struct {
	id    uuid.UUID
	month string
}

// lessons is what the fees of some months depend on.
type lessons struct {
	enrollments map[inMonth]learning.EnrollmentMonth
	classes     map[inMonth]learning.ClassMonth
}

func readLessons(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, from, to time.Time) (lessons, error) {
	found := lessons{enrollments: map[inMonth]learning.EnrollmentMonth{}, classes: map[inMonth]learning.ClassMonth{}}

	enrollments, err := learning.EnrollmentMonths(ctx, tx, orgID, from, to)
	if err != nil {
		return found, err
	}

	for _, e := range enrollments {
		found.enrollments[inMonth{e.EnrollmentID, e.Month}] = e
	}

	classes, err := learning.ClassMonths(ctx, tx, orgID, from, to)
	if err != nil {
		return found, err
	}

	for _, c := range classes {
		found.classes[inMonth{c.ClassID, c.Month}] = c
	}

	return found, nil
}

// calculate computes a month again at the price and the discount of c.
func (l lessons) calculate(c Calculation, class, enrollment uuid.UUID, month string) Calculation {
	of := l.enrollments[inMonth{enrollment, month}]
	c.Lessons, c.Attends, c.Excused = l.classes[inMonth{class, month}].Lessons, of.Attends, of.Excused

	return c.month()
}

type monthLine struct {
	learning.StudentName

	EnrollmentID uuid.UUID   `json:"enrollment_id"`
	ClassID      uuid.UUID   `json:"class_id"`
	ClassName    string      `json:"class_name"`
	Calculation  Calculation `json:"calculation"`
	State        string      `json:"state"`

	enrollment learning.EnrollmentTuition
	version    uuid.UUID
}

type monthClass struct {
	ClassID   uuid.UUID `json:"class_id"`
	ClassName string    `json:"class_name"`
	Unmarked  int64     `json:"unmarked"`
	NoPolicy  int64     `json:"no_policy"`

	monthly bool // has someone who is charged by the month
}

type monthView struct {
	Month        string       `json:"month"`
	Lines        []monthLine  `json:"lines"`
	Classes      []monthClass `json:"classes"`
	IssuedCount  int          `json:"issued_count"`
	IssuedAmount int64        `json:"issued_amount"`
	Revision     string       `json:"revision"`
}

// parseMonth reads the first day of the month in the path.
func (s *Service) parseMonth(r *http.Request) (time.Time, error) {
	first, err := time.ParseInLocation(monthOnly, r.PathValue("month"), vietnam)
	now := monthStart(s.today())

	if err != nil || first.Before(now.AddDate(0, -monthsBack, 0)) || first.After(now.AddDate(0, 1, 0)) {
		return time.Time{}, errInvalidDate.On("month")
	}

	return first, nil
}

// lastDayOf is on or after the last day of a month that begins in the month
// first, on whatever day that is.
func lastDayOf(first time.Time) time.Time { return first.AddDate(0, 2, -1) }

// readMonth computes what is still to be issued for the month that begins on first.
func (s *Service) readMonth(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, first time.Time) (monthView, error) {
	view := monthView{Month: first.Format(monthOnly), Lines: []monthLine{}, Classes: []monthClass{}}

	// This may take the lock of lessons, which comes before those on students.
	if err := learning.ExtendLessons(ctx, tx, orgID, lastDayOf(first)); err != nil {
		return view, err
	}

	accounts, err := s.readAccounts(ctx, tx, orgID, learning.EnrollmentFilter{})
	if err != nil {
		return view, err
	}

	planned, err := readLessons(ctx, tx, orgID, first, lastDayOf(first))
	if err != nil {
		return view, err
	}

	charges, err := readCharges(ctx, tx, orgID, chargeFilter{kind: methodMonthly, from: first})
	if err != nil {
		return view, err
	}

	issued := map[uuid.UUID]bool{}

	for _, c := range charges {
		if c.month == view.Month {
			issued[c.enrollmentID] = true
			view.IssuedCount++
			view.IssuedAmount += c.original
		}
	}

	s.fillMonth(&view, first, accounts, planned, issued)

	view.Revision, err = revisionOf(view)

	return view, err
}

func (s *Service) fillMonth(view *monthView, first time.Time, accounts []account, planned lessons, issued map[uuid.UUID]bool) {
	classes := map[uuid.UUID]*monthClass{}
	order := []uuid.UUID{}

	for _, a := range accounts {
		if planned.enrollments[inMonth{a.EnrollmentID, view.Month}].Attends == 0 {
			continue
		}

		class := classes[a.ClassID]
		if class == nil {
			class = &monthClass{ClassID: a.ClassID, ClassName: a.ClassName}
			classes[a.ClassID] = class
			order = append(order, a.ClassID)
		}

		if a.policy == nil {
			class.NoPolicy++
		}

		if a.method() != methodMonthly {
			continue
		}

		class.monthly = true

		if issued[a.EnrollmentID] {
			continue
		}

		view.Lines = append(view.Lines, s.monthLine(a, first, planned))
	}

	for _, id := range order {
		class := classes[id]
		if class.monthly {
			class.Unmarked = planned.classes[inMonth{id, view.Month}].Unmarked
		}

		if class.Unmarked > 0 || class.NoPolicy > 0 {
			view.Classes = append(view.Classes, *class)
		}
	}
}

func (s *Service) monthLine(a account, first time.Time, planned lessons) monthLine {
	from, to := periodOf(first, a.PeriodDay)
	version, calculation := a.policy.on(dayOf(from)), a.calculation(dayOf(from))
	calculation.From, calculation.To = dayOf(from), dayOf(to)

	line := monthLine{
		StudentName: a.StudentName, EnrollmentID: a.EnrollmentID, ClassID: a.ClassID, ClassName: a.ClassName, State: stateReady,
		Calculation: planned.calculate(calculation, a.ClassID, a.EnrollmentID, first.Format(monthOnly)),
		enrollment:  a.EnrollmentTuition, version: version.id,
	}

	switch {
	case a.Refused():
		line.State = stateRefused
	case version.MonthlyDue == dueAtEnd && s.today().Before(to):
		line.State = stateWaiting
	}

	return line
}

// revisionOf tells two drafts of a month apart.
func revisionOf(view monthView) (string, error) {
	text, err := json.Marshal(view.Lines)
	if err != nil {
		return "", fmt.Errorf("encode month: %w", err)
	}

	sum := sha256.Sum256(text)

	return hex.EncodeToString(sum[:16]), nil
}

func (s *Service) handleGetMonth(w http.ResponseWriter, r *http.Request) error {
	first, err := s.parseMonth(r)
	if err != nil {
		return err
	}

	return answer(s, w, r, http.StatusOK, func(ctx context.Context, tx pgx.Tx, member identity.Member) (monthView, error) {
		return s.readMonth(ctx, tx, member.OrganizationID, first)
	})
}

type issueRequest struct {
	Revision string      `json:"revision"`
	DueOn    string      `json:"due_on"`
	Excluded []uuid.UUID `json:"excluded"`
}

func (s *Service) handleIssueMonth(w http.ResponseWriter, r *http.Request) error {
	first, err := s.parseMonth(r)
	if err != nil {
		return err
	}

	request, err := httpapi.ReadJSON[issueRequest](w, r)
	if err != nil {
		return err
	}

	due, err := s.parseDay("due_on", request.DueOn, 0, yearOfDays)
	if err != nil {
		return err
	}

	return answer(s, w, r, http.StatusOK, func(ctx context.Context, tx pgx.Tx, member identity.Member) (monthView, error) {
		if err := learning.Lock(ctx, tx, member.OrganizationID); err != nil {
			return monthView{}, err
		}

		view, err := s.readMonth(ctx, tx, member.OrganizationID, first)
		if err != nil {
			return view, err
		}

		ready := slices.DeleteFunc(slices.Clone(view.Lines), func(line monthLine) bool {
			return line.State != stateReady || slices.Contains(request.Excluded, line.EnrollmentID)
		})

		if view.Revision != request.Revision || len(ready) == 0 {
			return view, errChanged
		}

		if err := issueMonth(ctx, tx, member, first, due, ready); err != nil {
			return view, err
		}

		return s.readMonth(ctx, tx, member.OrganizationID, first)
	})
}

// issueMonth charges lines, and gives each student one statement with all of
// theirs and what they owe from before.
func issueMonth(ctx context.Context, tx pgx.Tx, member identity.Member, first, due time.Time, lines []monthLine) error {
	periods := map[uuid.UUID]*uuid.UUID{}
	statements := map[uuid.UUID]*statement{}
	students := []uuid.UUID{}

	for _, line := range lines {
		of := line.enrollment

		if periods[of.BranchID] == nil {
			period, err := openPeriod(ctx, tx, member.OrganizationID, of.BranchID, first)
			if err != nil {
				return err
			}

			periods[of.BranchID] = &period
		}

		id, err := insertCharge(ctx, tx, member, newCharge{
			enrollment: of, version: line.version, calculation: line.Calculation, dueOn: due, period: periods[of.BranchID],
			sourceKey: fmt.Sprintf("monthly:%s:%s", line.EnrollmentID, first.Format(monthOnly)),
		})
		if err != nil {
			return err
		}

		if statements[of.ID] == nil {
			statements[of.ID] = &statement{
				branch: of.BranchID, student: of.ID, period: periods[of.BranchID], issueKey: "month:" + id.String(), dueOn: due,
			}
			students = append(students, of.ID)
		}

		statements[of.ID].items = append(statements[of.ID].items, statementItem{id, line.Calculation.Amount})
	}

	if err := addOlderDebts(ctx, tx, member.OrganizationID, due, students, statements); err != nil {
		return err
	}

	for _, id := range students {
		if err := insertStatement(ctx, tx, member, *statements[id]); err != nil {
			return err
		}
	}

	return nil
}

// addOlderDebts puts what each student still owes, and is due by then, on their statement.
func addOlderDebts(
	ctx context.Context, tx pgx.Tx, orgID uuid.UUID, due time.Time, students []uuid.UUID, statements map[uuid.UUID]*statement,
) error {
	charges, err := readCharges(ctx, tx, orgID, chargeFilter{students: students})
	if err != nil {
		return err
	}

	for _, c := range charges {
		of := statements[c.studentID]
		added := slices.ContainsFunc(of.items, func(item statementItem) bool { return item.charge == c.ID })

		if c.owed() > 0 && c.dueOn <= dayOf(due) && !added {
			of.items = append(of.items, statementItem{c.ID, c.owed()})
		}
	}

	return nil
}

func openPeriod(ctx context.Context, tx pgx.Tx, orgID, branchID uuid.UUID, first time.Time) (uuid.UUID, error) {
	var id uuid.UUID

	if err := tx.QueryRow(ctx, `
		INSERT INTO finance.billing_periods (organization_id, branch_id, month, status) VALUES ($1, $2, $3, 'ISSUED')
		ON CONFLICT (organization_id, branch_id, month) DO UPDATE SET status = 'ISSUED' RETURNING id`,
		orgID, branchID, first).Scan(&id); err != nil {
		return id, fmt.Errorf("open billing period: %w", err)
	}

	return id, nil
}

// changedCharge is an issued month that would cost something else today (ATT-03).
type changedCharge struct {
	learning.StudentName

	ChargeID  uuid.UUID   `json:"charge_id"`
	ClassName string      `json:"class_name"`
	Month     string      `json:"month"`
	Before    Calculation `json:"before"`
	After     Calculation `json:"after"`

	charge charge
}

// readChanges computes the issued months of accounts again. The caller has
// called extendMonths before it read the accounts.
func (s *Service) readChanges(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, accounts []account) ([]changedCharge, error) {
	now := monthStart(s.today())
	from := now.AddDate(0, -monthsBack, 0)
	byID := make(map[uuid.UUID]account, len(accounts))
	ids := make([]uuid.UUID, len(accounts))

	for i, a := range accounts {
		byID[a.EnrollmentID], ids[i] = a, a.EnrollmentID
	}

	charges, err := readCharges(ctx, tx, orgID, chargeFilter{enrollments: ids, kind: methodMonthly, from: from})
	if err != nil {
		return nil, err
	}

	planned, err := readLessons(ctx, tx, orgID, from, lastDayOf(now.AddDate(0, 1, 0)))
	if err != nil {
		return nil, err
	}

	changed := []changedCharge{}

	for _, c := range charges {
		a := byID[c.enrollmentID]

		if after := planned.calculate(c.calculation, a.ClassID, a.EnrollmentID, c.month); after.Amount != c.price() && (c.declined == nil || *c.declined != after.Amount) {
			before := c.calculation
			before.Amount = c.price()
			changed = append(changed, changedCharge{
				StudentName: a.StudentName, ChargeID: c.ID, ClassName: a.ClassName, Month: c.month, Before: before, After: after, charge: c,
			})
		}
	}

	return changed, nil
}

// extendMonths makes sure that the lessons of every month that can be issued
// exist: a new schedule leaves them to be planned again.
func (s *Service) extendMonths(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) error {
	return learning.ExtendLessons(ctx, tx, orgID, lastDayOf(monthStart(s.today()).AddDate(0, 1, 0)))
}

type recalculation struct {
	Amount int64 `json:"amount"`
	Apply  bool  `json:"apply"`
}

func (s *Service) handleRecalculate(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "chargeId")
	if err != nil {
		return err
	}

	request, err := httpapi.ReadJSON[recalculation](w, r)
	if err != nil {
		return err
	}

	return answer(s, w, r, http.StatusOK, func(ctx context.Context, tx pgx.Tx, member identity.Member) (studentTuition, error) {
		c, err := lockCharge(ctx, tx, member.OrganizationID, id)
		if err != nil {
			return studentTuition{}, err
		}

		if err := s.extendMonths(ctx, tx, member.OrganizationID); err != nil {
			return studentTuition{}, err
		}

		accounts, err := s.readAccounts(ctx, tx, member.OrganizationID, learning.EnrollmentFilter{IDs: []uuid.UUID{c.enrollmentID}})
		if err != nil {
			return studentTuition{}, err
		}

		changed, err := s.readChanges(ctx, tx, member.OrganizationID, accounts)
		if err != nil {
			return studentTuition{}, err
		}

		at := slices.IndexFunc(changed, func(one changedCharge) bool { return one.ChargeID == id })
		if at < 0 || changed[at].After.Amount != request.Amount {
			return studentTuition{}, errChanged
		}

		if err := changed[at].decide(ctx, tx, member, request.Apply); err != nil {
			return studentTuition{}, err
		}

		return s.readStudent(ctx, tx, member.OrganizationID, c.studentID)
	})
}

// decide charges the new amount, or keeps the old one and stops reporting this difference.
func (d changedCharge) decide(ctx context.Context, tx pgx.Tx, member identity.Member, apply bool) error {
	if !apply {
		return d.decline(ctx, tx, member)
	}

	agreed, err := d.charge.agreed(ctx, tx, member.OrganizationID)
	if err != nil {
		return err
	}

	counted := d.After.Attends
	if d.After.ReducesExcused {
		counted -= d.After.Excused
	}

	if err := d.charge.apply(ctx, tx, member, change{
		by:       max(d.After.Amount+agreed, 0) - d.charge.cost(),
		reprices: d.After.Amount - d.charge.price(), credit: creditAdjustment,
		reason: fmt.Sprintf("Tính lại theo buổi học: %d trên %d buổi", counted, d.After.Lessons),
	}); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `UPDATE finance.receivables SET calculation = $3, declined_amount = NULL WHERE organization_id = $1 AND id = $2`,
		member.OrganizationID, d.ChargeID, d.After); err != nil {
		return fmt.Errorf("update calculation: %w", err)
	}

	return nil
}

func (d changedCharge) decline(ctx context.Context, tx pgx.Tx, member identity.Member) error {
	if _, err := tx.Exec(ctx, `UPDATE finance.receivables SET declined_amount = $3 WHERE organization_id = $1 AND id = $2`,
		member.OrganizationID, d.ChargeID, d.After.Amount); err != nil {
		return fmt.Errorf("decline recalculation: %w", err)
	}

	return audit.Record(ctx, tx, audit.Entry{
		Action: "tuition.keep", EntityType: entityCharge, EntityID: d.ChargeID, After: map[string]int64{"declined": d.After.Amount},
	})
}
