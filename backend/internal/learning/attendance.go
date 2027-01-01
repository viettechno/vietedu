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
	maxMarks        = 300
	maxMarkReason   = 200
	sessionDone     = "COMPLETED"
	sessionCanceled = "CANCELLED"

	markNone    = "NOT_MARKED"
	markExcused = "EXCUSED"

	fieldMarks = "marks"
)

// markStatuses are what someone can be marked as. NOT_MARKED takes a mark back.
var markStatuses = []string{"PRESENT", "LATE", "ABSENT", markExcused, markNone}

var (
	errNotToday          = &httpapi.Error{Status: http.StatusConflict, Code: "session_not_today"}
	errAttendanceChanged = &httpapi.Error{Status: http.StatusConflict, Code: "attendance_changed"}
	errConsentRefused    = &httpapi.Error{Status: http.StatusConflict, Code: "consent_refused"}
)

// attendsOn holds for an enrollment e whose student has lessons on day, an SQL
// date. enrollmentPeriod explains the rule.
func attendsOn(day string) string {
	return `(e.starts_on <= ` + day + ` AND (e.status IN ('ACTIVE', 'SUSPENDED')
			OR (e.status IN ('COMPLETED', 'WITHDRAWN') AND e.ends_on >= ` + day + `))
		AND NOT EXISTS (SELECT FROM learning.enrollment_pauses p
			WHERE p.organization_id = e.organization_id AND p.enrollment_id = e.id
			  AND p.from_date <= ` + day + ` AND coalesce(p.to_date >= ` + day + `, true)))`
}

const (
	// sessionDay is the date of a session s in Vietnam.
	sessionDay = `(s.starts_at AT TIME ZONE 'Asia/Ho_Chi_Minh')::date`

	// refused holds for a consent that stops new attendance (CON-04). No answer
	// yet, PENDING, only warns.
	refused = `IN ('DECLINED', 'WITHDRAWN')`
)

// unmarked counts who still has to be marked in a session s that has begun, or
// in which someone was marked before that.
// Someone whose guardian refused consent cannot be.
var unmarked = `CASE WHEN s.status = 'CANCELLED' OR (s.status = 'SCHEDULED' AND s.starts_at > now()) THEN 0 ELSE (
	SELECT count(*) FROM (
		SELECT e.student_id FROM learning.enrollments e
		WHERE e.organization_id = s.organization_id AND e.class_id = s.class_id AND ` + attendsOn(sessionDay) + `
		UNION SELECT a.student_id FROM learning.attendance_records a
		WHERE a.organization_id = s.organization_id AND a.session_id = s.id AND a.makeup_for_session_id IS NOT NULL) e
	JOIN learning.students v ON v.organization_id = s.organization_id AND v.id = e.student_id
	WHERE NOT EXISTS (SELECT FROM learning.attendance_records a WHERE a.organization_id = s.organization_id
		AND a.session_id = s.id AND a.student_id = e.student_id AND a.status <> 'NOT_MARKED')
	  AND ` + consentOf("v") + ` NOT ` + refused + `) END`

type attendance struct {
	StudentID uuid.UUID `json:"student_id"`
	Code      string    `json:"code"`
	FullName  string    `json:"full_name"`
	Consent   string    `json:"consent"`
	Status    string    `json:"status"`
	Version   int       `json:"version"`
	Markable  bool      `json:"markable"`
	MarkedBy  string    `json:"marked_by"`
	// Missed: they were absent, or the center canceled the lesson. Whoever misses a
	// makeup still makes up for the first lesson, not for that one.
	Missed    bool          `json:"missed"`
	Makeup    *makeup       `json:"makeup"`
	MakeupFor *missedLesson `json:"makeup_for"`
	// Overdue: tuition of any class is overdue. It never stops attendance.
	Overdue bool `json:"overdue"`
	// OverdueAmount is only for those who may see what is owed.
	OverdueAmount *int64 `json:"overdue_amount"`

	recordID     *uuid.UUID
	enrollmentID uuid.UUID
	marker       *uuid.UUID
	archived     bool
	erased       bool
	// owed: the lesson that MakeupFor names is still missed.
	owed bool
}

