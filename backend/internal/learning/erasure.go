package learning

import (
	"context"
	"fmt"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/platform/audit"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/platform/imports"
)

const (
	outcomeDelete    = "DELETE"
	outcomeAnonymize = "ANONYMIZE"

	erasedName = "Học sinh đã xóa"
	erasedNote = "Đã xóa"
)

// erasure is what erasing a student does. Attendance and money stay, because
// others need them (lessons taught, accounts), but no longer tell who it was.
type erasure struct {
	Outcome   string   `json:"outcome"`
	Blockers  []string `json:"blockers"`
	Reserved  int64    `json:"reserved_sessions"`
	Uncharged bool     `json:"uncharged"`
}

func (s *Service) planErasure(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, found student) (erasure, error) {
	plan := erasure{Outcome: outcomeAnonymize, Blockers: []string{}}

	var open Unfinished

	if s.Billing != nil {
		var err error
		if open, err = s.Billing.Unfinished(ctx, tx, orgID, found.ID); err != nil {
			return plan, err
		}
	}

	// Attendance needs an enrollment, so this covers it.
	if len(found.Enrollments) == 0 && !open.Ledger {
		plan.Outcome = outcomeDelete
	}

	// These are lost, which is for the owner to accept.
	plan.Reserved, plan.Uncharged = open.Reserved, open.Uncharged

	// Until their last day is over there can be another lesson, and tuition does
	// not ask yet what happens to unused sessions.
	yesterday := s.today().AddDate(0, 0, -1)

	for _, one := range []struct {
		holds bool
		code  string
	}{
		{found.enrolledAfter(yesterday), "ENROLLED"},
		{open.Owed, "OWED"},
		{open.Credit, "CREDIT"},
		{open.PendingPayment, "PENDING_PAYMENT"},
		{open.UnusedSessions, "UNUSED_SESSIONS"},
		{open.Changed, "TUITION_CHANGED"},
	} {
		if one.holds {
			plan.Blockers = append(plan.Blockers, one.code)
		}
	}

	return plan, nil
}

func (s *Service) handlePreviewErasure(w http.ResponseWriter, r *http.Request) error {
	return sendOne(s, w, r, "studentId", identity.OrganizationManage,
		func(ctx context.Context, tx pgx.Tx, member identity.Member, id uuid.UUID) (erasure, error) {
			found, err := readStudent(ctx, tx, member, id)
			if err != nil {
				return erasure{}, err
			}

			if found.Erased {
				return erasure{}, errErased
			}

			return s.planErasure(ctx, tx, member.OrganizationID, found)
		})
}

// handleEraseStudent does what a parent asked for, also after the plan ended.
// Only the owner can, since nothing brings it back.
func (s *Service) handleEraseStudent(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "studentId")
	if err != nil {
		return err
	}

	request, err := httpapi.ReadJSON[struct {
		Code string `json:"code"`
	}](w, r)
	if err != nil {
		return err
	}

	var plan erasure

	if err := s.inOrg(r, identity.OrganizationManage, func(tx pgx.Tx, member identity.Member) error {
		ctx := r.Context()

		if err := lockStudent(ctx, tx, member.OrganizationID, id); err != nil {
			return err
		}

		found, err := readStudent(ctx, tx, member, id)
		if err != nil {
			return err
		}

		if code, err := cleanCode(request.Code); err != nil || code != found.Code {
			return errWrongCode
		}

		if plan, err = s.planErasure(ctx, tx, member.OrganizationID, found); err != nil {
			return err
		}

		if len(plan.Blockers) > 0 {
			return errErasureBlocked
		}

		return s.erase(ctx, tx, member.OrganizationID, found, plan.Outcome)
	}); err != nil {
		return err
	}

	httpapi.WriteJSON(w, http.StatusOK, plan)

	return nil
}

// erase anonymizes a locked student, and then deletes them if outcome says so.
func (s *Service) erase(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, found student, outcome string) error {
	// Before looking for siblings: linkGuardian could be sharing a contact right now.
	if err := lockStudentList(ctx, tx, orgID); err != nil {
		return err
	}

	if !found.Archived {
		if err := s.planStudents(ctx, tx, orgID, -1); err != nil {
			return err
		}
	}

	if err := anonymize(ctx, tx, orgID, found); err != nil {
		return err
	}

	action := "student.anonymize"

	if outcome == outcomeDelete {
		action = "student.delete"

		if err := deleteErased(ctx, tx, orgID, found.ID); err != nil {
			return err
		}
	}

	// Without the code: the log cannot be changed, and a code can have a name in it.
	return audit.Record(ctx, tx, audit.Entry{Action: action, EntityType: entityStudent, EntityID: found.ID})
}

