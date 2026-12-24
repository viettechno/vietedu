package learning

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

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/platform/audit"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/platform/textinput"
)

const (
	relationMother   = "MOTHER"
	relationFather   = "FATHER"
	relationGuardian = "GUARDIAN"
	relationOther    = "OTHER"
)

type guardian struct {
	ID            uuid.UUID `json:"id"`
	FullName      string    `json:"full_name"`
	Relation      string    `json:"relation"`
	Phone         string    `json:"phone"`
	Email         string    `json:"email"`
	OtherStudents int       `json:"other_students"`

	Access          string `json:"access"`
	InviteExpiresAt string `json:"invite_expires_at"`
	AccountName     string `json:"account_name"`
	SiblingAccess   bool   `json:"sibling_access"`

	account *uuid.UUID
}

// attachGuardians fills in the guardians of students. Only a member who sees
// every student is told how many others share a guardian.
func attachGuardians(ctx context.Context, tx pgx.Tx, member identity.Member, students []studentSummary) error {
	index, ids := map[uuid.UUID]int{}, make([]uuid.UUID, 0, len(students))
	for i, s := range students {
		index[s.ID], ids = i, append(ids, s.ID)
	}

	rows, err := tx.Query(ctx, `
		SELECT l.student_id, g.id, g.full_name, l.relation, coalesce(g.phone, ''), coalesce(g.email, ''),
			CASE WHEN $3 THEN (SELECT count(*) - 1 FROM learning.guardian_links o
				WHERE o.organization_id = l.organization_id AND o.guardian_id = l.guardian_id) ELSE 0 END,
			$3 AND EXISTS (SELECT FROM learning.guardian_links o WHERE o.organization_id = l.organization_id
				AND o.guardian_id = l.guardian_id AND o.student_id <> l.student_id AND o.access_status = 'ACTIVE'),
			CASE WHEN l.access_status = 'INVITED' AND l.invite_expires_at <= now() THEN 'EXPIRED' ELSE l.access_status END,
			l.invite_expires_at, CASE WHEN l.access_status = 'ACTIVE' THEN l.user_id END
		FROM learning.guardian_links l
		JOIN learning.guardians g ON g.organization_id = l.organization_id AND g.id = l.guardian_id
		WHERE l.organization_id = $1 AND l.student_id = ANY ($2) ORDER BY l.id`,
		member.OrganizationID, ids, member.Can(identity.StudentView))
	if err != nil {
		return fmt.Errorf("read guardians: %w", err)
	}

	var (
		studentID uuid.UUID
		g         guardian
		expires   *time.Time
		accounts  []uuid.UUID
	)

	if _, err := pgx.ForEachRow(rows,
		[]any{
			&studentID, &g.ID, &g.FullName, &g.Relation, &g.Phone, &g.Email, &g.OtherStudents, &g.SiblingAccess,
			&g.Access, &expires, &g.account,
		}, func() error {
			g.InviteExpiresAt = ""
			if g.Access == accessInvited {
				g.InviteExpiresAt = expires.UTC().Format(time.RFC3339)
			}

			if g.account != nil {
				accounts = append(accounts, *g.account)
			}

			found := &students[index[studentID]]
			found.Guardians = append(found.Guardians, g)

			return nil
		}); err != nil {
		return fmt.Errorf("read guardians: %w", err)
	}

	names, err := identity.DisplayNames(ctx, tx, accounts)
	if err != nil {
		return err
	}

	for _, found := range students {
		for i, g := range found.Guardians {
			if g.account != nil {
				found.Guardians[i].AccountName = names[*g.account]
			}
		}
	}

	return nil
}

type guardianInput struct {
	FullName string `json:"full_name"`
	Relation string `json:"relation"`
	Phone    string `json:"phone"`
	Email    string `json:"email"`
}

