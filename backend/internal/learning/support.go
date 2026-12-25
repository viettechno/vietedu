package learning

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
)

// These are what VietClass's own staff see of an organization during a support
// access. The transaction is one of db.InStaff, whose login may read only some
// columns: no contacts, birth dates, notes on consent or names of teachers. So
// the queries stand apart from those for the center, and never write: lessons
// that nobody at the center has looked at yet are not made here.

// supportSessions limits the lessons shown of one class.
const (
	supportSessionsBefore = 60 * day
	supportSessionsAfter  = 30 * day
)

// SupportClass is a class as support staff see it.
type SupportClass struct {
	ID       uuid.UUID       `json:"id"`
	Name     string          `json:"name"`
	Subject  string          `json:"subject"`
	Course   string          `json:"course"`
	Status   string          `json:"status"`
	Students int             `json:"students"`
	Schedule []scheduledSlot `json:"schedule"`
}

// SupportSession is a lesson as support staff see it.
type SupportSession struct {
	ID              uuid.UUID `json:"id"`
	Date            string    `json:"date"`
	StartTime       string    `json:"start_time"`
	DurationMinutes int       `json:"duration_minutes"`
	Status          string    `json:"status"`
	CancelReason    string    `json:"cancel_reason"`
	Marked          int       `json:"marked"`
}

// SupportEnrollment is a student of a class as support staff see them.
type SupportEnrollment struct {
	enrollmentPeriod

	StudentID uuid.UUID `json:"student_id"`
	Code      string    `json:"code"`
	FullName  string    `json:"full_name"`
}

// SupportClassDetail is one class with its students and its recent lessons.
type SupportClassDetail struct {
	SupportClass

	Enrollments []SupportEnrollment `json:"enrollments"`
	Sessions    []SupportSession    `json:"sessions"`
}

// SupportAttendance is how a student was marked in a lesson.
type SupportAttendance struct {
	StudentID uuid.UUID `json:"student_id"`
	Code      string    `json:"code"`
	FullName  string    `json:"full_name"`
	Status    string    `json:"status"`
	Makeup    bool      `json:"makeup"`
}

// SupportSheet is a lesson with its attendance.
type SupportSheet struct {
	Session   SupportSession      `json:"session"`
	ClassID   uuid.UUID           `json:"class_id"`
	ClassName string              `json:"class_name"`
	Students  []SupportAttendance `json:"students"`
}

// SupportStudent is all that support staff see of who a student is.
type SupportStudent struct {
	ID       uuid.UUID `json:"student_id"`
	Code     string    `json:"code"`
	FullName string    `json:"full_name"`
	Archived bool      `json:"archived"`
}

// SupportClasses lists the classes of an organization, those still running first.
func SupportClasses(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) ([]SupportClass, error) {
	return readSupportClasses(ctx, tx, orgID, nil)
}

func readSupportClasses(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, id *uuid.UUID) ([]SupportClass, error) {
	rows, err := tx.Query(ctx, `
		SELECT k.id, k.name, b.name, c.name, k.status,
			(SELECT count(DISTINCT e.student_id) FROM learning.enrollments e
				WHERE e.organization_id = k.organization_id AND e.class_id = k.id AND `+currentEnrollment+`)
		FROM learning.classes k
		JOIN learning.courses c ON c.organization_id = k.organization_id AND c.id = k.course_id
		JOIN learning.subjects b ON b.organization_id = c.organization_id AND b.id = c.subject_id
		WHERE k.organization_id = $1 AND ($2::uuid IS NULL OR k.id = $2)
		ORDER BY k.status = 'ENDED', lower(k.name), k.id`, orgID, id)
	if err != nil {
		return nil, fmt.Errorf("list classes for support: %w", err)
	}

	classes, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (SupportClass, error) {
		var one SupportClass

		return one, row.Scan(&one.ID, &one.Name, &one.Subject, &one.Course, &one.Status, &one.Students)
	})
	if err != nil {
		return nil, fmt.Errorf("list classes for support: %w", err)
	}

	schedules := make(map[uuid.UUID]*classSummary, len(classes))
	for _, one := range classes {
		schedules[one.ID] = &classSummary{Schedule: []scheduledSlot{}}
	}

	if err := attachSchedules(ctx, tx, orgID, schedules); err != nil {
		return nil, err
	}

	for i := range classes {
		classes[i].Schedule = schedules[classes[i].ID].Schedule
	}

	return classes, nil
}

