package finance

import (
	"context"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/learning"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
)

// These are what a parent sees of the tuition of their child. The types name
// every field on purpose, instead of embedding what the staff sees: reasons,
// reminders and names of the staff must not get here by accident.

type childItem struct {
	Name   string `json:"name"`
	Amount int64  `json:"amount"`
}

type childStatement struct {
	ID      uuid.UUID   `json:"id"`
	RefCode string      `json:"ref_code"`
	DueOn   string      `json:"due_on"`
	Overdue int64       `json:"overdue"`
	Owed    int64       `json:"owed"`
	Items   []childItem `json:"items"`
	QRImage []byte      `json:"qr_png"` // JSON holds it as base64
}

type childPackage struct {
	ClassName    string `json:"class_name"`
	SessionsLeft int64  `json:"sessions_left"`
}

type childPayment struct {
	ID         uuid.UUID `json:"id"`
	Amount     int64     `json:"amount"`
	Method     string    `json:"method"`
	Status     string    `json:"status"`
	ReceivedOn string    `json:"received_on"`
	RefCode    string    `json:"ref_code"`
}

type childRefund struct {
	ID         uuid.UUID `json:"id"`
	Amount     int64     `json:"amount"`
	Method     string    `json:"method"`
	RefundedOn string    `json:"refunded_on"`
}

type childTuition struct {
	Owed       int64            `json:"owed"`
	Overdue    int64            `json:"overdue"`
	Credit     int64            `json:"credit"`
	Pending    int64            `json:"pending"`
	Account    *bankAccount     `json:"account"`
	Statements []childStatement `json:"statements"`
	Packages   []childPackage   `json:"packages"`
	Payments   []childPayment   `json:"payments"`
	Refunds    []childRefund    `json:"refunds"`
}

func (s *Service) handleGetChild(w http.ResponseWriter, r *http.Request) error {
	orgID, err := pathID(r, "organizationId")
	if err != nil {
		return err
	}

	studentID, err := pathID(r, "studentId")
	if err != nil {
		return err
	}

	ctx, userID := r.Context(), identity.CurrentUser(r.Context()).ID

	var found childTuition

	if err := s.DB.InOrg(ctx, orgID, userID, func(tx pgx.Tx) error {
		if err := learning.AuthorizeGuardian(ctx, tx, orgID, userID, studentID); err != nil {
			return err
		}

		found, err = s.readChild(ctx, tx, orgID, studentID)

		return err
	}); err != nil {
		return err
	}

	httpapi.WriteJSON(w, http.StatusOK, found)

	return nil
}

func (s *Service) readChild(ctx context.Context, tx pgx.Tx, orgID, studentID uuid.UUID) (childTuition, error) {
	view := childTuition{Statements: []childStatement{}, Packages: []childPackage{}, Payments: []childPayment{}}

	standings, err := s.readStandings(ctx, tx, orgID, []uuid.UUID{studentID})
	if err != nil {
		return view, err
	}

	view.Credit, view.Pending = standings[studentID].Credit, standings[studentID].pending

	if view.Account, err = readBankAccount(ctx, tx, orgID); err != nil {
		return view, err
	}

	open, err := s.readOpen(ctx, tx, orgID, &studentID)
	if err != nil {
		return view, err
	}

	for _, of := range open {
		statement, err := childStatementOf(of, view.Account)
		if err != nil {
			return view, err
		}

		// The total is that of the statements shown, so that a parent can add it up.
		view.Owed += of.Owed
		view.Overdue += of.Overdue
		view.Statements = append(view.Statements, statement)
	}

	accounts, err := s.readAccounts(ctx, tx, orgID, learning.EnrollmentFilter{StudentID: &studentID})
	if err != nil {
		return view, err
	}

	for _, a := range accounts {
		// Someone with a last day ahead still uses up the package until then.
		if !a.Over && a.method() == methodPackage {
			view.Packages = append(view.Packages, childPackage{a.ClassName, a.left()})
		}
	}

	payments, err := readPayments(ctx, tx, identity.Member{OrganizationID: orgID}, paymentFilter{student: &studentID})
	if err != nil {
		return view, err
	}

	for _, p := range payments {
		// Someone entered it by mistake: it was never the parent's money.
		if p.Status != statusRejected {
			view.Payments = append(view.Payments, childPayment{p.ID, p.Amount, p.Method, p.Status, p.ReceivedOn, p.RefCode})
		}
	}

	view.Refunds, err = readChildRefunds(ctx, tx, orgID, studentID)

	return view, err
}

func readChildRefunds(ctx context.Context, tx pgx.Tx, orgID, studentID uuid.UUID) ([]childRefund, error) {
	refunds, err := readRefunds(ctx, tx, orgID, studentID)
	views := []childRefund{}

	for _, one := range refunds {
		// One that was undone never reached the parent.
		if !one.Reversed {
			views = append(views, childRefund{one.ID, one.Amount, one.Method, one.RefundedOn})
		}
	}

	return views, err
}

func childStatementOf(of openStatement, account *bankAccount) (childStatement, error) {
	view := childStatement{
		ID: of.ID, RefCode: of.RefCode, DueOn: of.DueOn, Overdue: of.Overdue, Owed: of.Owed,
		Items: make([]childItem, len(of.Charges)), QRImage: []byte{},
	}

	for i, c := range of.Charges {
		view.Items[i] = childItem{c.name(), c.Owed}
	}

	if account == nil {
		return view, nil
	}

	var err error

	_, view.QRImage, err = transferCode(*account, of)

	return view, err
}
