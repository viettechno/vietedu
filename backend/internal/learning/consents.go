package learning

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/platform/audit"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/platform/textinput"
)

const (
	consentPending   = "PENDING"
	consentGranted   = "GRANTED"
	consentDeclined  = "DECLINED"
	consentWithdrawn = "WITHDRAWN"

	methodPaper   = "PAPER"
	methodMessage = "MESSAGE"

	maxEvidence = 500
)

// consentOf is the current answer of the guardians of a student, the row of
// learning.students called alias. An erased student counts as withdrawn, which
// stops everything new.
func consentOf(alias string) string {
	return `CASE WHEN ` + alias + `.erased_at IS NOT NULL THEN 'WITHDRAWN' ELSE coalesce((
		SELECT c.decision FROM learning.consent_records c
		JOIN learning.consent_forms f ON f.organization_id = c.organization_id AND f.id = c.form_id
		WHERE c.organization_id = ` + alias + `.organization_id AND c.student_id = ` + alias + `.id AND f.purpose = '` + consentPurpose + `'
		ORDER BY c.decided_at DESC, c.recorded_at DESC, c.id DESC LIMIT 1), 'PENDING') END`
}

// consentStops reports whether an answer stops new attendance and charges (CON-04). No
// answer yet only warns.
func consentStops(answer string) bool { return answer == consentDeclined || answer == consentWithdrawn }

type consentRecord struct {
	ID           uuid.UUID `json:"id"`
	GuardianName string    `json:"guardian_name"`
	Relation     string    `json:"relation"`
	Decision     string    `json:"decision"`
	Method       string    `json:"method"`
	EvidenceNote string    `json:"evidence_note"`
	DecidedOn    string    `json:"decided_on"`
	RecordedAt   time.Time `json:"recorded_at"`
	RecordedBy   string    `json:"recorded_by"`
	FormVersion  int       `json:"form_version"`

	recorder *uuid.UUID
}

func readConsents(ctx context.Context, tx pgx.Tx, orgID, studentID uuid.UUID) ([]consentRecord, error) {
	rows, err := tx.Query(ctx, `
		SELECT c.id, c.guardian_name, c.relation, c.decision, c.method, coalesce(c.evidence_note, ''),
			to_char(c.decided_at AT TIME ZONE 'Asia/Ho_Chi_Minh', 'YYYY-MM-DD'), c.recorded_at, c.recorded_by, f.version
		FROM learning.consent_records c
		JOIN learning.consent_forms f ON f.organization_id = c.organization_id AND f.id = c.form_id
		WHERE c.organization_id = $1 AND c.student_id = $2 AND f.purpose = $3
		ORDER BY c.decided_at DESC, c.recorded_at DESC, c.id DESC`, orgID, studentID, consentPurpose)
	if err != nil {
		return nil, fmt.Errorf("read consents: %w", err)
	}

	users := []uuid.UUID{}

	records, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (consentRecord, error) {
		var c consentRecord

		err := row.Scan(&c.ID, &c.GuardianName, &c.Relation, &c.Decision, &c.Method, &c.EvidenceNote,
			&c.DecidedOn, &c.RecordedAt, &c.recorder, &c.FormVersion)
		if c.recorder != nil {
			users = append(users, *c.recorder)
		}

		return c, err
	})
	if err != nil {
		return nil, fmt.Errorf("read consents: %w", err)
	}

	names, err := identity.DisplayNames(ctx, tx, users)
	if err != nil {
		return nil, err
	}

	for i, c := range records {
		if c.recorder != nil {
			records[i].RecordedBy = names[*c.recorder]
		}
	}

	return records, nil
}

type consentInput struct {
	GuardianID   uuid.UUID `json:"guardian_id"`
	Decision     string    `json:"decision"`
	Method       string    `json:"method"`
	DecidedOn    string    `json:"decided_on"`
	EvidenceNote string    `json:"evidence_note"`
	FormVersion  int       `json:"form_version"`
}

func (s *Service) cleanConsent(input consentInput) (consentInput, error) {
	switch input.Decision {
	case consentGranted, consentDeclined, consentWithdrawn:
	default:
		return input, httpapi.ErrInvalidRequest.On("decision")
	}

	if input.Method != methodPaper && input.Method != methodMessage {
		return input, httpapi.ErrInvalidRequest.On("method")
	}

	if input.FormVersion != consentFormVersion {
		return input, httpapi.ErrInvalidRequest.On("form_version")
	}

	if input.DecidedOn == "" {
		return input, httpapi.ErrRequired.On("decided_on")
	}

	if _, err := s.parseDate("decided_on", input.DecidedOn); err != nil {
		return input, err
	}

	var err error

	input.EvidenceNote, err = textinput.Line("evidence_note", input.EvidenceNote, maxEvidence)

	return input, err
}