// SupportClassByID returns a class with everyone who is or was in it, and its
// lessons around now.
func SupportClassByID(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID, now time.Time) (SupportClassDetail, error) {
	classes, err := readSupportClasses(ctx, tx, orgID, &id)
	if err != nil {
		return SupportClassDetail{}, err
	}

	if len(classes) == 0 {
		return SupportClassDetail{}, httpapi.ErrNotFound
	}

	detail := SupportClassDetail{SupportClass: classes[0]}

	rows, err := tx.Query(ctx, `
		SELECT `+periodColumns+`, v.id, v.code, v.full_name
		FROM learning.enrollments e JOIN learning.students v ON v.organization_id = e.organization_id AND v.id = e.student_id
		`+latestPause+`
		WHERE e.organization_id = $1 AND e.class_id = $2
		ORDER BY v.code, e.starts_on DESC, e.id DESC`, orgID, id)
	if err != nil {
		return detail, fmt.Errorf("list enrollments for support: %w", err)
	}

	if detail.Enrollments, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (SupportEnrollment, error) {
		var one SupportEnrollment

		return one, row.Scan(append(one.fields(), &one.StudentID, &one.Code, &one.FullName)...)
	}); err != nil {
		return detail, fmt.Errorf("list enrollments for support: %w", err)
	}

	rows, err = tx.Query(ctx, `
		SELECT `+supportSessionColumns+` FROM learning.class_sessions s
		WHERE s.organization_id = $1 AND s.class_id = $2 AND s.starts_at BETWEEN $3 AND $4
		ORDER BY s.starts_at DESC, s.id`, orgID, id, now.Add(-supportSessionsBefore), now.Add(supportSessionsAfter))
	if err != nil {
		return detail, fmt.Errorf("list sessions for support: %w", err)
	}

	if detail.Sessions, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (SupportSession, error) {
		var one SupportSession

		return one, row.Scan(one.fields()...)
	}); err != nil {
		return detail, fmt.Errorf("list sessions for support: %w", err)
	}

	return detail, nil
}

const supportSessionColumns = `s.id, to_char(s.starts_at AT TIME ZONE 'Asia/Ho_Chi_Minh', 'YYYY-MM-DD'),
	to_char(s.starts_at AT TIME ZONE 'Asia/Ho_Chi_Minh', 'HH24:MI'), (extract(epoch FROM s.ends_at - s.starts_at) / 60)::int,
	s.status, coalesce(s.cancel_reason, ''), (SELECT count(*) FROM learning.attendance_records a
		WHERE a.organization_id = s.organization_id AND a.session_id = s.id AND a.status <> 'NOT_MARKED')`

func (s *SupportSession) fields() []any {
	return []any{&s.ID, &s.Date, &s.StartTime, &s.DurationMinutes, &s.Status, &s.CancelReason, &s.Marked}
}

// SupportSessionByID returns a lesson and how everyone in it was marked.
func SupportSessionByID(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID) (SupportSheet, error) {
	var sheet SupportSheet

	err := tx.QueryRow(ctx, `
		SELECT `+supportSessionColumns+`, k.id, k.name FROM learning.class_sessions s
		JOIN learning.classes k ON k.organization_id = s.organization_id AND k.id = s.class_id
		WHERE s.organization_id = $1 AND s.id = $2`, orgID, id).
		Scan(append(sheet.Session.fields(), &sheet.ClassID, &sheet.ClassName)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return sheet, httpapi.ErrNotFound
	}

	if err != nil {
		return sheet, fmt.Errorf("read session for support: %w", err)
	}

	rows, err := tx.Query(ctx, `
		SELECT v.id, v.code, v.full_name, coalesce(a.status, 'NOT_MARKED'), a.makeup_for_session_id IS NOT NULL
		FROM learning.students v
		JOIN learning.class_sessions s ON s.organization_id = v.organization_id AND s.id = $2
		LEFT JOIN learning.attendance_records a ON a.organization_id = v.organization_id AND a.session_id = s.id AND a.student_id = v.id
		WHERE v.organization_id = $1 AND (a.status <> 'NOT_MARKED' OR a.makeup_for_session_id IS NOT NULL OR EXISTS (
			SELECT FROM learning.enrollments e WHERE e.organization_id = v.organization_id AND e.class_id = s.class_id
				AND e.student_id = v.id AND `+attendsOn(sessionDay)+`))
		ORDER BY v.code`, orgID, id)
	if err != nil {
		return sheet, fmt.Errorf("read attendance for support: %w", err)
	}

	if sheet.Students, err = pgx.CollectRows(rows, pgx.RowToStructByPos[SupportAttendance]); err != nil {
		return sheet, fmt.Errorf("read attendance for support: %w", err)
	}

	return sheet, nil
}

// SupportStudents lists the students of an organization, or only the one with id.
func SupportStudents(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, id *uuid.UUID) ([]SupportStudent, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, code, full_name, archived_at IS NOT NULL FROM learning.students
		WHERE organization_id = $1 AND ($2::uuid IS NULL OR id = $2) ORDER BY archived_at IS NOT NULL, code, id`, orgID, id)
	if err != nil {
		return nil, fmt.Errorf("list students for support: %w", err)
	}

	students, err := pgx.CollectRows(rows, pgx.RowToStructByPos[SupportStudent])
	if err != nil {
		return nil, fmt.Errorf("list students for support: %w", err)
	}

	return students, nil
}
