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
	maxEnrolledAtOnce = 100

	statusPending   = "PENDING"
	statusActive    = "ACTIVE"
	statusSuspended = "SUSPENDED"

	fieldStudents = "student_ids"
	fieldToClass  = "to_class_id"
	fieldAction   = "action"

	entityEnrollment = "enrollment"
)

var (
	errAlreadyEnrolled = &httpapi.Error{Status: http.StatusConflict, Code: "already_enrolled", Field: fieldStudents}
	errStudentArchived = &httpapi.Error{Status: http.StatusConflict, Code: "student_archived", Field: fieldStudents}
)

// currentEnrollment holds for an enrollment e whose student still comes, or
// will. A status changes at once while its last day can be ahead.
const currentEnrollment = `(e.status IN ('ACTIVE', 'SUSPENDED')
	OR (e.status IN ('COMPLETED', 'WITHDRAWN') AND e.ends_on >= ` + sqlToday + `))`

// enrollmentPeriod is an enrollment without its student and class.
//
// Which lessons count follows from the dates. Someone attends on a day d from
// StartsOn, outside of pauses, while ACTIVE or SUSPENDED, or until EndsOn once
// COMPLETED or WITHDRAWN. Of those two, one without EndsOn never attended.
type enrollmentPeriod struct {
	ID         uuid.UUID `json:"id"`
	Status     string    `json:"status"`
	StartsOn   string    `json:"starts_on"`
	EndsOn     string    `json:"ends_on"`
	PausedFrom string    `json:"paused_from"`
	PausedTo   string    `json:"paused_to"`
}

func (e *enrollmentPeriod) fields() []any {
	return []any{&e.ID, &e.Status, &e.StartsOn, &e.EndsOn, &e.PausedFrom, &e.PausedTo}
}

// open reports whether the enrollment is not over by the end of today, a date
// such as 2027-01-05.
func (e studentEnrollment) open(today string) bool {
	return e.Status == statusPending || e.Status == statusActive || e.Status == statusSuspended || e.EndsOn > today
}

const (
	periodColumns = `e.id, e.status, to_char(e.starts_on, 'YYYY-MM-DD'), coalesce(to_char(e.ends_on, 'YYYY-MM-DD'), ''),
	coalesce(to_char(p.from_date, 'YYYY-MM-DD'), ''), coalesce(to_char(p.to_date, 'YYYY-MM-DD'), '')`

	latestPause = `LEFT JOIN LATERAL (SELECT from_date, to_date FROM learning.enrollment_pauses
		WHERE organization_id = e.organization_id AND enrollment_id = e.id ORDER BY from_date DESC LIMIT 1) p ON true`
)

type enrollment struct {
	enrollmentPeriod

	StudentID uuid.UUID `json:"student_id"`
	Code      string    `json:"code"`
	FullName  string    `json:"full_name"`
	Consent   string    `json:"consent"`
}

type studentEnrollment struct {
	enrollmentPeriod

	ClassID   uuid.UUID `json:"class_id"`
	ClassName string    `json:"class_name"`
}

// readClassEnrollments lists who is or was in a class. Someone who sees only
// their own classes gets the students who come now.
func readClassEnrollments(ctx context.Context, tx pgx.Tx, member identity.Member, classID uuid.UUID) ([]enrollment, error) {
	rows, err := tx.Query(ctx, `
		SELECT `+periodColumns+`, v.id, v.code, v.full_name, v.consent
		FROM learning.enrollments e JOIN `+visibleStudents+` v ON v.organization_id = e.organization_id AND v.id = e.student_id
		`+latestPause+`
		WHERE e.organization_id = $1 AND e.class_id = $3 AND ($2::uuid IS NULL OR `+currentEnrollment+`)
		ORDER BY substring(v.name_key FROM '[^ ]+$'), v.name_key, v.id, e.starts_on DESC, e.id DESC`,
		member.OrganizationID, ownClasses(member), classID)
	if err != nil {
		return nil, fmt.Errorf("list enrollments: %w", err)
	}

	enrollments, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (enrollment, error) {
		var found enrollment

		return found, row.Scan(append(found.fields(), &found.StudentID, &found.Code, &found.FullName, &found.Consent)...)
	})
	if err != nil {
		return nil, fmt.Errorf("list enrollments: %w", err)
	}

	return enrollments, nil
}

