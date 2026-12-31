package learning

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/platform/spreadsheet"
)

// This file is what the finance module needs to know about classes: who has
// which lessons, and how each enrollment is charged. It checks no permissions.
// The caller has authorized a member who manages tuition or records payments, or
// calls from Billing.

// Billing is told about what changes tuition, in the same transaction, which
// holds Lock.
type Billing interface {
	// Enrolled follows new enrollments that are in effect.
	Enrolled(ctx context.Context, tx pgx.Tx, member identity.Member, enrollments []uuid.UUID) error
	// Attended follows changes to the attendance of enrollments.
	Attended(ctx context.Context, tx pgx.Tx, member identity.Member, enrollments []uuid.UUID) error
	// Settled reports for each lesson whether tuition already accounts for it, so
	// that the center does not owe another one. It changes nothing and needs no lock.
	Settled(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, lessons []MissedLesson) ([]bool, error)
	// Overdue returns how much is overdue for each of students who should be
	// reminded of it. It changes nothing and needs no lock.
	Overdue(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, students []uuid.UUID) (map[uuid.UUID]int64, error)
	// Unfinished tells what is still open with a student who is to be erased. It
	// changes nothing and needs no lock.
	Unfinished(ctx context.Context, tx pgx.Tx, orgID, studentID uuid.UUID) (Unfinished, error)
	// ExportStudent adds the tuition and the money of a student to book.
	ExportStudent(ctx context.Context, tx pgx.Tx, book *spreadsheet.Book, orgID, studentID uuid.UUID) error
}

// Unfinished is what a center and a student still have to settle.
type Unfinished struct {
	Ledger         bool // there are lines about money, which have to be kept
	Owed           bool
	Credit         bool
	PendingPayment bool
	UnusedSessions bool // someone has to decide what happens to them
	Reserved       int64
	Uncharged      bool // they had lessons that nobody marked or charged for
	Changed        bool // someone has to decide about a month that costs something else now
}

func (s *Service) enrolled(ctx context.Context, tx pgx.Tx, member identity.Member, enrollments []uuid.UUID) error {
	if s.Billing == nil || len(enrollments) == 0 {
		return nil
	}

	return s.Billing.Enrolled(ctx, tx, member, enrollments)
}

func (s *Service) attended(ctx context.Context, tx pgx.Tx, member identity.Member, changes []markChange) error {
	if s.Billing == nil {
		return nil
	}

	enrollments := make([]uuid.UUID, 0, len(changes))
	for _, change := range changes {
		enrollments = append(enrollments, change.enrollmentID)
	}

	return s.Billing.Attended(ctx, tx, member, enrollments)
}

// Lock makes changes to the classes, lessons, enrollments, attendance and
// tuition of an organization wait for each other.
func Lock(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) error { return lockTeaching(ctx, tx, orgID) }

// ExtendLessons makes sure that the lessons up to and including the day through exist.
func ExtendLessons(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, through time.Time) error {
	return extendSessions(ctx, tx, orgID, through)
}

// StudentName is how a student is shown in lists.
type StudentName struct {
	ID       uuid.UUID `json:"student_id"`
	Code     string    `json:"code"`
	FullName string    `json:"full_name"`
	Consent  string    `json:"consent"`

	// Erased is only set by StudentNames.
	Erased bool `json:"-"`
}

// Refused reports whether the guardians do not allow new charges (CON-04). No
// answer yet only warns (CON-03).
func (s StudentName) Refused() bool { return consentStops(s.Consent) }

// StudentNames returns the students with these IDs, by name.
func StudentNames(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, ids []uuid.UUID) ([]StudentName, error) {
	rows, err := tx.Query(ctx, `
		SELECT v.id, v.code, v.full_name, `+consentOf("v")+`, v.erased_at IS NOT NULL FROM learning.students v
		WHERE v.organization_id = $1 AND v.id = ANY ($2)
		ORDER BY substring(v.name_key FROM '[^ ]+$'), v.name_key, v.id`, orgID, ids)
	if err != nil {
		return nil, fmt.Errorf("read student names: %w", err)
	}

	names, err := pgx.CollectRows(rows, pgx.RowToStructByPos[StudentName])
	if err != nil {
		return nil, fmt.Errorf("read student names: %w", err)
	}

	return names, nil
}

