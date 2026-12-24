package learning

import (
	"context"
	_ "embed"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	consentPurpose = "TUITION_AND_CLASSES"
	// Raise it with every change to the text: a consent refers to the exact
	// text that the parent agreed to, kept in the organization's consent_forms.
	consentFormVersion = 1
)

//go:embed consent_form_v1.txt
var consentFormBody string

type consentForm struct {
	Version int    `json:"version"`
	Purpose string `json:"purpose"`
	Body    string `json:"body"`
}

func currentConsentForm() consentForm {
	return consentForm{Version: consentFormVersion, Purpose: consentPurpose, Body: consentFormBody}
}

// storedConsentForm returns the ID of the organization's copy of the current
// form, and makes that copy at first use.
func storedConsentForm(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) (uuid.UUID, error) {
	form := currentConsentForm()

	if _, err := tx.Exec(ctx, `
		INSERT INTO learning.consent_forms (organization_id, version, purpose, body) VALUES ($1, $2, $3, $4)
		ON CONFLICT (organization_id, purpose, version) DO NOTHING`, orgID, form.Version, form.Purpose, form.Body); err != nil {
		return uuid.Nil, fmt.Errorf("store consent form: %w", err)
	}

	var id uuid.UUID
	if err := tx.QueryRow(ctx,
		`SELECT id FROM learning.consent_forms WHERE organization_id = $1 AND purpose = $2 AND version = $3`,
		orgID, form.Purpose, form.Version).Scan(&id); err != nil {
		return uuid.Nil, fmt.Errorf("find consent form: %w", err)
	}

	return id, nil
}
