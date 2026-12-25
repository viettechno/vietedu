package finance

import (
	"context"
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

// methodOpening is the kind of what a student owed before the center used
// VietClass. It has no enrollment, and there is one per student at most, so that
// entering the same list twice cannot double a debt. Later changes are adjustments.
const (
	methodOpening = "OPENING"
	maxNote       = 100
	fieldDebts    = "debts"
)

type openingDebt struct {
	learning.StudentName

	ChargeID uuid.UUID `json:"charge_id"`
	Note     string    `json:"note"`
	Cost     int64     `json:"cost"`
	Owed     int64     `json:"owed"`
	DueOn    string    `json:"due_on"`
}

type openingDebtList struct {
	Debts []openingDebt `json:"debts"`
}

func readOpeningDebts(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) (openingDebtList, error) {
	list := openingDebtList{Debts: []openingDebt{}}

	charges, err := readCharges(ctx, tx, orgID, chargeFilter{kind: methodOpening})
	if err != nil {
		return list, err
	}

	students, of := make([]uuid.UUID, len(charges)), map[uuid.UUID]charge{}
	for i, c := range charges {
		students[i], of[c.studentID] = c.studentID, c
	}

	names, err := learning.StudentNames(ctx, tx, orgID, students)
	if err != nil {
		return list, err
	}

	for _, name := range names {
		c := of[name.ID]
		list.Debts = append(list.Debts, openingDebt{name, c.ID, c.calculation.Note, c.cost(), c.owed(), c.dueOn})
	}

	return list, nil
}

func (s *Service) handleListOpeningDebts(w http.ResponseWriter, r *http.Request) error {
	return answer(s, w, r, http.StatusOK, func(ctx context.Context, tx pgx.Tx, member identity.Member) (openingDebtList, error) {
		return readOpeningDebts(ctx, tx, member.OrganizationID)
	})
}

type openingDebtsRequest struct {
	DueOn string `json:"due_on"`
	Debts []struct {
		StudentID uuid.UUID `json:"student_id"`
		Amount    int64     `json:"amount"`
		Note      string    `json:"note"`
	} `json:"debts"`
}

// check also cleans the notes. What is wrong with one debt is said on the ID of the
// student, so that they can be found in a long list.
func (r openingDebtsRequest) check() error {
	if len(r.Debts) == 0 || len(r.Debts) > maxCharges {
		return httpapi.ErrInvalidRequest.On(fieldDebts)
	}

	seen := map[uuid.UUID]bool{}

	for i := range r.Debts {
		one := &r.Debts[i]
		if seen[one.StudentID] {
			return httpapi.ErrInvalidRequest.On(fieldDebts)
		}

		seen[one.StudentID] = true

		if one.Amount <= 0 || one.Amount > maxAmount {
			return errInvalidAmount.On(one.StudentID.String())
		}

		if one.Note == "" {
			continue
		}

		var err error
		if one.Note, err = textinput.Line(one.StudentID.String(), one.Note, maxNote); err != nil {
			return err
		}
	}

	return nil
}

func (s *Service) handleAddOpeningDebts(w http.ResponseWriter, r *http.Request) error {
	request, err := httpapi.ReadJSON[openingDebtsRequest](w, r)
	if err != nil {
		return err
	}

	if err := request.check(); err != nil {
		return err
	}

	// Old debts are often overdue already.
	due, err := s.parseDay("due_on", request.DueOn, yearOfDays, yearOfDays)
	if err != nil {
		return err
	}

	return answer(s, w, r, http.StatusCreated, func(ctx context.Context, tx pgx.Tx, member identity.Member) (openingDebtList, error) {
		if err := addOpeningDebts(ctx, tx, member, request, due); err != nil {
			return openingDebtList{}, err
		}

		return readOpeningDebts(ctx, tx, member.OrganizationID)
	})
}

// addOpeningDebts adds every debt of request, or none if one of the students
// already has one or may not be charged.
func addOpeningDebts(ctx context.Context, tx pgx.Tx, member identity.Member, request openingDebtsRequest, due time.Time) error {
	orgID := member.OrganizationID

	if err := learning.Lock(ctx, tx, orgID); err != nil {
		return err
	}

	students := make([]uuid.UUID, len(request.Debts))
	for i, one := range request.Debts {
		students[i] = one.StudentID
	}

	names, err := learning.StudentNames(ctx, tx, orgID, students)
	if err != nil {
		return err
	}

	if len(names) != len(students) {
		return httpapi.ErrNotFound
	}

	for _, name := range names {
		if name.Refused() {
			return errConsentRefused.On(name.ID.String()) // No new statements (CON-04).
		}
	}

	had, err := readCharges(ctx, tx, orgID, chargeFilter{students: students, kind: methodOpening})
	if err != nil {
		return err
	}

	if len(had) > 0 {
		return errChanged
	}

	branch, err := identity.DefaultBranch(ctx, tx, orgID)
	if err != nil {
		return err
	}

	for _, one := range request.Debts {
		calculation := Calculation{Method: methodOpening, Price: one.Amount, Note: one.Note, Amount: one.Amount}
		if err := insertOpeningDebt(ctx, tx, member, branch, one.StudentID, calculation, due); err != nil {
			return err
		}
	}

	return nil
}

func insertOpeningDebt(
	ctx context.Context, tx pgx.Tx, member identity.Member, branch, student uuid.UUID, calculation Calculation, due time.Time,
) error {
	key := "opening:" + student.String()

	var id uuid.UUID

	if err := tx.QueryRow(ctx, `
		INSERT INTO finance.receivables (organization_id, branch_id, student_id, kind, source_key, original_amount, calculation, due_on, status)
		VALUES ($1, $2, $3, 'OPENING', $4, $5, $6, $7, 'OPEN') RETURNING id`,
		member.OrganizationID, branch, student, key, calculation.Amount, calculation, due).Scan(&id); err != nil {
		return fmt.Errorf("insert opening debt: %w", err)
	}

	if err := audit.Record(ctx, tx, audit.Entry{
		Action: "tuition.opening", EntityType: entityCharge, EntityID: id, After: map[string]any{fieldAmount: calculation.Amount},
	}); err != nil {
		return err
	}

	return insertStatement(ctx, tx, member, statement{
		branch: branch, student: student, issueKey: key, dueOn: due, items: []statementItem{{id, calculation.Amount}},
	})
}