// ClassNamesOf returns the names of the classes of enrollments.
func ClassNamesOf(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, enrollments []uuid.UUID) (map[uuid.UUID]string, error) {
	rows, err := tx.Query(ctx, `
		SELECT e.id, k.name FROM learning.enrollments e
		JOIN learning.classes k ON k.organization_id = e.organization_id AND k.id = e.class_id
		WHERE e.organization_id = $1 AND e.id = ANY ($2)`, orgID, enrollments)
	if err != nil {
		return nil, fmt.Errorf("read class names: %w", err)
	}

	names := map[uuid.UUID]string{}

	var (
		id   uuid.UUID
		name string
	)

	if _, err := pgx.ForEachRow(rows, []any{&id, &name}, func() error {
		names[id] = name

		return nil
	}); err != nil {
		return nil, fmt.Errorf("read class names: %w", err)
	}

	return names, nil
}

// Discount is what an enrollment pays less than others. At most one of Percent
// and Amount is set.
type Discount struct {
	Percent int64  `json:"discount_percent"`
	Amount  int64  `json:"discount_amount"`
	Reason  string `json:"discount_reason"`
	Until   string `json:"discount_until"` // the last day it is given, or ""
}

// EnrollmentTuition is an enrollment as far as charging it is concerned.
type EnrollmentTuition struct {
	StudentName
	Discount

	EnrollmentID uuid.UUID
	ClassID      uuid.UUID
	CourseID     uuid.UUID
	CourseName   string
	BranchID     uuid.UUID
	ClassName    string
	Status       string
	OwnPolicy    *uuid.UUID // nil: that of the class
	ClassPolicy  *uuid.UUID
	PeriodDay    int  // on which the months of the class begin
	Transferred  bool // left for another class, where they are enrolled by now
	Over         bool // its last day has passed, or it never had one
}

// Active reports whether new packages and courses are charged. Someone who
// pauses is charged nothing new.
func (e EnrollmentTuition) Active() bool { return e.Status == statusActive }

// Goes reports whether the student goes on with the class, now or after a pause.
func (e EnrollmentTuition) Goes() bool { return e.Active() || e.Status == statusSuspended }

// Withdrawn reports whether the student left before the class was over.
func (e EnrollmentTuition) Withdrawn() bool { return e.Status == "WITHDRAWN" && e.Over }

// PolicyID is the policy that applies, or nil.
func (e EnrollmentTuition) PolicyID() *uuid.UUID {
	if e.OwnPolicy != nil {
		return e.OwnPolicy
	}

	return e.ClassPolicy
}

// EnrollmentFilter selects enrollments. Fields that are not set select all.
type EnrollmentFilter struct {
	IDs       []uuid.UUID
	ClassID   *uuid.UUID
	StudentID *uuid.UUID
}