type correction struct {
	StudentID uuid.UUID `json:"student_id"`
	OldStatus string    `json:"old_status"`
	NewStatus string    `json:"new_status"`
	Reason    string    `json:"reason"`
	ChangedBy string    `json:"changed_by"`
	ChangedAt time.Time `json:"changed_at"`

	changer *uuid.UUID
}

type attendanceSheet struct {
	Session     session      `json:"session"`
	CanMark     bool         `json:"can_mark"`
	Ended       bool         `json:"ended"`
	CanMakeUp   bool         `json:"can_make_up"`
	Students    []attendance `json:"students"`
	Corrections []correction `json:"corrections"`
}

// taughtSession is a session as far as marking it is concerned.
type taughtSession struct {
	id, classID uuid.UUID
	status      string
	starts      time.Time
	ends        time.Time
}

// readAttendance lists who has a session, who makes up for another one there, and
// who was marked in it although their enrollment has changed since. It does not go
// through visibleStudents: a teacher must be able to mark a past lesson of someone
// who has left meanwhile.
func readAttendance(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, of taughtSession) ([]attendance, error) {
	rows, err := tx.Query(ctx, `
		SELECT v.id, v.code, v.full_name, `+consentOf("v")+`, coalesce(a.status, 'NOT_MARKED'), coalesce(a.version, 0),
			a.id, CASE WHEN a.status <> 'NOT_MARKED' OR a.makeup_for_session_id IS NOT NULL THEN a.enrollment_id ELSE e.id END, a.marked_by,
			v.archived_at IS NULL AND a.makeup_for_session_id IS NULL
				AND ((s.status = 'CANCELLED' AND NOT s.retired) OR coalesce(a.status IN ('ABSENT', 'EXCUSED'), false)),
			`+makeupOf+`, `+missedBy+`, `+stillOwed+`, v.archived_at IS NOT NULL,
			v.erased_at IS NOT NULL
		FROM learning.students v
		JOIN learning.class_sessions s ON s.organization_id = v.organization_id AND s.id = $2
		LEFT JOIN learning.attendance_records a ON a.organization_id = v.organization_id AND a.session_id = s.id AND a.student_id = v.id
		LEFT JOIN learning.enrollments e ON e.organization_id = v.organization_id AND e.class_id = s.class_id
			AND e.student_id = v.id AND `+attendsOn(sessionDay)+`
		WHERE v.organization_id = $1 AND (e.id IS NOT NULL OR a.status <> 'NOT_MARKED' OR a.makeup_for_session_id IS NOT NULL)
		ORDER BY substring(v.name_key FROM '[^ ]+$'), v.name_key, v.id`, orgID, of.id)
	if err != nil {
		return nil, fmt.Errorf("read attendance: %w", err)
	}

	users := []uuid.UUID{}

	students, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (attendance, error) {
		var found attendance

		err := row.Scan(&found.StudentID, &found.Code, &found.FullName, &found.Consent, &found.Status, &found.Version,
			&found.recordID, &found.enrollmentID, &found.marker, &found.Missed, &found.Makeup, &found.MakeupFor, &found.owed, &found.archived,
			&found.erased)
		found.Markable = !found.erased && (found.Status != markNone || !consentStops(found.Consent))

		if found.marker != nil && found.Status != markNone {
			users = append(users, *found.marker)
		}

		return found, err
	})
	if err != nil {
		return nil, fmt.Errorf("read attendance: %w", err)
	}

	names, err := identity.DisplayNames(ctx, tx, users)
	if err != nil {
		return nil, err
	}

	for i, found := range students {
		if found.marker != nil && found.Status != markNone {
			students[i].MarkedBy = names[*found.marker]
		}
	}

	return students, nil
}

