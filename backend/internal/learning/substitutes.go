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
	"github.com/viettechno/vietedu/backend/internal/subscription"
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
// class keeps its teachers. An empty list stands for those of the class.
func (s *Service) handleSetSessionTeachers(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "sessionId")
	if err != nil {
		return err
	}

	request, err := httpapi.ReadJSON[sessionTeachersInput](w, r)
	if err != nil {
		return err
	}

	if err := checkTeachers(request.Teachers); err != nil {
		return err
	}

	var changed session

	if err := s.inOrg(r, identity.ClassManage, func(tx pgx.Tx, member identity.Member) error {
		ctx, orgID := r.Context(), member.OrganizationID

		// The class's own teachers can always come back.
		if len(request.Teachers) > 0 {
			if err := s.Plans.CheckFeature(ctx, tx, orgID, subscription.SubstituteTeachers); err != nil {
				return err
			}
		}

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

	ofClass, err := readTeachersOf(ctx, tx, orgID, of.classID)
	if err != nil {
		return err
	}

	if len(teachers) == 0 {
		teachers = inputsOf(ofClass)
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

		// As in setTeachers: who no longer works here can stay, but cannot be added.
		if after[i].Substitute && !slices.ContainsFunc(before, is) && !slices.ContainsFunc(colleagues, func(c identity.Colleague) bool {
			return c.Active && c.MembershipID == teacher.MembershipID
		}) {
			return nil, httpapi.ErrInvalidRequest.On(fieldTeachers)
		}
	}

	return after, nil
}

func readTeachersOf(ctx context.Context, tx pgx.Tx, orgID, classID uuid.UUID) ([]sessionTeacher, error) {
	return readTeacherRows(ctx, tx, `SELECT membership_id, role, false FROM learning.class_teachers
		WHERE organization_id = $1 AND class_id = $2`, orgID, classID)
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

// followClass returns who teaches a coming lesson with teachers of its own, once
// the class has after instead of before as its teachers.
func followClass(lesson, before, after []sessionTeacher) []sessionTeacher {
	in := func(list []sessionTeacher, one sessionTeacher) bool {
		return slices.ContainsFunc(list, func(t sessionTeacher) bool { return t.MembershipID == one.MembershipID })
	}

	var (
		next       []sessionTeacher
		lost, kept bool
	)

	for _, teacher := range lesson {
		switch {
		case in(after, teacher):
			kept = kept || !teacher.Substitute
			teacher.Substitute = false
		case !teacher.Substitute:
			lost = true

			continue
		}

		next = append(next, teacher)
	}

	// Someone new takes the place of who left. When that person was replaced in this
	// lesson anyway, the substitute has it.
	left := slices.ContainsFunc(before, func(t sessionTeacher) bool { return !in(after, t) })
	if !lost && (left || !kept) {
		return next
	}

	hasMain := slices.ContainsFunc(next, func(t sessionTeacher) bool { return t.Role == mainTeacher })

	for _, teacher := range after {
		if in(before, teacher) || in(next, teacher) {
			continue
		}

		if hasMain {
			teacher.Role = assistantTeacher
		}

		next = append(next, teacher)
	}

	return next
}

// reviseSessionTeachers applies a change of the teachers of a class, who were
// before, to its coming lessons that have teachers of their own.
func reviseSessionTeachers(ctx context.Context, tx pgx.Tx, orgID, classID uuid.UUID, before []sessionTeacher, now time.Time) error {
	after, err := readTeachersOf(ctx, tx, orgID, classID)
	if err != nil {
		return err
	}

	rows, err := tx.Query(ctx, `
		SELECT s.id, s.class_id, s.status, s.starts_at, s.ends_at FROM learning.class_sessions s
		WHERE s.organization_id = $1 AND s.class_id = $2 AND s.status = 'SCHEDULED' AND s.starts_at > $3
		  AND EXISTS (SELECT FROM learning.session_teachers t WHERE t.organization_id = s.organization_id AND t.session_id = s.id)`,
		orgID, classID, now)
	if err != nil {
		return fmt.Errorf("list lessons with teachers: %w", err)
	}

	lessons, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (taughtSession, error) {
		var one taughtSession

		return one, row.Scan(&one.id, &one.classID, &one.status, &one.starts, &one.ends)
	})
	if err != nil {
		return fmt.Errorf("list lessons with teachers: %w", err)
	}

	for _, lesson := range lessons {
		own, err := readTeacherRows(ctx, tx, `DELETE FROM learning.session_teachers
			WHERE organization_id = $1 AND session_id = $2 RETURNING membership_id, role, substitute`, orgID, lesson.id)
		if err != nil {
			return err
		}

		next := followClass(own, before, after)
		if sameTeachers(inputsOf(next), after) {
			continue
		}

		if err := insertSessionTeachers(ctx, tx, orgID, lesson, next); err != nil {
			return err
		}
	}

	return nil
}

// findSession returns a session of a class the member may see, or one that they
// teach, in their class or as a substitute, if all is false. A canceled lesson has
// no substitute any more.
func findSession(ctx context.Context, tx pgx.Tx, member identity.Member, id uuid.UUID, all bool) (taughtSession, error) {
	return findSessionWhere(ctx, tx, member, id, all,
		`(`+teachesClass+` OR s.status <> 'CANCELLED' AND `+teachesSession+`)`)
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