// EnrollmentTuitions returns the enrollments that are or were in effect, by the
// name of the student. It keeps guardians from refusing consent until the
// transaction ends, so that a refusal is either seen here or comes after.
func EnrollmentTuitions(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, filter EnrollmentFilter) ([]EnrollmentTuition, error) {
	const selected = `e.organization_id = $1 AND e.status NOT IN ('PENDING', 'REJECTED')
		AND ($2::uuid[] IS NULL OR e.id = ANY ($2)) AND ($3::uuid IS NULL OR e.class_id = $3)
		AND ($4::uuid IS NULL OR e.student_id = $4)`

	args := []any{orgID, filter.IDs, filter.ClassID, filter.StudentID}

	if _, err := tx.Exec(ctx, `
		SELECT FROM learning.students WHERE organization_id = $1
		  AND id IN (SELECT e.student_id FROM learning.enrollments e WHERE `+selected+`) ORDER BY id FOR SHARE`, args...); err != nil {
		return nil, fmt.Errorf("lock students: %w", err)
	}

	rows, err := tx.Query(ctx, `
		SELECT v.id, v.code, v.full_name, `+consentOf("v")+`, coalesce(e.discount_percent, 0), coalesce(e.discount_amount, 0),
			coalesce(e.discount_reason, ''), coalesce(to_char(e.discount_until, 'YYYY-MM-DD'), ''),
			e.id, k.id, k.course_id, c.name, k.branch_id, k.name, e.status, e.policy_id, k.default_policy_id, k.tuition_day,
			EXISTS (SELECT FROM learning.enrollments n WHERE n.organization_id = e.organization_id AND n.id = e.transferred_to
				AND n.status NOT IN ('PENDING', 'REJECTED')),
			e.status IN ('COMPLETED', 'WITHDRAWN') AND coalesce(e.ends_on < `+sqlToday+`, true)
		FROM learning.enrollments e
		JOIN learning.students v ON v.organization_id = e.organization_id AND v.id = e.student_id
		JOIN learning.classes k ON k.organization_id = e.organization_id AND k.id = e.class_id
		JOIN learning.courses c ON c.organization_id = k.organization_id AND c.id = k.course_id
		WHERE `+selected+`
		ORDER BY substring(v.name_key FROM '[^ ]+$'), v.name_key, v.id, lower(k.name), e.id`, args...)
	if err != nil {
		return nil, fmt.Errorf("read enrollments to charge: %w", err)
	}

	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (EnrollmentTuition, error) {
		var e EnrollmentTuition

		return e, row.Scan(&e.ID, &e.Code, &e.FullName, &e.Consent, &e.Percent, &e.Amount, &e.Reason, &e.Until,
			&e.EnrollmentID, &e.ClassID, &e.CourseID, &e.CourseName, &e.BranchID, &e.ClassName, &e.Status, &e.OwnPolicy, &e.ClassPolicy,
			&e.PeriodDay, &e.Transferred, &e.Over)
	})
	if err != nil {
		return nil, fmt.Errorf("read enrollments to charge: %w", err)
	}

	return found, nil
}

// ClassTuition is how the students of a class are charged.
type ClassTuition struct {
	ClassID   uuid.UUID  `json:"class_id"`
	ClassName string     `json:"class_name"`
	PolicyID  *uuid.UUID `json:"policy_id"`
	// PeriodDay is the day on which the months of the class begin.
	PeriodDay int `json:"period_day"`
	// FirstLesson is the day of its first lesson, or "" if none is planned yet.
	FirstLesson string `json:"first_lesson"`
}

// TuitionOfClass returns how a class is charged.
func TuitionOfClass(ctx context.Context, tx pgx.Tx, orgID, classID uuid.UUID) (ClassTuition, error) {
	found := ClassTuition{ClassID: classID}

	err := tx.QueryRow(ctx, `
		SELECT k.name, k.default_policy_id, k.tuition_day, coalesce((
			SELECT to_char(min(s.planned_date), 'YYYY-MM-DD') FROM learning.class_sessions s
			WHERE s.organization_id = k.organization_id AND s.class_id = k.id AND s.status <> 'CANCELLED'), '')
		FROM learning.classes k WHERE k.organization_id = $1 AND k.id = $2`,
		orgID, classID).Scan(&found.ClassName, &found.PolicyID, &found.PeriodDay, &found.FirstLesson)
	if errors.Is(err, pgx.ErrNoRows) {
		return found, httpapi.ErrNotFound
	}

	if err != nil {
		return found, fmt.Errorf("read tuition of class: %w", err)
	}

	return found, nil
}

