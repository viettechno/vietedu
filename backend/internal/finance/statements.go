package finance

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"rsc.io/qr"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/learning"
	"github.com/viettechno/vietedu/backend/internal/notify"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/platform/vietqr"
)

// standing is where the payments of a student are at.
type standing struct {
	balances

	payments int64 // recorded, whatever became of them, and refunds
	pending  int64 // the amount that nobody has confirmed yet
}

// revision changes with everything that recording a payment depends on, so that
// a second press, or a second person, does not record the same money again.
func (s standing) revision() string { return fmt.Sprintf("%d-%d-%d", s.payments, s.Owed, s.Credit) }

// late is what is overdue, unless credit or money that waits to be confirmed
// covers it: then the center has something to do, not the parent.
func (s standing) late() int64 {
	if s.Overdue <= s.Credit+s.pending {
		return 0
	}

	return s.Overdue
}

// Overdue returns what is overdue of those students who should be asked for it.
func (s *Service) Overdue(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, students []uuid.UUID) (map[uuid.UUID]int64, error) {
	if len(students) == 0 {
		return nil, nil //nolint:nilnil // Nobody owes anything.
	}

	standings, err := s.readStandings(ctx, tx, orgID, students)
	if err != nil {
		return nil, err
	}

	overdue := map[uuid.UUID]int64{}

	for id, one := range standings {
		if late := one.late(); late > 0 {
			overdue[id] = late
		}
	}

	return overdue, nil
}

// readStandings returns where some students are at, or with nil everyone.
func (s *Service) readStandings(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, students []uuid.UUID) (map[uuid.UUID]standing, error) {
	debts, err := s.readDebts(ctx, tx, orgID, students)
	if err != nil {
		return nil, err
	}

	found := make(map[uuid.UUID]standing, len(debts))
	for id, one := range debts {
		found[id] = standing{balances: one.balances}
	}

	rows, err := tx.Query(ctx, `
		SELECT student_id, count(*), coalesce(sum(pending), 0)::bigint
		FROM (
			SELECT student_id, CASE WHEN status = 'PENDING' THEN amount ELSE 0 END AS pending FROM finance.payments WHERE organization_id = $1
			UNION ALL
			SELECT student_id, 0 FROM finance.refunds WHERE organization_id = $1) m
		WHERE $2::uuid[] IS NULL OR student_id = ANY ($2) GROUP BY 1`, orgID, students)
	if err != nil {
		return nil, fmt.Errorf("count payments: %w", err)
	}

	var (
		id             uuid.UUID
		count, pending int64
	)

	if _, err := pgx.ForEachRow(rows, []any{&id, &count, &pending}, func() error {
		one := found[id]
		one.payments, one.pending = count, pending
		found[id] = one

		return nil
	}); err != nil {
		return nil, fmt.Errorf("count payments: %w", err)
	}

	return found, nil
}

type owedCharge struct {
	ClassName   string      `json:"class_name"`
	Month       string      `json:"month"`
	Calculation Calculation `json:"calculation"`
	Owed        int64       `json:"owed"`
	DueOn       string      `json:"due_on"`
}

// name is what a parent reads.
func (c owedCharge) name() string {
	name := "Học phí khóa"

	switch {
	case c.Calculation.Method == methodOpening && c.Calculation.Note != "":
		return "Nợ cũ (" + c.Calculation.Note + ")"
	case c.Calculation.Method == methodOpening:
		return "Nợ cũ"
	case c.Month != "":
		year, month, _ := strings.Cut(c.Month, "-")
		name = "Học phí tháng " + strings.TrimPrefix(month, "0") + "/" + year
	case c.Calculation.Method == methodPackage:
		name = fmt.Sprintf("Gói %d buổi", c.Calculation.Sessions)
	case c.Calculation.Installments > 1:
		name = fmt.Sprintf("Học phí khóa đợt %d/%d", c.Calculation.Installment, c.Calculation.Installments)
	}

	return name + ", lớp " + c.ClassName
}

// openStatement is a statement with something left to pay. A charge that is on
// several statements counts on the latest one only, so nobody is asked twice.
type openStatement struct {
	learning.StudentName

	ID         uuid.UUID    `json:"id"`
	RefCode    string       `json:"ref_code"`
	DueOn      string       `json:"due_on"`
	Overdue    int64        `json:"overdue"`
	Owed       int64        `json:"owed"`
	Charges    []owedCharge `json:"charges"`
	Pending    int64        `json:"pending"`
	Credit     int64        `json:"credit"`
	RemindedAt string       `json:"reminded_at"`
	Revision   string       `json:"revision"`
}

type askedOn struct {
	statement      uuid.UUID
	refCode, dueOn string
}

