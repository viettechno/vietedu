package finance

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/learning"
)

// reserve is what is left of the lessons that a student did not have when they
// left a course, and that they can still have in another class of that course.
type reserve struct {
	enrollmentID uuid.UUID // that they left
	studentID    uuid.UUID
	course       learning.Course
	sessions     int64
}

func sessionsIn(reserves []reserve) int64 {
	var total int64
	for _, kept := range reserves {
		total += kept.sessions
	}

	return total
}

// readReserves lists what is left for students, the oldest first.
func readReserves(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, students []uuid.UUID) ([]reserve, error) {
	rows, err := tx.Query(ctx, `
		SELECT enrollment_id, student_id, sum(delta)::bigint FROM finance.course_reserve_entries
		WHERE organization_id = $1 AND student_id = ANY ($2)
		GROUP BY enrollment_id, student_id HAVING sum(delta) > 0 ORDER BY min(created_at), enrollment_id`, orgID, students)
	if err != nil {
		return nil, fmt.Errorf("read reserved lessons: %w", err)
	}

	reserves, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (reserve, error) {
		var kept reserve

		return kept, row.Scan(&kept.enrollmentID, &kept.studentID, &kept.sessions)
	})
	if err != nil {
		return nil, fmt.Errorf("read reserved lessons: %w", err)
	}

	ids := make([]uuid.UUID, len(reserves))
	for i, kept := range reserves {
		ids[i] = kept.enrollmentID
	}

	courses, err := learning.CoursesOf(ctx, tx, orgID, ids)
	for i := range reserves {
		reserves[i].course = courses[reserves[i].enrollmentID]
	}

	return reserves, err
}

// keep reserves lessons that a did not have.
func (a *account) keep(ctx context.Context, tx pgx.Tx, member identity.Member, sessions int64) error {
	if sessions == 0 {
		return nil
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO finance.course_reserve_entries (organization_id, student_id, enrollment_id, delta, created_by)
		VALUES ($1, $2, $3, $4, $5)`,
		member.OrganizationID, a.ID, a.EnrollmentID, sessions, member.UserID); err != nil {
		return fmt.Errorf("reserve lessons: %w", err)
	}

	return nil
}

// useReserves takes sessions of what was kept for a. It reads again what is
// left: another enrollment of the same request may have used it.
func (a *account) useReserves(ctx context.Context, tx pgx.Tx, member identity.Member, sessions int64) error {
	if sessions == 0 {
		return nil
	}

	reserves, err := readReserves(ctx, tx, member.OrganizationID, []uuid.UUID{a.ID})
	if err != nil {
		return err
	}

	for _, kept := range reserves {
		taken := min(kept.sessions, sessions)
		if kept.course.ID != a.CourseID || taken == 0 {
			continue
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO finance.course_reserve_entries (organization_id, student_id, enrollment_id, used_by, delta, created_by)
			VALUES ($1, $2, $3, $4, $5, $6)`,
			member.OrganizationID, a.ID, kept.enrollmentID, a.EnrollmentID, -taken, member.UserID); err != nil {
			return fmt.Errorf("use reserved lessons: %w", err)
		}

		sessions -= taken
	}

	if sessions > 0 {
		return errChanged
	}

	return nil
}

// attachReserved reads how many kept lessons enrollments already use.
func attachReserved(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, ids []uuid.UUID, byID map[uuid.UUID]*account) error {
	counts, err := countSessions(ctx, tx, `
		SELECT used_by, -sum(delta)::bigint FROM finance.course_reserve_entries
		WHERE organization_id = $1 AND used_by = ANY ($2) GROUP BY used_by`, orgID, ids)
	for id, used := range counts {
		byID[id].reserved = used
	}

	return err
}

// applyReserves makes what is kept for the student of left cover the same course
// where they already go on with it, and were charged for all of its lessons:
// they moved there, or joined before the first class was closed.
func (s *Service) applyReserves(ctx context.Context, tx pgx.Tx, member identity.Member, left account) error {
	accounts, err := s.readAccounts(ctx, tx, member.OrganizationID, learning.EnrollmentFilter{StudentID: &left.ID})
	if err != nil {
		return err
	}

	for i := range accounts {
		a := &accounts[i]
		if a.CourseID != left.CourseID || !a.Goes() || len(a.courses) == 0 || a.courses[0].settled {
			continue
		}

		reserves, err := readReserves(ctx, tx, member.OrganizationID, []uuid.UUID{a.ID})
		if err != nil {
			return err
		}

		reserves = slices.DeleteFunc(reserves, func(kept reserve) bool { return kept.course.ID != a.CourseID })
		charged := a.courses[0].calculation.remaining() - a.reserved
		sessions := min(sessionsIn(reserves), charged)

		if sessions <= 0 {
			continue
		}

		var price int64
		for _, c := range a.courses {
			price += c.price()
		}

		reason := fmt.Sprintf("Dùng %d buổi bảo lưu", sessions)
		if err := a.takeOffCourse(ctx, tx, member, price-worth(price, charged-sessions, charged), true, reason); err != nil {
			return err
		}

		if err := a.useReserves(ctx, tx, member, sessions); err != nil {
			return err
		}
	}

	return nil
}