// readCorrections lists the changes of what had been marked, latest first.
func readCorrections(ctx context.Context, tx pgx.Tx, orgID, sessionID uuid.UUID) ([]correction, error) {
	rows, err := tx.Query(ctx, `
		SELECT a.student_id, c.old_status, c.new_status, coalesce(c.reason, ''), c.changed_by, c.changed_at
		FROM learning.attendance_changes c
		JOIN learning.attendance_records a ON a.organization_id = c.organization_id AND a.id = c.attendance_id
		WHERE c.organization_id = $1 AND a.session_id = $2 AND c.old_status <> 'NOT_MARKED'
		ORDER BY c.changed_at DESC, c.id DESC`, orgID, sessionID)
	if err != nil {
		return nil, fmt.Errorf("read corrections: %w", err)
	}

	users := []uuid.UUID{}

	corrections, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (correction, error) {
		var found correction

		err := row.Scan(&found.StudentID, &found.OldStatus, &found.NewStatus, &found.Reason, &found.changer, &found.ChangedAt)
		if found.changer != nil {
			users = append(users, *found.changer)
		}

		return found, err
	})
	if err != nil {
		return nil, fmt.Errorf("read corrections: %w", err)
	}

	names, err := identity.DisplayNames(ctx, tx, users)
	if err != nil {
		return nil, err
	}

	for i, found := range corrections {
		if found.changer != nil {
			corrections[i].ChangedBy = names[*found.changer]
		}
	}

	return corrections, nil
}

func (s *Service) readSheet(ctx context.Context, tx pgx.Tx, member identity.Member, id uuid.UUID) (attendanceSheet, error) {
	if !member.Can(identity.AttendanceView) && !member.Can(identity.AttendanceMarkOwn) {
		return attendanceSheet{}, httpapi.ErrForbidden
	}

	found, err := findSession(ctx, tx, member, id, member.Can(identity.AttendanceView))
	if err != nil {
		return attendanceSheet{}, err
	}

	sheet := attendanceSheet{Ended: !s.Now().Before(found.ends)}

	if sheet.Session, err = readSession(ctx, tx, member, id); err != nil {
		return attendanceSheet{}, err
	}

	if member.Can(identity.AttendanceMarkOwn) {
		_, err := findSession(ctx, tx, member, id, member.Can(identity.AttendanceMark))
		if err != nil && !errors.Is(err, httpapi.ErrNotFound) {
			return attendanceSheet{}, err
		}

		sheet.CanMark = err == nil && s.checkMarkable(found) == nil

		_, err = findOwnSession(ctx, tx, member, id, member.Can(identity.AttendanceMark))
		if err != nil && !errors.Is(err, httpapi.ErrNotFound) {
			return attendanceSheet{}, err
		}

		sheet.CanMakeUp = err == nil
	}

	if sheet.Students, err = readAttendance(ctx, tx, member.OrganizationID, found); err != nil {
		return attendanceSheet{}, err
	}

	if err := s.warnOverdue(ctx, tx, member, found, sheet.Students); err != nil {
		return attendanceSheet{}, err
	}

	sheet.Corrections, err = readCorrections(ctx, tx, member.OrganizationID, id)

	return sheet, err
}

// warnOverdue tells whose tuition is overdue. Teachers do not learn how much.
func (s *Service) warnOverdue(ctx context.Context, tx pgx.Tx, member identity.Member, of taughtSession, students []attendance) error {
	// Nobody is at a canceled lesson to be reminded.
	if s.Billing == nil || of.status == sessionCanceled {
		return nil
	}

	ids := make([]uuid.UUID, len(students))
	for i, student := range students {
		ids[i] = student.StudentID
	}

	overdue, err := s.Billing.Overdue(ctx, tx, member.OrganizationID, ids)
	if err != nil {
		return err
	}

	for i, student := range students {
		amount, late := overdue[student.StudentID]
		students[i].Overdue = late

		if late && member.Can(identity.PaymentRecord) {
			students[i].OverdueAmount = &amount
		}
	}

	return nil
}

// checkMarkable refuses a session that is canceled or on a later day. Earlier on
// its own day is fine: people come before the lesson begins.
func (s *Service) checkMarkable(of taughtSession) error {
	if of.status == sessionCanceled {
		return httpapi.ErrConflict
	}

	if !of.starts.Before(dayAfter(s.today())) {
		return errNotToday
	}

	return nil
}