// readAskedOn returns the latest statement that each charge is on.
func readAskedOn(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, charges []charge) (map[uuid.UUID]askedOn, error) {
	ids := make([]uuid.UUID, len(charges))
	for i, c := range charges {
		ids[i] = c.ID
	}

	rows, err := tx.Query(ctx, `
		SELECT DISTINCT ON (i.receivable_id) i.receivable_id, s.id, s.ref_code, to_char(s.due_on, 'YYYY-MM-DD')
		FROM finance.statement_items i
		JOIN finance.tuition_statements s ON s.organization_id = i.organization_id AND s.id = i.statement_id
		WHERE i.organization_id = $1 AND i.receivable_id = ANY ($2)
		ORDER BY i.receivable_id, s.issued_at DESC, s.id DESC`, orgID, ids)
	if err != nil {
		return nil, fmt.Errorf("find statements: %w", err)
	}

	found := map[uuid.UUID]askedOn{}

	var (
		id uuid.UUID
		on askedOn
	)

	if _, err := pgx.ForEachRow(rows, []any{&id, &on.statement, &on.refCode, &on.dueOn}, func() error {
		found[id] = on

		return nil
	}); err != nil {
		return nil, fmt.Errorf("find statements: %w", err)
	}

	return found, nil
}

// readOpen lists the statements that one student, or everyone, still has to
// pay: by the name of the student, and the earliest due first.
func (s *Service) readOpen(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, student *uuid.UUID) ([]openStatement, error) {
	filter := chargeFilter{open: true}
	if student != nil {
		filter.students = []uuid.UUID{*student}
	}

	// Before the charges: a payment that comes in between then makes the revision
	// too old, which is refused, and never newer than the amounts next to it.
	standings, err := s.readStandings(ctx, tx, orgID, filter.students)
	if err != nil {
		return nil, err
	}

	charges, err := readCharges(ctx, tx, orgID, filter)
	if err != nil {
		return nil, err
	}

	asked, err := readAskedOn(ctx, tx, orgID, charges)
	if err != nil {
		return nil, err
	}

	enrollments := make([]uuid.UUID, len(charges))
	for i, c := range charges {
		enrollments[i] = c.enrollmentID
	}

	classes, err := learning.ClassNamesOf(ctx, tx, orgID, enrollments)
	if err != nil {
		return nil, err
	}

	today := dayOf(s.today())
	open := map[uuid.UUID]*openStatement{}
	students, ids := []uuid.UUID{}, []uuid.UUID{}

	for _, c := range charges {
		on, ok := asked[c.ID]
		if !ok {
			continue
		}

		of := open[on.statement]
		if of == nil {
			of = &openStatement{ID: on.statement, RefCode: on.refCode, DueOn: on.dueOn}
			of.StudentName.ID = c.studentID
			open[on.statement] = of

			students, ids = append(students, c.studentID), append(ids, on.statement)
		}

		of.Owed += c.owed()
		of.Charges = append(of.Charges, owedCharge{classes[c.enrollmentID], c.month, c.calculation, c.owed(), c.dueOn})

		if c.dueOn < today {
			of.Overdue += c.owed()
		}
	}

	names, err := learning.StudentNames(ctx, tx, orgID, students)
	if err != nil {
		return nil, err
	}

	reminded, err := notify.LastOpened(ctx, tx, orgID, ids)
	if err != nil {
		return nil, err
	}

	return sortOpen(open, names, standings, reminded), nil
}

func sortOpen(
	open map[uuid.UUID]*openStatement, names []learning.StudentName, standings map[uuid.UUID]standing, reminded map[uuid.UUID]time.Time,
) []openStatement {
	byStudent := map[uuid.UUID][]openStatement{}

	for id, of := range open {
		student := of.StudentName.ID
		is := standings[student]
		of.Pending, of.Credit, of.Revision = is.pending, is.Credit, is.revision()

		if at, ok := reminded[id]; ok {
			of.RemindedAt = at.Format(time.RFC3339)
		}

		byStudent[student] = append(byStudent[student], *of)
	}

	sorted := make([]openStatement, 0, len(open))

	for _, name := range names {
		of := byStudent[name.ID]
		slices.SortFunc(of, func(a, b openStatement) int {
			return strings.Compare(a.DueOn+a.ID.String(), b.DueOn+b.ID.String())
		})

		for _, one := range of {
			one.StudentName = name
			sorted = append(sorted, one)
		}
	}

	return sorted
}

type openList struct {
	Statements []openStatement `json:"statements"`
}

func (s *Service) handleListOpen(w http.ResponseWriter, r *http.Request) error {
	return answerFor(s, w, r, http.StatusOK, identity.PaymentRecord,
		func(ctx context.Context, tx pgx.Tx, member identity.Member) (openList, error) {
			open, err := s.readOpen(ctx, tx, member.OrganizationID, nil)

			return openList{open}, err
		})
}