func (g guardianInput) clean() (guardianInput, error) {
	var err error

	if g.FullName, err = textinput.Name(fieldGuardianName, g.FullName); err != nil {
		return g, err
	}

	switch g.Relation {
	case relationMother, relationFather, relationGuardian, relationOther:
	case "":
		return g, httpapi.ErrRequired.On(fieldRelation)
	default:
		return g, httpapi.ErrInvalidRequest.On(fieldRelation)
	}

	g.Phone, g.Email = strings.TrimSpace(g.Phone), strings.TrimSpace(g.Email)
	if g.Phone == "" && g.Email == "" {
		return g, errContactRequired
	}

	if g.Phone != "" {
		if g.Phone, err = textinput.Phone(fieldPhone, g.Phone); err != nil {
			return g, err
		}
	}

	if g.Email != "" {
		if g.Email, err = textinput.Email(fieldEmail, g.Email); err != nil {
			return g, err
		}
	}

	return g, nil
}

// linkGuardian adds a guardian to a student. The same person (name, phone and
// email all equal) entered for a sibling is shared, not copied. The caller
// holds lockStudentList.
func linkGuardian(ctx context.Context, tx pgx.Tx, orgID, studentID uuid.UUID, input guardianInput) (uuid.UUID, error) {
	var id uuid.UUID

	err := tx.QueryRow(ctx, `
		SELECT id FROM learning.guardians
		WHERE organization_id = $1 AND lower(full_name) = lower($2)
		  AND (phone = $3 OR ($3 = '' AND phone IS NULL)) AND (email = $4 OR ($4 = '' AND email IS NULL))
		ORDER BY id LIMIT 1`, orgID, input.FullName, input.Phone, input.Email).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `
			INSERT INTO learning.guardians (organization_id, full_name, phone, email)
			VALUES ($1, $2, nullif($3, ''), nullif($4, '')) RETURNING id`,
			orgID, input.FullName, input.Phone, input.Email).Scan(&id)
	}

	if err != nil {
		return uuid.Nil, fmt.Errorf("store guardian: %w", err)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO learning.guardian_links (organization_id, student_id, guardian_id, relation) VALUES ($1, $2, $3, $4)`,
		orgID, studentID, id, input.Relation)
	if violates(err, "guardian_links_organization_id_student_id_guardian_id_key") {
		return uuid.Nil, httpapi.ErrConflict
	}

	if err != nil {
		return uuid.Nil, fmt.Errorf("link guardian: %w", err)
	}

	return id, nil
}

// guardianAudit names the guardian without repeating their details.
func guardianAudit(ctx context.Context, tx pgx.Tx, action string, studentID, guardianID uuid.UUID) error {
	return audit.Record(ctx, tx, audit.Entry{
		Action: action, EntityType: entityStudent, EntityID: studentID, After: map[string]uuid.UUID{"guardian_id": guardianID},
	})
}

func (s *Service) handleAddGuardian(w http.ResponseWriter, r *http.Request) error {
	request, err := httpapi.ReadJSON[guardianInput](w, r)
	if err != nil {
		return err
	}

	if request, err = request.clean(); err != nil {
		return err
	}

	return s.changeStudent(w, r, http.StatusCreated, func(tx pgx.Tx, member identity.Member, studentID uuid.UUID) error {
		if err := lockStudentList(r.Context(), tx, member.OrganizationID); err != nil {
			return err
		}

		id, err := linkGuardian(r.Context(), tx, member.OrganizationID, studentID, request)
		if err != nil {
			return err
		}

		return guardianAudit(r.Context(), tx, "student.guardian_add", studentID, id)
	})
}

type guardianChange struct {
	FullName *string `json:"full_name"`
	Relation *string `json:"relation"`
	Phone    *string `json:"phone"`
	Email    *string `json:"email"`
}

func (s *Service) handleUpdateGuardian(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "guardianId")
	if err != nil {
		return err
	}

	request, err := httpapi.ReadJSON[guardianChange](w, r)
	if err != nil {
		return err
	}

	return s.changeStudent(w, r, http.StatusOK, func(tx pgx.Tx, member identity.Member, studentID uuid.UUID) error {
		return updateGuardian(r.Context(), tx, member, studentID, id, request)
	})
}

func updateGuardian(ctx context.Context, tx pgx.Tx, member identity.Member, studentID, id uuid.UUID, change guardianChange) error {
	// linkGuardian could be giving this contact to a sibling right now.
	if err := lockStudentList(ctx, tx, member.OrganizationID); err != nil {
		return err
	}

	current, err := readStudent(ctx, tx, member, studentID)
	if err != nil {
		return err
	}

	at := slices.IndexFunc(current.Guardians, func(g guardian) bool { return g.ID == id })
	if at < 0 {
		return httpapi.ErrNotFound
	}

	stored := current.Guardians[at]
	after := guardianInput{FullName: stored.FullName, Relation: stored.Relation, Phone: stored.Phone, Email: stored.Email}

	for value, into := range map[*string]*string{
		change.FullName: &after.FullName, change.Relation: &after.Relation, change.Phone: &after.Phone, change.Email: &after.Email,
	} {
		if value != nil {
			*into = *value
		}
	}

	if after, err = after.clean(); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE learning.guardian_links SET relation = $4
		WHERE organization_id = $1 AND student_id = $2 AND guardian_id = $3`,
		member.OrganizationID, studentID, id, after.Relation); err != nil {
		return fmt.Errorf("update guardian link: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE learning.guardians SET full_name = $3, phone = nullif($4, ''), email = nullif($5, '')
		WHERE organization_id = $1 AND id = $2`,
		member.OrganizationID, id, after.FullName, after.Phone, after.Email); err != nil {
		return fmt.Errorf("update guardian: %w", err)
	}

	return guardianAudit(ctx, tx, "student.guardian_update", studentID, id)
}

func (s *Service) handleRemoveGuardian(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "guardianId")
	if err != nil {
		return err
	}

	return s.changeStudent(w, r, http.StatusOK, func(tx pgx.Tx, member identity.Member, studentID uuid.UUID) error {
		return removeGuardian(r.Context(), tx, member.OrganizationID, studentID, id)
	})
}

func removeGuardian(ctx context.Context, tx pgx.Tx, orgID, studentID, id uuid.UUID) error {
	// Before looking for other links: a sibling could be given this guardian meanwhile.
	if err := lockStudentList(ctx, tx, orgID); err != nil {
		return err
	}

	var linked, only, consented bool

	if err := tx.QueryRow(ctx, `
		SELECT coalesce(bool_or(guardian_id = $3), false), count(*) = 1,
			EXISTS (SELECT FROM learning.consent_records WHERE organization_id = $1 AND student_id = $2 AND guardian_id = $3)
		FROM learning.guardian_links WHERE organization_id = $1 AND student_id = $2`, orgID, studentID, id).
		Scan(&linked, &only, &consented); err != nil {
		return fmt.Errorf("read guardian links: %w", err)
	}

	switch {
	case !linked:
		return httpapi.ErrNotFound
	case consented:
		return errGuardianConsent
	case only:
		return errLastGuardian
	}

	// The account may see the student through another contact as well.
	if err := endAccount(ctx, tx, orgID, studentID, id); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `
		DELETE FROM learning.guardian_links WHERE organization_id = $1 AND student_id = $2 AND guardian_id = $3`,
		orgID, studentID, id); err != nil {
		return fmt.Errorf("unlink guardian: %w", err)
	}

	// Nobody would see the contact any more, so do not keep it.
	if _, err := tx.Exec(ctx, `
		DELETE FROM learning.guardians g WHERE organization_id = $1 AND id = $2
		  AND NOT EXISTS (SELECT FROM learning.guardian_links WHERE organization_id = $1 AND guardian_id = $2)
		  AND NOT EXISTS (SELECT FROM learning.consent_records WHERE organization_id = $1 AND guardian_id = $2)`,
		orgID, id); err != nil {
		return fmt.Errorf("delete guardian: %w", err)
	}

	return guardianAudit(ctx, tx, "student.guardian_remove", studentID, id)
}