func (s *Service) handleGetAttendance(w http.ResponseWriter, r *http.Request) error {
	return sendOne(s, w, r, "sessionId", identity.ClassViewOwn, s.readSheet)
}

type attendanceMark struct {
	StudentID uuid.UUID `json:"student_id"`
	Status    string    `json:"status"`
	Version   int       `json:"version"`
}

type attendanceRequest struct {
	Marks  []attendanceMark `json:"marks"`
	Reason string           `json:"reason"`
}

func (r *attendanceRequest) clean() error {
	if len(r.Marks) == 0 {
		return httpapi.ErrRequired.On(fieldMarks)
	}

	if len(r.Marks) > maxMarks {
		return httpapi.ErrInvalidRequest.On(fieldMarks)
	}

	seen := map[uuid.UUID]bool{}

	for _, mark := range r.Marks {
		if seen[mark.StudentID] || mark.Version < 0 || !slices.Contains(markStatuses, mark.Status) {
			return httpapi.ErrInvalidRequest.On(fieldMarks)
		}

		seen[mark.StudentID] = true
	}

	if r.Reason = strings.TrimSpace(r.Reason); r.Reason == "" {
		return nil
	}

	var err error

	r.Reason, err = textinput.Line(fieldReason, r.Reason, maxMarkReason)

	return err
}

func (s *Service) handleMarkAttendance(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "sessionId")
	if err != nil {
		return err
	}

	request, err := httpapi.ReadJSON[attendanceRequest](w, r)
	if err != nil {
		return err
	}

	if err := request.clean(); err != nil {
		return err
	}

	var sheet attendanceSheet

	if err := s.inOrg(r, identity.AttendanceMarkOwn, func(tx pgx.Tx, member identity.Member) error {
		if err := s.markAttendance(r.Context(), tx, member, id, request); err != nil {
			return err
		}

		sheet, err = s.readSheet(r.Context(), tx, member, id)

		return err
	}); err != nil {
		return err
	}

	httpapi.WriteJSON(w, http.StatusOK, sheet)

	return nil
}

// markAttendance stores every mark of request or none. Sending the same request
// again changes nothing: a student who already has the status is left alone,
// and one whom someone else changed since is refused by the version.
func (s *Service) markAttendance(ctx context.Context, tx pgx.Tx, member identity.Member, id uuid.UUID, request attendanceRequest) error {
	orgID := member.OrganizationID

	if err := lockTeaching(ctx, tx, orgID); err != nil {
		return err
	}

	found, err := findSession(ctx, tx, member, id, member.Can(identity.AttendanceMark))
	if err != nil {
		return err
	}

	if err := s.checkMarkable(found); err != nil {
		return err
	}

	ids := make([]uuid.UUID, 0, len(request.Marks))
	for _, mark := range request.Marks {
		ids = append(ids, mark.StudentID)
	}

	if err := lockStudents(ctx, tx, orgID, ids...); err != nil {
		return err
	}

	students, err := readAttendance(ctx, tx, orgID, found)
	if err != nil {
		return err
	}

	changes, err := changedMarks(students, request, !s.Now().Before(found.ends))
	if err != nil || len(changes) == 0 {
		return err
	}

	for _, change := range changes {
		if err := change.store(ctx, tx, member, id, request.Reason); err != nil {
			return err
		}
	}

	if err := s.followMarks(ctx, tx, member, found, changes); err != nil {
		return err
	}

	// Who was changed to what, and why, is in attendance_changes.
	return audit.Record(ctx, tx, audit.Entry{
		Action: "attendance.mark", EntityType: entitySession, EntityID: id, After: map[string]int{"students": len(changes)},
	})
}