// SetClassTuition changes the policy of a class, and the day its months begin.
func SetClassTuition(ctx context.Context, tx pgx.Tx, orgID, classID uuid.UUID, policy *uuid.UUID, periodDay int) error {
	if _, err := tx.Exec(ctx, `
		UPDATE learning.classes SET default_policy_id = $3, tuition_day = $4 WHERE organization_id = $1 AND id = $2`,
		orgID, classID, policy, periodDay); err != nil {
		return fmt.Errorf("set tuition of class: %w", err)
	}

	return nil
}

// SetEnrollmentTuition changes the policy and the discount of an enrollment.
func SetEnrollmentTuition(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID, policy *uuid.UUID, discount Discount) error {
	if _, err := tx.Exec(ctx, `
		UPDATE learning.enrollments SET policy_id = $3, discount_percent = nullif($4::int, 0), discount_amount = nullif($5::bigint, 0),
			discount_reason = nullif($6, ''), discount_until = nullif($7, '')::date
		WHERE organization_id = $1 AND id = $2`,
		orgID, id, policy, discount.Percent, discount.Amount, discount.Reason, discount.Until); err != nil {
		return fmt.Errorf("set tuition of enrollment: %w", err)
	}

	return nil
}

// CountedAttendance is the attendance of one lesson.
type CountedAttendance struct {
	ID           uuid.UUID
	EnrollmentID uuid.UUID
	Version      int
	Came         bool // on time or late
}

// AttendanceOf lists the attendance that counts for these enrollments, make-up
// lessons included, by the time of the lesson.
func AttendanceOf(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, enrollments []uuid.UUID) ([]CountedAttendance, error) {
	rows, err := tx.Query(ctx, `
		SELECT a.id, a.enrollment_id, a.version, a.status IN ('PRESENT', 'LATE') FROM learning.attendance_records a
		JOIN learning.class_sessions s ON s.organization_id = a.organization_id AND s.id = a.session_id
		WHERE a.organization_id = $1 AND a.enrollment_id = ANY ($2) ORDER BY s.starts_at, a.id`, orgID, enrollments)
	if err != nil {
		return nil, fmt.Errorf("read attendance to charge: %w", err)
	}

	records, err := pgx.CollectRows(rows, pgx.RowToStructByPos[CountedAttendance])
	if err != nil {
		return nil, fmt.Errorf("read attendance to charge: %w", err)
	}

	return records, nil
}

// NextLesson returns the day of a coming lesson of an enrollment, after skipping
// some, or the zero time if there is none that is planned already.
func NextLesson(ctx context.Context, tx pgx.Tx, orgID, enrollment uuid.UUID, skip int64) (time.Time, error) {
	var starts time.Time

	err := tx.QueryRow(ctx, `
		SELECT s.starts_at FROM learning.enrollments e
		JOIN learning.class_sessions s ON s.organization_id = e.organization_id AND s.class_id = e.class_id
		WHERE e.organization_id = $1 AND e.id = $2 AND s.status = 'SCHEDULED' AND s.starts_at > now() AND `+attendsOn(sessionDay)+`
		ORDER BY s.starts_at OFFSET $3 LIMIT 1`, orgID, enrollment, skip).Scan(&starts)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return starts, fmt.Errorf("find next lesson: %w", err)
	}

	return starts, nil
}

// LessonsHad counts the lessons that took place while each student was enrolled,
// whether or not they came.
func LessonsHad(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, enrollments []uuid.UUID) (map[uuid.UUID]int64, error) {
	return countLessons(ctx, tx, `
		SELECT e.id, count(*) FROM learning.enrollments e
		JOIN learning.class_sessions s ON s.organization_id = e.organization_id AND s.class_id = e.class_id
		WHERE e.organization_id = $1 AND e.id = ANY ($2) AND s.status <> 'CANCELLED' AND s.starts_at <= now() AND `+attendsOn(sessionDay)+`
		GROUP BY e.id`, orgID, enrollments)
}

