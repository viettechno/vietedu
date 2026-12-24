package learning

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/platform/audit"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
)

const (
	// teachesClass holds for a session s of a class that a member may see. $2 is
	// NULL, or the membership of a teacher, as for visibleClasses.
	teachesClass = `($2::uuid IS NULL OR EXISTS (SELECT FROM learning.class_teachers t
		WHERE t.organization_id = s.organization_id AND t.class_id = s.class_id AND t.membership_id = $2))`

	// teachesSession also holds for the one lesson that someone teaches in place of
	// another. It opens that lesson and its attendance, and nothing else of the class.
	teachesSession = `(` + teachesClass + ` OR EXISTS (SELECT FROM learning.session_teachers t
		WHERE t.organization_id = s.organization_id AND t.session_id = s.id AND t.membership_id = $2 AND t.substitute))`
)

// sessionTeacher is who teaches one lesson.
type sessionTeacher struct {
	teacherInput

	DisplayName string `json:"display_name"`
	Substitute  bool   `json:"substitute"`
}

// readSessionTeachers returns who teaches those of sessions that have teachers of
// their own, main teachers first. The others are taught by those of the class.
func readSessionTeachers(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, sessions []session) (map[uuid.UUID][]sessionTeacher, error) {
	ids := make([]uuid.UUID, len(sessions))
	for i, found := range sessions {
		ids[i] = found.ID
	}

	rows, err := tx.Query(ctx, `
		SELECT session_id, membership_id, role, substitute FROM learning.session_teachers
		WHERE organization_id = $1 AND session_id = ANY ($2) ORDER BY role <> 'MAIN', membership_id`, orgID, ids)
	if err != nil {
		return nil, fmt.Errorf("list session teachers: %w", err)
	}

	teachers := map[uuid.UUID][]sessionTeacher{}

	var (
		sessionID uuid.UUID
		found     sessionTeacher
	)

	if _, err := pgx.ForEachRow(rows, []any{&sessionID, &found.MembershipID, &found.Role, &found.Substitute}, func() error {
		teachers[sessionID] = append(teachers[sessionID], found)

		return nil
	}); err != nil {
		return nil, fmt.Errorf("list session teachers: %w", err)
	}

	if len(teachers) == 0 {
		return teachers, nil
	}

	colleagues, err := identity.Colleagues(ctx, tx, orgID)
	if err != nil {
		return nil, err
	}

	called := make(map[uuid.UUID]string, len(colleagues))
	for _, colleague := range colleagues {
		called[colleague.MembershipID] = colleague.DisplayName
	}

	for _, of := range teachers {
		for i := range of {
			of[i].DisplayName = called[of[i].MembershipID]
		}
	}

	return teachers, nil
}

type sessionTeachersInput struct {
	Teachers []teacherInput `json:"teachers"`
}

// handleSetSessionTeachers changes who teaches one lesson, or who taught it. The
// class keeps its teachers.
func (s *Service) handleSetSessionTeachers(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "sessionId")
	if err != nil {
		return err
	}

	request, err := httpapi.ReadJSON[sessionTeachersInput](w, r)
	if err != nil {
		return err
	}

	if len(request.Teachers) == 0 {
		return httpapi.ErrRequired.On(fieldTeachers)
	}

	if err := checkTeachers(request.Teachers); err != nil {
		return err
	}

	var changed session

	if err := s.inOrg(r, identity.ClassManage, func(tx pgx.Tx, member identity.Member) error {
		ctx, orgID := r.Context(), member.OrganizationID

		if err := lockTeaching(ctx, tx, orgID); err != nil {
			return err
		}

		found, err := findOwnSession(ctx, tx, member, id, true)
		if err != nil {
			return err
		}

		if found.status == sessionCanceled {
			return httpapi.ErrConflict
		}

		if err := checkActive(ctx, tx, orgID, found.classID); err != nil {
			return err
		}

		if err := s.setSessionTeachers(ctx, tx, orgID, found, request.Teachers); err != nil {
			return err
		}

		changed, err = readSession(ctx, tx, member, id)

		return err
	}); err != nil {
		return err
	}

	httpapi.WriteJSON(w, http.StatusOK, changed)

	return nil
}

func (s *Service) setSessionTeachers(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, of taughtSession, teachers []teacherInput) error {
	colleagues, err := identity.Colleagues(ctx, tx, orgID)
	if err != nil {
		return err
	}

	ofClass, err := readTeacherRows(ctx, tx, `SELECT membership_id, role, false FROM learning.class_teachers
		WHERE organization_id = $1 AND class_id = $2`, orgID, of.classID)
	if err != nil {
		return err
	}

	before, err := readTeacherRows(ctx, tx, `DELETE FROM learning.session_teachers
		WHERE organization_id = $1 AND session_id = $2 RETURNING membership_id, role, substitute`, orgID, of.id)
	if err != nil {
		return err
	}

	if len(before) == 0 {
		before = ofClass
	}

	after, err := withSubstitutes(teachers, ofClass, before, colleagues)
	if err != nil {
		return err
	}

	// The usual ones again: the lesson follows the class, also when that changes.
	if of.status != sessionPlanned || !of.starts.After(s.Now()) || !sameTeachers(teachers, ofClass) {
		if err := insertSessionTeachers(ctx, tx, orgID, of, after); err != nil {
			return err
		}
	}

	return audit.Record(ctx, tx, audit.Entry{
		Action: "session.teachers", EntityType: entitySession, EntityID: of.id,
		Before: map[string][]teacherInput{fieldTeachers: inputsOf(before)}, After: map[string][]teacherInput{fieldTeachers: teachers},
	})
}