func readStudentEnrollments(ctx context.Context, tx pgx.Tx, member identity.Member, studentID uuid.UUID) ([]studentEnrollment, error) {
	rows, err := tx.Query(ctx, `
		SELECT `+periodColumns+`, k.id, k.name
		FROM learning.enrollments e JOIN `+visibleClasses+` k ON k.organization_id = e.organization_id AND k.id = e.class_id
		`+latestPause+`
		WHERE e.organization_id = $1 AND e.student_id = $3 AND ($2::uuid IS NULL OR `+currentEnrollment+`)
		ORDER BY e.starts_on DESC, e.id DESC`, member.OrganizationID, taughtClasses(member), studentID)
	if err != nil {
		return nil, fmt.Errorf("list classes of student: %w", err)
	}

	enrollments, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (studentEnrollment, error) {
		var found studentEnrollment

		return found, row.Scan(append(found.fields(), &found.ClassID, &found.ClassName)...)
	})
	if err != nil {
		return nil, fmt.Errorf("list classes of student: %w", err)
	}

	return enrollments, nil
}

type enrollRequest struct {
	StudentIDs []uuid.UUID `json:"student_ids"`
	StartsOn   string      `json:"starts_on"`
}

func (s *Service) handleEnroll(w http.ResponseWriter, r *http.Request) error {
	request, err := httpapi.ReadJSON[enrollRequest](w, r)
	if err != nil {
		return err
	}

	starts, err := s.nearDate(fieldStartsOn, request.StartsOn)
	if err != nil {
		return err
	}

	slices.SortFunc(request.StudentIDs, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
	students := slices.Compact(request.StudentIDs)

	if len(students) == 0 {
		return httpapi.ErrRequired.On(fieldStudents)
	}

	if len(students) > maxEnrolledAtOnce {
		return httpapi.ErrInvalidRequest.On(fieldStudents)
	}

	return s.changeClass(w, r, identity.StudentManage, http.StatusCreated,
		func(tx pgx.Tx, member identity.Member, id uuid.UUID) error {
			if err := s.Plans.CheckGrowth(r.Context(), tx, member.OrganizationID); err != nil {
				return err
			}

			added, err := enroll(r.Context(), tx, member.OrganizationID, id, students, starts)
			if err != nil {
				return err
			}

			return s.enrolled(r.Context(), tx, member, added)
		})
}

// enroll adds students, each once, to a class the caller has locked. It returns
// the enrollments that are in effect, and not those that wait for approval.
func enroll(ctx context.Context, tx pgx.Tx, orgID, classID uuid.UUID, students []uuid.UUID, starts time.Time) ([]uuid.UUID, error) {
	if err := checkEnrollable(ctx, tx, orgID, classID, students, starts); err != nil {
		return nil, err
	}

	var ofClass *bool

	if err := tx.QueryRow(ctx,
		`SELECT enrollment_needs_approval FROM learning.classes WHERE organization_id = $1 AND id = $2`,
		orgID, classID).Scan(&ofClass); err != nil {
		return nil, fmt.Errorf("read class setting: %w", err)
	}

	wait, err := needsApproval(ctx, tx, orgID, ofClass)
	if err != nil {
		return nil, err
	}

	status := statusActive
	if wait {
		status = statusPending
	}

	active := []uuid.UUID{}

	for _, student := range students {
		var id uuid.UUID

		if err := tx.QueryRow(ctx, `
			INSERT INTO learning.enrollments (organization_id, class_id, student_id, status, starts_on)
			VALUES ($1, $2, $3, $4, $5) RETURNING id`, orgID, classID, student, status, starts).Scan(&id); err != nil {
			return nil, fmt.Errorf("insert enrollment: %w", err)
		}

		if err := audit.Record(ctx, tx, audit.Entry{
			Action: "enrollment.create", EntityType: entityEnrollment, EntityID: id,
			After: map[string]any{
				"class_id": classID, ofStudent: student, "status": status, fieldStartsOn: starts.Format(time.DateOnly),
			},
		}); err != nil {
			return nil, err
		}

		if !wait {
			active = append(active, id)
		}
	}

	return active, freeMootMakeups(ctx, tx, orgID)
}

func checkEnrollable(ctx context.Context, tx pgx.Tx, orgID, classID uuid.UUID, students []uuid.UUID, starts time.Time) error {
	// The lock keeps a student from being archived meanwhile.
	rows, err := tx.Query(ctx, `
		SELECT archived_at IS NOT NULL FROM learning.students WHERE organization_id = $1 AND id = ANY ($2)
		ORDER BY id FOR SHARE`, orgID, students)
	if err != nil {
		return fmt.Errorf("lock students: %w", err)
	}

	archived, err := pgx.CollectRows(rows, pgx.RowTo[bool])
	if err != nil {
		return fmt.Errorf("lock students: %w", err)
	}

	if len(archived) != len(students) {
		return httpapi.ErrNotFound.On(fieldStudents)
	}

	if slices.Contains(archived, true) {
		return errStudentArchived
	}

	var open, overlaps bool

	if err := tx.QueryRow(ctx, `
		SELECT coalesce(bool_or(status IN ('PENDING', 'ACTIVE', 'SUSPENDED')), false), coalesce(bool_or(ends_on >= $4), false)
		FROM learning.enrollments WHERE organization_id = $1 AND class_id = $2 AND student_id = ANY ($3)`,
		orgID, classID, students, starts).Scan(&open, &overlaps); err != nil {
		return fmt.Errorf("check enrollments: %w", err)
	}

	if open {
		return errAlreadyEnrolled
	}

	if overlaps {
		return errDateOrder.On(fieldStartsOn)
	}

	return nil
}

// Actions of an enrollmentChange.
const (
	actionApprove  = "APPROVE"
	actionReject   = "REJECT"
	actionPause    = "PAUSE"
	actionResume   = "RESUME"
	actionTransfer = "TRANSFER"
	actionComplete = "COMPLETE"
	actionWithdraw = "WITHDRAW"
)

// changesFrom lists the statuses in which each action is possible.
var changesFrom = map[string][]string{
	actionApprove:  {statusPending},
	actionReject:   {statusPending},
	actionPause:    {statusActive},
	actionResume:   {statusSuspended, statusActive}, // ACTIVE: another day than was expected
	actionTransfer: {statusActive, statusSuspended},
	actionComplete: {statusActive, statusSuspended},
	actionWithdraw: {statusActive, statusSuspended},
}

type enrollmentChange struct {
	Action    string     `json:"action"`
	On        string     `json:"on"`
	ToClassID *uuid.UUID `json:"to_class_id"`

	on time.Time
}

func (s *Service) readEnrollmentChange(w http.ResponseWriter, r *http.Request) (enrollmentChange, error) {
	change, err := httpapi.ReadJSON[enrollmentChange](w, r)
	if err != nil {
		return change, err
	}

	if changesFrom[change.Action] == nil {
		return change, httpapi.ErrInvalidRequest.On(fieldAction)
	}

	if (change.Action == actionTransfer) != (change.ToClassID != nil) {
		return change, httpapi.ErrInvalidRequest.On(fieldToClass)
	}

	if change.Action != actionApprove && change.Action != actionReject {
		change.on, err = s.nearDate(fieldOn, change.On)
	}

	return change, err
}

func (s *Service) handleChangeEnrollment(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "enrollmentId")
	if err != nil {
		return err
	}

	change, err := s.readEnrollmentChange(w, r)
	if err != nil {
		return err
	}

	var with []uuid.UUID

	if change.ToClassID != nil {
		if change.ToClassID.String() == r.PathValue("classId") {
			return httpapi.ErrInvalidRequest.On(fieldToClass)
		}

		with = append(with, *change.ToClassID)
	}

	return s.changeClass(w, r, identity.StudentManage, http.StatusOK,
		func(tx pgx.Tx, member identity.Member, classID uuid.UUID) error {
			if change.Action == actionApprove || change.Action == actionTransfer {
				if err := s.Plans.CheckGrowth(r.Context(), tx, member.OrganizationID); err != nil {
					return err
				}
			}

			added, err := changeEnrollment(r.Context(), tx, member.OrganizationID, classID, id, change)
			if err != nil {
				return err
			}

			if err := freeMootMakeups(r.Context(), tx, member.OrganizationID); err != nil {
				return err
			}

			return s.enrolled(r.Context(), tx, member, added)
		}, with...)
}