// LessonsUnmarked counts those of LessonsHad in which the student was not marked.
func LessonsUnmarked(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, enrollments []uuid.UUID) (map[uuid.UUID]int64, error) {
	return countLessons(ctx, tx, `
		SELECT e.id, count(*) FROM learning.enrollments e
		JOIN learning.class_sessions s ON s.organization_id = e.organization_id AND s.class_id = e.class_id
		WHERE e.organization_id = $1 AND e.id = ANY ($2) AND s.status <> 'CANCELLED' AND s.starts_at <= now() AND `+attendsOn(sessionDay)+`
		  AND NOT EXISTS (SELECT FROM learning.attendance_records a WHERE a.organization_id = s.organization_id
			AND a.session_id = s.id AND a.student_id = e.student_id AND a.status <> 'NOT_MARKED')
		GROUP BY e.id`, orgID, enrollments)
}

// Course is what classes that teach the same have in common.
type Course struct {
	EnrollmentID uuid.UUID
	ID           uuid.UUID
	Name         string
}

// CoursesOf returns the courses that the classes of enrollments belong to now.
func CoursesOf(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, enrollments []uuid.UUID) (map[uuid.UUID]Course, error) {
	rows, err := tx.Query(ctx, `
		SELECT e.id, c.id, c.name FROM learning.enrollments e
		JOIN learning.classes k ON k.organization_id = e.organization_id AND k.id = e.class_id
		JOIN learning.courses c ON c.organization_id = k.organization_id AND c.id = k.course_id
		WHERE e.organization_id = $1 AND e.id = ANY ($2)`, orgID, enrollments)
	if err != nil {
		return nil, fmt.Errorf("read courses: %w", err)
	}

	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Course])
	if err != nil {
		return nil, fmt.Errorf("read courses: %w", err)
	}

	courses := make(map[uuid.UUID]Course, len(found))
	for _, course := range found {
		courses[course.EnrollmentID] = course
	}

	return courses, nil
}

// LessonsMissed counts the lessons that took place before each student joined.
func LessonsMissed(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, enrollments []uuid.UUID) (map[uuid.UUID]int64, error) {
	var last time.Time
	if err := tx.QueryRow(ctx, `
		SELECT coalesce(max(starts_on), current_date) FROM learning.enrollments WHERE organization_id = $1 AND id = ANY ($2)`,
		orgID, enrollments).Scan(&last); err != nil {
		return nil, fmt.Errorf("find last start: %w", err)
	}

	// Someone may join on a day that nobody has looked at yet.
	if err := extendSessions(ctx, tx, orgID, last); err != nil {
		return nil, err
	}

	return countLessons(ctx, tx, `
		SELECT e.id, count(*) FROM learning.enrollments e
		JOIN learning.class_sessions s ON s.organization_id = e.organization_id AND s.class_id = e.class_id
		WHERE e.organization_id = $1 AND e.id = ANY ($2) AND s.status <> 'CANCELLED' AND `+sessionDay+` < e.starts_on
		GROUP BY e.id`, orgID, enrollments)
}

func countLessons(ctx context.Context, tx pgx.Tx, sql string, args ...any) (map[uuid.UUID]int64, error) {
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("count lessons: %w", err)
	}

	counts := map[uuid.UUID]int64{}

	var (
		id    uuid.UUID
		count int64
	)

	if _, err := pgx.ForEachRow(rows, []any{&id, &count}, func() error {
		counts[id] = count

		return nil
	}); err != nil {
		return nil, fmt.Errorf("count lessons: %w", err)
	}

	return counts, nil
}