// studentOf returns whom a statement was issued to.
func studentOf(ctx context.Context, tx pgx.Tx, orgID, statement uuid.UUID) (student, branch uuid.UUID, err error) {
	err = tx.QueryRow(ctx, `SELECT student_id, branch_id FROM finance.tuition_statements WHERE organization_id = $1 AND id = $2`,
		orgID, statement).Scan(&student, &branch)
	if errors.Is(err, pgx.ErrNoRows) {
		return student, branch, httpapi.ErrNotFound
	}

	if err != nil {
		return student, branch, fmt.Errorf("find statement: %w", err)
	}

	return student, branch, nil
}

// findOpen returns one statement, if something on it is left to pay.
func (s *Service) findOpen(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID) (openStatement, error) {
	student, _, err := studentOf(ctx, tx, orgID, id)
	if err != nil {
		return openStatement{}, err
	}

	open, err := s.readOpen(ctx, tx, orgID, &student)
	if err != nil {
		return openStatement{}, err
	}

	at := slices.IndexFunc(open, func(one openStatement) bool { return one.ID == id })
	if at < 0 {
		return openStatement{}, errChanged
	}

	return open[at], nil
}

type reminder struct {
	Statement openStatement `json:"statement"`
	Text      string        `json:"text"`
	Account   *bankAccount  `json:"account"`
	QRContent string        `json:"qr_content"`
	QRImage   []byte        `json:"qr_png"` // JSON holds it as base64
}

// transferCode returns the VietQR code that pays what is left of a statement, as
// text and as a PNG image.
func transferCode(account bankAccount, of openStatement) (string, []byte, error) {
	content := vietqr.Transfer{
		BankBIN: account.BankBIN, Account: account.Number, Amount: of.Owed, Message: of.RefCode,
	}.Content()

	code, err := qr.Encode(content, qr.M)
	if err != nil {
		return "", nil, fmt.Errorf("encode QR code: %w", err)
	}

	return content, code.PNG(), nil
}

// draft writes the message and the code for what is owed right now (REM-01).
func (s *Service) draft(of openStatement, center string, account *bankAccount) (reminder, error) {
	found := reminder{Statement: of, Account: account, QRImage: []byte{}}

	due, err := time.ParseInLocation(time.DateOnly, of.DueOn, vietnam)
	if err != nil {
		return found, fmt.Errorf("read due date: %w", err)
	}

	message := notify.Reminder{
		Center: center, Student: of.FullName, Total: of.Owed, DueOn: due, Overdue: due.Before(s.today()), RefCode: of.RefCode,
	}
	for _, c := range of.Charges {
		message.Items = append(message.Items, notify.ReminderItem{Name: c.name(), Amount: c.Owed})
	}

	if account != nil {
		message.To = &notify.BankAccount{Bank: account.BankName, Number: account.Number, Holder: account.Holder}

		if found.QRContent, found.QRImage, err = transferCode(*account, of); err != nil {
			return found, err
		}
	}

	found.Text = message.Text()

	return found, nil
}

func (s *Service) handleDraftReminder(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "statementId")
	if err != nil {
		return err
	}

	return answerFor(s, w, r, http.StatusOK, identity.PaymentRecord,
		func(ctx context.Context, tx pgx.Tx, member identity.Member) (reminder, error) {
			of, err := s.findOpen(ctx, tx, member.OrganizationID, id)
			if err != nil {
				return reminder{}, err
			}

			center, err := identity.OrganizationName(ctx, tx, member.OrganizationID)
			if err != nil {
				return reminder{}, err
			}

			account, err := readBankAccount(ctx, tx, member.OrganizationID)
			if err != nil {
				return reminder{}, err
			}

			return s.draft(of, center, account)
		})
}

type openedRequest struct {
	Amount int64 `json:"amount"`
}

func (s *Service) handleOpenReminder(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "statementId")
	if err != nil {
		return err
	}

	request, err := httpapi.ReadJSON[openedRequest](w, r)
	if err != nil {
		return err
	}

	return answerFor(s, w, r, http.StatusNoContent, identity.PaymentRecord,
		func(ctx context.Context, tx pgx.Tx, member identity.Member) (struct{}, error) {
			of, err := s.findOpen(ctx, tx, member.OrganizationID, id)
			if err != nil {
				return struct{}{}, err
			}

			if of.Owed != request.Amount {
				return struct{}{}, errChanged
			}

			return struct{}{}, notify.LogOpened(ctx, tx, member.OrganizationID, id, member.UserID, of.Owed)
		})
}