// withSubstitutes tells which of teachers stand in for those of the class.
func withSubstitutes(teachers []teacherInput, ofClass, before []sessionTeacher, colleagues []identity.Colleague) ([]sessionTeacher, error) {
	after := make([]sessionTeacher, len(teachers))

	for i, teacher := range teachers {
		is := func(other sessionTeacher) bool { return other.MembershipID == teacher.MembershipID }
		after[i] = sessionTeacher{teacherInput: teacher, Substitute: !slices.ContainsFunc(ofClass, is)}

		if at := slices.IndexFunc(before, is); at >= 0 {
			// They may have taught the class then, and have left it since.
			after[i].Substitute = after[i].Substitute && before[at].Substitute

			continue
		}

		// As in setTeachers: who no longer works here can stay, but cannot be added.
		if after[i].Substitute && !slices.ContainsFunc(colleagues, func(c identity.Colleague) bool {
			return c.Active && c.MembershipID == teacher.MembershipID
		}) {
			return nil, httpapi.ErrInvalidRequest.On(fieldTeachers)
		}
	}

	return after, nil
}

func readTeacherRows(ctx context.Context, tx pgx.Tx, sql string, args ...any) ([]sessionTeacher, error) {
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("read teachers: %w", err)
	}

	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (sessionTeacher, error) {
		var one sessionTeacher

		return one, row.Scan(&one.MembershipID, &one.Role, &one.Substitute)
	})
	if err != nil {
		return nil, fmt.Errorf("read teachers: %w", err)
	}

	return found, nil
}

func insertSessionTeachers(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, of taughtSession, teachers []sessionTeacher) error {
	for _, teacher := range teachers {
		if _, err := tx.Exec(ctx, `
			INSERT INTO learning.session_teachers (organization_id, session_id, membership_id, role, substitute, taught_minutes)
			VALUES ($1, $2, $3, $4, $5, $6)`,
			orgID, of.id, teacher.MembershipID, teacher.Role, teacher.Substitute, int(of.ends.Sub(of.starts)/time.Minute)); err != nil {
			return fmt.Errorf("insert session teacher: %w", err)
		}
	}

	return nil
}

func inputsOf(teachers []sessionTeacher) []teacherInput {
	inputs := make([]teacherInput, len(teachers))
	for i, teacher := range teachers {
		inputs[i] = teacher.teacherInput
	}

	return inputs
}

// sameTeachers compares them in any order. Nobody is in a list twice.
func sameTeachers(a []teacherInput, b []sessionTeacher) bool {
	return len(a) == len(b) && !slices.ContainsFunc(b, func(t sessionTeacher) bool { return !slices.Contains(a, t.teacherInput) })
}

// forgetFormerTeachers takes who no longer teaches a class out of its coming
// lessons that have teachers of their own because of a substitute.
func forgetFormerTeachers(ctx context.Context, tx pgx.Tx, orgID, classID uuid.UUID, now time.Time) error {
	if _, err := tx.Exec(ctx, `
		DELETE FROM learning.session_teachers x USING learning.class_sessions s
		WHERE x.organization_id = $1 AND NOT x.substitute AND s.organization_id = x.organization_id AND s.id = x.session_id
		  AND s.class_id = $2 AND s.status = 'SCHEDULED' AND s.starts_at > $3
		  AND NOT EXISTS (SELECT FROM learning.class_teachers t
			WHERE t.organization_id = s.organization_id AND t.class_id = s.class_id AND t.membership_id = x.membership_id)`,
		orgID, classID, now); err != nil {
		return fmt.Errorf("forget former teachers: %w", err)
	}

	return nil
}

// findSession returns a session of a class the member may see, or one that they
// teach, in their class or as a substitute, if all is false.
func findSession(ctx context.Context, tx pgx.Tx, member identity.Member, id uuid.UUID, all bool) (taughtSession, error) {
	return findSessionWhere(ctx, tx, member, id, all, teachesSession)
}

// findOwnSession is findSession without the lessons that the member only teaches
// as a substitute. Makeups move students between classes, which takes more than that.
func findOwnSession(ctx context.Context, tx pgx.Tx, member identity.Member, id uuid.UUID, all bool) (taughtSession, error) {
	return findSessionWhere(ctx, tx, member, id, all, teachesClass)
}

func findSessionWhere(ctx context.Context, tx pgx.Tx, member identity.Member, id uuid.UUID, all bool, teaches string) (taughtSession, error) {
	found := taughtSession{id: id}

	var teacher *uuid.UUID
	if !all {
		teacher = &member.ID
	}

	err := tx.QueryRow(ctx, `
		SELECT s.class_id, s.status, s.starts_at, s.ends_at FROM learning.class_sessions s
		WHERE s.organization_id = $1 AND s.id = $3 AND `+teaches, member.OrganizationID, teacher, id).
		Scan(&found.classID, &found.status, &found.starts, &found.ends)
	if errors.Is(err, pgx.ErrNoRows) {
		return found, httpapi.ErrNotFound
	}

	if err != nil {
		return found, fmt.Errorf("find session: %w", err)
	}

	return found, nil
}