// followMarks makes makeups, the session and tuition follow changes.
func (s *Service) followMarks(ctx context.Context, tx pgx.Tx, member identity.Member, of taughtSession, changes []markChange) error {
	// A mark kept a makeup that had become the student's own lesson meanwhile.
	if err := freeMootMakeups(ctx, tx, member.OrganizationID); err != nil {
		return err
	}

	if err := settleSession(ctx, tx, member.OrganizationID, of); err != nil {
		return err
	}

	return s.attended(ctx, tx, member, changes)
}

// lockStudents keeps the consent of students as it is. Recording an answer locks
// the student too, so a refusal is either seen after this or comes later.
func lockStudents(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, ids ...uuid.UUID) error {
	if _, err := tx.Exec(ctx, `
		SELECT FROM learning.students WHERE organization_id = $1 AND id = ANY ($2) ORDER BY id FOR SHARE`, orgID, ids); err != nil {
		return fmt.Errorf("lock students: %w", err)
	}

	return nil
}

// markChange gives a student of a session a new status.
type markChange struct {
	attendance

	next string
}

// changedMarks checks request against students, the session as it is now, and
// returns what it changes. Changing a mark once the session has ended takes a reason.
func changedMarks(students []attendance, request attendanceRequest, ended bool) ([]markChange, error) {
	current := make(map[uuid.UUID]attendance, len(students))
	for _, student := range students {
		current[student.StudentID] = student
	}

	changes := []markChange{}

	for _, mark := range request.Marks {
		student, ok := current[mark.StudentID]

		if !ok && mark.Status == markNone {
			continue // Taken back already, and with it the student left the list.
		}

		if !ok {
			// Not in this class on that day, perhaps since a moment ago.
			return nil, errAttendanceChanged
		}

		if mark.Status == student.Status {
			continue
		}

		if err := student.checkMark(mark); err != nil {
			return nil, err
		}

		if ended && student.Status != markNone && request.Reason == "" {
			return nil, httpapi.ErrRequired.On(fieldReason)
		}

		changes = append(changes, markChange{student, mark.Status})
	}

	return changes, nil
}

// checkMark reports why a student cannot get a new mark.
func (a attendance) checkMark(mark attendanceMark) error {
	switch {
	case mark.Version != a.Version:
		return errAttendanceChanged
	case a.erased: // Correcting a mark takes a reason, which could name them again.
		return errErased
	case !a.Markable:
		return errConsentRefused
	case a.Makeup.stands() && !absent(mark.Status):
		// They cannot have been there and make up for it as well.
		return errHasMakeup
	case a.MakeupFor != nil && !a.owed && !absent(mark.Status) && mark.Status != markNone:
		return errNotMissed // The other way round: they were there after all.
	default:
		return nil
	}
}

func (c markChange) store(ctx context.Context, tx pgx.Tx, member identity.Member, sessionID uuid.UUID, reason string) error {
	var recordID uuid.UUID

	if err := tx.QueryRow(ctx, `
		INSERT INTO learning.attendance_records AS a
			(organization_id, session_id, student_id, enrollment_id, status, version, marked_by, marked_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, clock_timestamp())
		ON CONFLICT (organization_id, session_id, student_id) DO UPDATE SET enrollment_id = excluded.enrollment_id,
			status = excluded.status, version = excluded.version, marked_by = excluded.marked_by, marked_at = excluded.marked_at
		RETURNING id`,
		member.OrganizationID, sessionID, c.StudentID, c.enrollmentID, c.next, c.Version+1, member.UserID).Scan(&recordID); violates(err, "one_makeup_per_missed") {
		return errAlreadyMadeUp // In another session, after this one had been missed.
	} else if err != nil {
		return fmt.Errorf("store attendance: %w", err)
	}

	var old *string
	if c.recordID != nil {
		old = &c.Status
	}

	if c.Status == markNone {
		reason = "" // It is about the marks that were corrected, not the new ones.
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO learning.attendance_changes
			(organization_id, attendance_id, version, old_status, new_status, reason, changed_by, changed_at)
		VALUES ($1, $2, $3, $4, $5, nullif($6, ''), $7, clock_timestamp())`,
		member.OrganizationID, recordID, c.Version+1, old, c.next, reason, member.UserID); err != nil {
		return fmt.Errorf("log attendance: %w", err)
	}

	return nil
}

// settleSession makes the status of a session follow its attendance. The first
// mark completes it, and keeps who taught it from later changes of the class.
// Taking back the last mark, as after choosing the wrong lesson, undoes that, so
// that it can be moved or canceled again.
func settleSession(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, of taughtSession) error {
	var held bool

	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM learning.attendance_records
		WHERE organization_id = $1 AND session_id = $2 AND status <> 'NOT_MARKED')`, orgID, of.id).Scan(&held); err != nil {
		return fmt.Errorf("check attendance: %w", err)
	}

	if held == (of.status == sessionDone) {
		return nil
	}

	status := sessionPlanned
	if held {
		status = sessionDone
	}

	if _, err := tx.Exec(ctx, `UPDATE learning.class_sessions SET status = $3 WHERE organization_id = $1 AND id = $2`,
		orgID, of.id, status); err != nil {
		return fmt.Errorf("update session: %w", err)
	}

	if !held {
		return retireSession(ctx, tx, orgID, of)
	}

	return keepTeachers(ctx, tx, orgID, of.classID, `s.id = $3`, of.id)
}