// storedEnrollment is what a change depends on. Its dates are midnight in
// Vietnam, like those of requests.
type storedEnrollment struct {
	orgID, id uuid.UUID
	studentID uuid.UUID
	status    string
	startsOn  time.Time
	pauseID   *uuid.UUID
	pauseFrom *time.Time
	pauseTo   *time.Time
}

func readStoredEnrollment(ctx context.Context, tx pgx.Tx, orgID, classID, id uuid.UUID) (storedEnrollment, error) {
	found := storedEnrollment{orgID: orgID, id: id}

	err := tx.QueryRow(ctx, `
		SELECT e.student_id, e.status, e.starts_on::timestamp AT TIME ZONE 'Asia/Ho_Chi_Minh', p.id,
			p.from_date::timestamp AT TIME ZONE 'Asia/Ho_Chi_Minh', p.to_date::timestamp AT TIME ZONE 'Asia/Ho_Chi_Minh'
		FROM learning.enrollments e LEFT JOIN LATERAL (SELECT id, from_date, to_date FROM learning.enrollment_pauses
			WHERE organization_id = e.organization_id AND enrollment_id = e.id ORDER BY from_date DESC LIMIT 1) p ON true
		WHERE e.organization_id = $1 AND e.class_id = $2 AND e.id = $3`, orgID, classID, id).
		Scan(&found.studentID, &found.status, &found.startsOn, &found.pauseID, &found.pauseFrom, &found.pauseTo)
	if errors.Is(err, pgx.ErrNoRows) {
		return found, httpapi.ErrNotFound
	}

	if err != nil {
		return found, fmt.Errorf("read enrollment: %w", err)
	}

	return found, nil
}