// anonymize removes what tells who a student is. The code stays, so that the
// center can still match its own accounts.
func anonymize(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, found student) error {
	// First, because row-level security opens the append-only tables only for erased students.
	if _, err := tx.Exec(ctx, `
		UPDATE learning.students SET erased_at = now(), archived_at = coalesce(archived_at, now()),
			full_name = $3, birth_date = NULL, address = NULL
		WHERE organization_id = $1 AND id = $2`, orgID, found.ID, erasedName); err != nil {
		return fmt.Errorf("erase student: %w", err)
	}

	if err := freeMootMakeups(ctx, tx, orgID); err != nil {
		return err
	}

	for _, step := range []struct {
		what, sql string
		args      []any
	}{
		// Nobody is waiting for these any more.
		{"dropped makeups", `UPDATE learning.attendance_records SET dropped_makeup_for = NULL
			WHERE organization_id = $1 AND student_id = $2 AND dropped_makeup_for IS NOT NULL`, nil},
		// One reason is written for everyone who was corrected at once, so it is in the lines of classmates too.
		{"reasons for changed attendance", `UPDATE learning.attendance_changes c SET reason = $3
			FROM learning.attendance_records a
			WHERE a.organization_id = c.organization_id AND a.id = c.attendance_id AND c.organization_id = $1
			  AND (a.session_id, c.changed_by, c.reason) IN (SELECT o.session_id, m.changed_by, m.reason
				FROM learning.attendance_changes m
				JOIN learning.attendance_records o ON o.organization_id = m.organization_id AND o.id = m.attendance_id
				WHERE m.organization_id = $1 AND o.student_id = $2)`, []any{erasedNote}},
		{"reasons for discounts", `UPDATE learning.enrollments SET discount_reason = $3
			WHERE organization_id = $1 AND student_id = $2 AND discount_reason IS NOT NULL`, []any{erasedNote}},
		// That someone agreed, when and to which form is the center's proof.
		{"names in consents", `UPDATE learning.consent_records SET guardian_id = NULL, guardian_name = $3, evidence_note = $3
			WHERE organization_id = $1 AND student_id = $2`, []any{erasedNote}},
		// Takes away what parent accounts see of the student too. The accounts are the parents' own.
		{"links to guardians", `DELETE FROM learning.guardian_links WHERE organization_id = $1 AND student_id = $2`, nil},
	} {
		if _, err := tx.Exec(ctx, step.sql, append([]any{orgID, found.ID}, step.args...)...); err != nil {
			return fmt.Errorf("erase %s: %w", step.what, err)
		}
	}

	guardians := make([]uuid.UUID, len(found.Guardians))
	for i, g := range found.Guardians {
		guardians[i] = g.ID
	}

	// Siblings keep the contacts that they share.
	if _, err := tx.Exec(ctx, `
		DELETE FROM learning.guardians g WHERE organization_id = $1 AND id = ANY ($2)
		  AND NOT EXISTS (SELECT FROM learning.guardian_links l WHERE l.organization_id = $1 AND l.guardian_id = g.id)
		  AND NOT EXISTS (SELECT FROM learning.consent_records c WHERE c.organization_id = $1 AND c.guardian_id = g.id)`,
		orgID, guardians); err != nil {
		return fmt.Errorf("erase guardians: %w", err)
	}

	return nil
}

func deleteErased(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID) error {
	if err := imports.Forget(ctx, tx, id); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `DELETE FROM learning.consent_records WHERE organization_id = $1 AND student_id = $2`, orgID, id); err != nil {
		return fmt.Errorf("delete consents: %w", err)
	}

	if _, err := tx.Exec(ctx, `DELETE FROM learning.students WHERE organization_id = $1 AND id = $2`, orgID, id); err != nil {
		return fmt.Errorf("delete student: %w", err)
	}

	return nil
}