// retireSession cancels a session that is planned again although the schedule
// changed, or the class ended, while it counted as held. Neither could drop it
// then, and nothing else would. A lesson that has begun stays, as it does when a
// schedule changes: it may only need to be marked again.
func retireSession(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, of taughtSession) error {
	tag, err := tx.Exec(ctx, `
		UPDATE learning.class_sessions s SET `+retired+` FROM learning.classes k
		WHERE s.organization_id = $1 AND s.id = $2 AND k.organization_id = s.organization_id AND k.id = s.class_id
		  AND CASE WHEN k.status = 'ENDED' THEN NOT EXISTS (SELECT FROM learning.enrollments e
				WHERE e.organization_id = s.organization_id AND e.class_id = s.class_id AND `+attendsOn(sessionDay)+`)
				AND NOT EXISTS (SELECT FROM learning.attendance_records a WHERE a.organization_id = s.organization_id
					AND a.session_id = s.id AND a.makeup_for_session_id IS NOT NULL)
			ELSE s.starts_at > now() AND s.starts_at = (s.planned_date + s.planned_time) AT TIME ZONE 'Asia/Ho_Chi_Minh'
				AND NOT EXISTS (SELECT FROM learning.class_schedules c WHERE c.organization_id = s.organization_id
					AND c.id = s.schedule_id AND coalesce(c.valid_to >= s.planned_date, true)) END`, orgID, of.id)
	if err != nil {
		return fmt.Errorf("retire session: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return nil
	}

	if err := freeMootMakeups(ctx, tx, orgID); err != nil {
		return err
	}

	// The lesson of the new schedule was not made while this one stood for it.
	return reviseSessions(ctx, tx, orgID, of.classID, dayBefore(of.starts.In(vietnam)))
}

// keepTeachers stores the teachers a class has now as those of its sessions s
// for which condition, on $3, holds. It leaves alone sessions that have theirs.
func keepTeachers(ctx context.Context, tx pgx.Tx, orgID, classID uuid.UUID, condition string, value any) error {
	if _, err := tx.Exec(ctx, `
		INSERT INTO learning.session_teachers (organization_id, session_id, membership_id, role, taught_minutes)
		SELECT s.organization_id, s.id, t.membership_id, t.role, (extract(epoch FROM s.ends_at - s.starts_at) / 60)::int
		FROM learning.class_sessions s
		JOIN learning.class_teachers t ON t.organization_id = s.organization_id AND t.class_id = s.class_id
		WHERE s.organization_id = $1 AND s.class_id = $2 AND `+condition+` AND NOT EXISTS (SELECT FROM learning.session_teachers x
			WHERE x.organization_id = s.organization_id AND x.session_id = s.id)`, orgID, classID, value); err != nil {
		return fmt.Errorf("keep session teachers: %w", err)
	}

	return nil
}