// changeEnrollment applies change to an enrollment of a class. The caller has
// locked that class, and the one to transfer to. It returns the enrollments that
// took effect.
func changeEnrollment(ctx context.Context, tx pgx.Tx, orgID, classID, id uuid.UUID, change enrollmentChange) ([]uuid.UUID, error) {
	current, err := readStoredEnrollment(ctx, tx, orgID, classID, id)
	if err != nil {
		return nil, err
	}

	if !slices.Contains(changesFrom[change.Action], current.status) {
		return nil, httpapi.ErrConflict
	}

	var added []uuid.UUID

	switch change.Action {
	case actionApprove:
		added = append(added, id)
		err = current.set(ctx, tx, statusActive, nil)
	case actionReject:
		err = current.set(ctx, tx, "REJECTED", nil)
	case actionPause:
		err = current.pause(ctx, tx, change.on)
	case actionResume:
		err = current.resume(ctx, tx, change.on)
	case actionComplete:
		if change.on.Before(current.startsOn) {
			return nil, errDateOrder.On(fieldOn)
		}

		err = current.set(ctx, tx, "COMPLETED", &change.on)
	case actionWithdraw:
		err = current.withdraw(ctx, tx, change.on)
	case actionTransfer:
		if err = current.withdraw(ctx, tx, dayBefore(change.on)); err == nil {
			added, err = current.follow(ctx, tx, *change.ToClassID, change.on)
		}
	}

	if err != nil {
		return nil, err
	}

	return added, audit.Record(ctx, tx, audit.Entry{
		Action: "enrollment.change", EntityType: entityEnrollment, EntityID: id,
		Before: map[string]string{"status": current.status}, After: change,
	})
}

func (e storedEnrollment) set(ctx context.Context, tx pgx.Tx, status string, last *time.Time) error {
	if _, err := tx.Exec(ctx, `
		UPDATE learning.enrollments SET status = $3, ends_on = $4 WHERE organization_id = $1 AND id = $2`,
		e.orgID, e.id, status, last); err != nil {
		return fmt.Errorf("update enrollment: %w", err)
	}

	return nil
}

// withdraw ends the enrollment after last. Before the first day, it leaves no
// last day: the student never came.
func (e storedEnrollment) withdraw(ctx context.Context, tx pgx.Tx, last time.Time) error {
	if last.Before(e.startsOn) {
		return e.set(ctx, tx, "WITHDRAWN", nil)
	}

	return e.set(ctx, tx, "WITHDRAWN", &last)
}

// follow enrolls the student in the class that they move to, from the day first.
// Tuition tells who moved from who left, once the new enrollment takes effect.
func (e storedEnrollment) follow(ctx context.Context, tx pgx.Tx, classID uuid.UUID, first time.Time) ([]uuid.UUID, error) {
	added, err := enroll(ctx, tx, e.orgID, classID, []uuid.UUID{e.studentID}, first)
	if err != nil {
		return nil, err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE learning.enrollments SET transferred_to = (SELECT n.id FROM learning.enrollments n
			WHERE n.organization_id = $1 AND n.class_id = $3 AND n.student_id = $4 AND n.status IN ('PENDING', 'ACTIVE'))
		WHERE organization_id = $1 AND id = $2`, e.orgID, e.id, classID, e.studentID); err != nil {
		return nil, fmt.Errorf("mark transfer: %w", err)
	}

	return added, nil
}

func (e storedEnrollment) pause(ctx context.Context, tx pgx.Tx, first time.Time) error {
	if first.Before(e.startsOn) || (e.pauseTo != nil && !first.After(*e.pauseTo)) {
		return errDateOrder.On(fieldOn)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO learning.enrollment_pauses (organization_id, enrollment_id, from_date) VALUES ($1, $2, $3)`,
		e.orgID, e.id, first); err != nil {
		return fmt.Errorf("insert pause: %w", err)
	}

	return e.set(ctx, tx, statusSuspended, nil)
}

// resume makes the day before first the last one of the latest pause. A pause that would not have
// lasted a day is removed.
func (e storedEnrollment) resume(ctx context.Context, tx pgx.Tx, first time.Time) error {
	if e.pauseID == nil {
		return httpapi.ErrConflict
	}

	statement, args := `DELETE FROM learning.enrollment_pauses WHERE organization_id = $1 AND id = $2`, []any{e.orgID, e.pauseID}
	if e.pauseFrom != nil && first.After(*e.pauseFrom) {
		statement = `UPDATE learning.enrollment_pauses SET to_date = $3 WHERE organization_id = $1 AND id = $2`

		args = append(args, dayBefore(first))
	}

	if _, err := tx.Exec(ctx, statement, args...); err != nil {
		return fmt.Errorf("end pause: %w", err)
	}

	return e.set(ctx, tx, statusActive, nil)
}
