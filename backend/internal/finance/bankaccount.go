package finance

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/platform/audit"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/platform/textinput"
	"github.com/viettechno/vietedu/backend/internal/platform/vietqr"
)

var (
	errAccountNumber = &httpapi.Error{Status: http.StatusBadRequest, Code: "invalid_account_number", Field: "account_number"}
	accountNumber    = regexp.MustCompile(`^[0-9A-Z]{4,19}$`)
)

// bankAccount is where parents transfer to. The money never passes through VietClass.
type bankAccount struct {
	ID       uuid.UUID `json:"id"`
	BankBIN  string    `json:"bank_bin"`
	BankName string    `json:"bank_name"`
	Number   string    `json:"account_number"`
	Holder   string    `json:"account_holder"`
}

// readBankAccount returns the account in use, or nil.
func readBankAccount(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) (*bankAccount, error) {
	var found bankAccount

	err := tx.QueryRow(ctx, `
		SELECT id, bank_bin, account_number, account_holder FROM finance.payment_accounts
		WHERE organization_id = $1 AND active AND branch_id IS NULL`, orgID).
		Scan(&found.ID, &found.BankBIN, &found.Number, &found.Holder)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // Not having one is no error.
	}

	if err != nil {
		return nil, fmt.Errorf("read payment account: %w", err)
	}

	found.BankName = vietqr.BankName(found.BankBIN)

	return &found, nil
}

type accountSetting struct {
	Account *bankAccount  `json:"account"`
	Banks   []vietqr.Bank `json:"banks"`
}

func readSetting(ctx context.Context, tx pgx.Tx, member identity.Member) (accountSetting, error) {
	account, err := readBankAccount(ctx, tx, member.OrganizationID)

	return accountSetting{account, vietqr.Banks()}, err
}

func (s *Service) handleGetAccount(w http.ResponseWriter, r *http.Request) error {
	return answerFor(s, w, r, http.StatusOK, identity.PaymentRecord, readSetting)
}

type accountRequest struct {
	BankBIN string `json:"bank_bin"`
	Number  string `json:"account_number"`
	Holder  string `json:"account_holder"`
}

// clean checks the account and writes the holder as banking apps show it.
func (a *accountRequest) clean() error {
	if vietqr.BankName(a.BankBIN) == "" {
		return httpapi.ErrInvalidRequest.On("bank_bin")
	}

	a.Number = strings.ToUpper(strings.Join(strings.Fields(a.Number), ""))
	if !accountNumber.MatchString(a.Number) {
		return errAccountNumber
	}

	holder, err := textinput.Name("account_holder", a.Holder)
	a.Holder = strings.ToUpper(textinput.Key(holder))

	return err
}

func (s *Service) handleSetAccount(w http.ResponseWriter, r *http.Request) error {
	request, err := httpapi.ReadJSON[accountRequest](w, r)
	if err != nil {
		return err
	}

	if err := request.clean(); err != nil {
		return err
	}

	return answerFor(s, w, r, http.StatusOK, identity.OrganizationManage,
		func(ctx context.Context, tx pgx.Tx, member identity.Member) (accountSetting, error) {
			if err := setBankAccount(ctx, tx, member.OrganizationID, request); err != nil {
				return accountSetting{}, err
			}

			return readSetting(ctx, tx, member)
		})
}

// setBankAccount puts an account to use instead of the one before, which stays
// in the database: payments and statements of the bank refer to it.
func setBankAccount(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, to accountRequest) error {
	before, err := readBankAccount(ctx, tx, orgID)
	if err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE finance.payment_accounts SET active = false
		WHERE organization_id = $1 AND active AND branch_id IS NULL AND (bank_bin, account_number) <> ($2, $3)`,
		orgID, to.BankBIN, to.Number); err != nil {
		return fmt.Errorf("retire payment account: %w", err)
	}

	var id uuid.UUID

	err = tx.QueryRow(ctx, `
		INSERT INTO finance.payment_accounts (organization_id, bank_bin, account_number, account_holder) VALUES ($1, $2, $3, $4)
		ON CONFLICT (organization_id, bank_bin, account_number) DO UPDATE SET active = true, account_holder = excluded.account_holder
		RETURNING id`, orgID, to.BankBIN, to.Number, to.Holder).Scan(&id)
	if violates(err, "one_payment_account") {
		return httpapi.ErrConflict // Someone else has just set another one.
	}

	if err != nil {
		return fmt.Errorf("set payment account: %w", err)
	}

	// The number is personal data, and is found by the ID.
	entry := audit.Entry{Action: "payment_account.set", EntityType: "payment_account", EntityID: id}
	if before != nil {
		entry.Before = map[string]uuid.UUID{"id": before.ID}
	}

	return audit.Record(ctx, tx, entry)
}