func (s *Service) handleRecordConsent(w http.ResponseWriter, r *http.Request) error {
	request, err := httpapi.ReadJSON[consentInput](w, r)
	if err != nil {
		return err
	}

	if request, err = s.cleanConsent(request); err != nil {
		return err
	}

	return s.changeStudent(w, r, http.StatusCreated, func(tx pgx.Tx, member identity.Member, studentID uuid.UUID) error {
		return storeConsent(r.Context(), tx, member, studentID, request)
	})
}

// storeConsent adds a checked answer. Records are never changed or deleted, except
// that erasing a student takes the names out. The latest one counts. The caller has locked the student.
//
// A refusal stops new attendance and new charges (CON-04). Both read the current
// answer under the same lock.
func storeConsent(ctx context.Context, tx pgx.Tx, member identity.Member, studentID uuid.UUID, input consentInput) error {
	var answering guardianInput

	err := tx.QueryRow(ctx, `
		SELECT g.full_name, l.relation FROM learning.guardian_links l
		JOIN learning.guardians g ON g.organization_id = l.organization_id AND g.id = l.guardian_id
		WHERE l.organization_id = $1 AND l.student_id = $2 AND l.guardian_id = $3`,
		member.OrganizationID, studentID, input.GuardianID).Scan(&answering.FullName, &answering.Relation)

	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return httpapi.ErrInvalidRequest.On("guardian_id")
	case err != nil:
		return fmt.Errorf("read guardian: %w", err)
	case answering.Relation == relationOther:
		return errConsentParent.On("guardian_id")
	}

	if err := checkConsentOrder(ctx, tx, member.OrganizationID, studentID, input); err != nil {
		return err
	}

	form, err := storedConsentForm(ctx, tx, member.OrganizationID)
	if err != nil {
		return err
	}

	return insertConsent(ctx, tx, member, studentID, form, answering, input)
}

// insertConsent stores an answer whose guardian and order are known to be right.
func insertConsent(ctx context.Context, tx pgx.Tx, member identity.Member, studentID, form uuid.UUID,
	answering guardianInput, input consentInput,
) error {
	var id uuid.UUID

	// clock_timestamp: now() is when the transaction began, before it waited for its turn.
	if err := tx.QueryRow(ctx, `
		INSERT INTO learning.consent_records (organization_id, student_id, guardian_id, form_id, decision, method,
			evidence_note, decided_at, recorded_by, recorded_at, guardian_name, relation)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8::date::timestamp AT TIME ZONE 'Asia/Ho_Chi_Minh', $9, clock_timestamp(), $10, $11)
		RETURNING id`,
		member.OrganizationID, studentID, input.GuardianID, form, input.Decision, input.Method,
		input.EvidenceNote, input.DecidedOn, member.UserID, answering.FullName, answering.Relation).Scan(&id); err != nil {
		return fmt.Errorf("insert consent: %w", err)
	}

	return audit.Record(ctx, tx, audit.Entry{
		Action: "student.consent", EntityType: entityStudent, EntityID: studentID,
		After: map[string]string{"consent_record_id": id.String(), "decision": input.Decision},
	})
}

// checkConsentOrder keeps the latest record the current answer: an older answer
// added later would otherwise be stored without having any effect.
func checkConsentOrder(ctx context.Context, tx pgx.Tx, orgID, studentID uuid.UUID, input consentInput) error {
	records, err := readConsents(ctx, tx, orgID, studentID)
	if err != nil {
		return err
	}

	current := consentPending

	if len(records) > 0 {
		current = records[0].Decision

		if input.DecidedOn < records[0].DecidedOn {
			return errConsentOrder
		}
	}

	granted := current == consentGranted
	if (input.Decision == consentWithdrawn && !granted) || (input.Decision == consentDeclined && granted) {
		return httpapi.ErrConflict.On("decision")
	}

	return nil
}

func (s *Service) handleConsentForm(w http.ResponseWriter, r *http.Request) error {
	if err := s.inOrg(r, identity.StudentViewOwn, func(pgx.Tx, identity.Member) error { return nil }); err != nil {
		return err
	}

	httpapi.WriteJSON(w, http.StatusOK, currentConsentForm())

	return nil
}