const (
	// periodMonth is the month that a lesson s of a class k is charged in. The
	// months of a class begin on its tuition_day, or on the last day of a shorter
	// month. A lesson belongs to the day it was first planned for, wherever it was moved.
	periodMonth = `to_char(CASE WHEN extract(day FROM s.planned_date) >= least(k.tuition_day,
			extract(day FROM date_trunc('month', s.planned_date) + interval '1 month - 1 day'))
		THEN s.planned_date ELSE date_trunc('month', s.planned_date) - interval '1 month' END, 'YYYY-MM')`

	// periodLessons counts the lessons of a month. One that the center canceled is
	// made up and never taken off, so it counts until a lesson is added for it.
	// Lessons outside of the weekly schedule have no planned_time, and a retired one
	// was replaced by the schedule.
	periodLessons = heldLessons + ` + greatest(0,
		count(*) FILTER (WHERE s.status = 'CANCELLED' AND NOT s.retired AND s.planned_time IS NOT NULL)
		- count(*) FILTER (WHERE s.status <> 'CANCELLED' AND s.planned_time IS NULL))`
	heldLessons = `count(*) FILTER (WHERE s.status <> 'CANCELLED')`
)

// EnrollmentMonth counts the lessons of an enrollment in a month of its class.
type EnrollmentMonth struct {
	EnrollmentID uuid.UUID
	Month        string // in which it begins, such as 2027-01
	Attends      int64  // lessons the student has, came or not
	Excused      int64  // of those: excused, and not made up
}

// EnrollmentMonths counts the lessons planned from the day from through the day
// to. A month that is not wholly among those days is counted in part.
func EnrollmentMonths(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, from, to time.Time) ([]EnrollmentMonth, error) {
	// A make-up lesson counts from when it is booked until the student misses it.
	rows, err := tx.Query(ctx, `
		SELECT e.id, `+periodMonth+`,
			-- Who has left does not come to a lesson that is made up later.
			CASE WHEN e.status = 'WITHDRAWN' THEN `+heldLessons+` ELSE `+periodLessons+` END,
			count(*) FILTER (WHERE s.status <> 'CANCELLED' AND a.status = 'EXCUSED' AND NOT EXISTS (
				SELECT FROM learning.attendance_records m
				WHERE m.organization_id = e.organization_id AND m.student_id = e.student_id AND m.makeup_for_session_id = s.id
				  AND m.status NOT IN ('ABSENT', 'EXCUSED')))
		FROM learning.enrollments e
		JOIN learning.classes k ON k.organization_id = e.organization_id AND k.id = e.class_id
		JOIN learning.class_sessions s ON s.organization_id = e.organization_id AND s.class_id = e.class_id
		LEFT JOIN learning.attendance_records a ON a.organization_id = s.organization_id AND a.session_id = s.id AND a.enrollment_id = e.id
		WHERE e.organization_id = $1 AND s.planned_date BETWEEN $2 AND $3 AND `+attendsOn(sessionDay)+`
		GROUP BY e.organization_id, e.id, 2`, orgID, from, to)
	if err != nil {
		return nil, fmt.Errorf("count lessons of months: %w", err)
	}

	months, err := pgx.CollectRows(rows, pgx.RowToStructByPos[EnrollmentMonth])
	if err != nil {
		return nil, fmt.Errorf("count lessons of months: %w", err)
	}

	return months, nil
}

// ClassMonth counts the lessons of a class in one of its months.
type ClassMonth struct {
	ClassID  uuid.UUID
	Month    string
	Lessons  int64
	Unmarked int64 // lessons in which someone still has to be marked
}

// ClassMonths counts lessons as EnrollmentMonths does.
func ClassMonths(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, from, to time.Time) ([]ClassMonth, error) {
	rows, err := tx.Query(ctx, `
		SELECT k.id, `+periodMonth+`, `+periodLessons+`, count(*) FILTER (WHERE `+unmarked+` > 0)
		FROM learning.class_sessions s JOIN learning.classes k ON k.organization_id = s.organization_id AND k.id = s.class_id
		WHERE s.organization_id = $1 AND s.planned_date BETWEEN $2 AND $3
		GROUP BY 1, 2`, orgID, from, to)
	if err != nil {
		return nil, fmt.Errorf("count lessons of classes: %w", err)
	}

	months, err := pgx.CollectRows(rows, pgx.RowToStructByPos[ClassMonth])
	if err != nil {
		return nil, fmt.Errorf("count lessons of classes: %w", err)
	}

	return months, nil
}
