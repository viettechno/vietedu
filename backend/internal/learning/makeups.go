package learning

import (
	"context"
	"fmt"
	"net/http"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/platform/audit"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
)

var (
	errNotMissed        = &httpapi.Error{Status: http.StatusConflict, Code: "not_missed"}
	errAlreadyMadeUp    = &httpapi.Error{Status: http.StatusConflict, Code: "already_made_up"}
	errHasMakeup        = &httpapi.Error{Status: http.StatusConflict, Code: "has_makeup"}
	errAlreadyInSession = &httpapi.Error{Status: http.StatusConflict, Code: "already_in_session"}
)

// missedLesson is the lesson that a student of another one makes up for.
type missedLesson struct {
	SessionID uuid.UUID `json:"session_id"`
	ClassName string    `json:"class_name"`
	Date      string    `json:"date"`
}

// makeup is the lesson in which a student makes up for a missed one.
type makeup struct {
	missedLesson

	StartTime string `json:"start_time"`
	Status    string `json:"status"`
}

// absent reports whether a mark means that the student was not there.
func absent(status string) bool { return status == "ABSENT" || status == markExcused }

// stands reports whether a makeup counts: it is still to come, or was attended.
func (m *makeup) stands() bool { return m != nil && !absent(m.Status) }

const (
	// makeupOf is the makeup of student v for session s, the one that counts first.
	makeupOf = `(SELECT json_build_object('session_id', m.id, 'class_name', k.name,
			'date', to_char(m.starts_at AT TIME ZONE 'Asia/Ho_Chi_Minh', 'YYYY-MM-DD'),
			'start_time', to_char(m.starts_at AT TIME ZONE 'Asia/Ho_Chi_Minh', 'HH24:MI'), 'status', x.status)
		FROM learning.attendance_records x
		JOIN learning.class_sessions m ON m.organization_id = x.organization_id AND m.id = x.session_id
		JOIN learning.classes k ON k.organization_id = m.organization_id AND k.id = m.class_id
		WHERE x.organization_id = s.organization_id AND x.makeup_for_session_id = s.id AND x.student_id = v.id
		ORDER BY x.status IN ('ABSENT', 'EXCUSED'), m.starts_at DESC, m.id LIMIT 1)`

	// missedBy is the lesson that attendance record a makes up for.
	missedBy = `(SELECT json_build_object('session_id', m.id, 'class_name', k.name,
			'date', to_char(m.starts_at AT TIME ZONE 'Asia/Ho_Chi_Minh', 'YYYY-MM-DD'))
		FROM learning.class_sessions m JOIN learning.classes k ON k.organization_id = m.organization_id AND k.id = m.class_id
		WHERE m.organization_id = a.organization_id AND m.id = a.makeup_for_session_id)`

	// stillOwed holds while the lesson that record a makes up for is still missed.
	stillOwed = `EXISTS (SELECT FROM learning.class_sessions m
		LEFT JOIN learning.attendance_records x ON x.organization_id = m.organization_id AND x.session_id = m.id AND x.student_id = a.student_id
		WHERE m.organization_id = a.organization_id AND m.id = a.makeup_for_session_id
		  AND ((m.status = 'CANCELLED' AND NOT m.retired) OR x.status IN ('ABSENT', 'EXCUSED')))`
)

type makeupRequest struct {
	SessionID uuid.UUID `json:"session_id"`
	// Replaces is the session of the makeup that counted when the member chose.
	Replaces *uuid.UUID `json:"replaces"`
}

// checkSeen refuses a change by someone who saw another makeup than the one that
// counts now, or none: a colleague has just arranged something with the parent.
func (a attendance) checkSeen(seen *uuid.UUID) error {
	if a.Makeup.stands() != (seen != nil) || (seen != nil && a.Makeup.SessionID != *seen) {
		return errAttendanceChanged
	}

	return nil
}

func (s *Service) handleBookMakeup(w http.ResponseWriter, r *http.Request) error {
	request, err := httpapi.ReadJSON[makeupRequest](w, r)
	if err != nil {
		return err
	}

	return s.changeMakeup(w, r, func(ctx context.Context, tx pgx.Tx, member identity.Member, missed taughtSession, student attendance) error {
		return bookMakeup(ctx, tx, member, missed, student, request)
	})
}

func (s *Service) handleCancelMakeup(w http.ResponseWriter, r *http.Request) error {
	seen, err := uuid.Parse(r.URL.Query().Get("session_id"))
	if err != nil {
		return httpapi.ErrInvalidRequest.On("session_id")
	}

	return s.changeMakeup(w, r, func(ctx context.Context, tx pgx.Tx, member identity.Member, missed taughtSession, student attendance) error {
		if !student.Makeup.stands() {
			return nil
		}

		if err := student.checkSeen(&seen); err != nil {
			return err
		}

		return cancelMakeup(ctx, tx, member.OrganizationID, missed.id, student)
	})
}

// changeMakeup answers a request about the makeup of the student in the path for
// the session in the path: it runs change and sends the sheet of that session.
func (s *Service) changeMakeup(w http.ResponseWriter, r *http.Request,
	change func(ctx context.Context, tx pgx.Tx, member identity.Member, missed taughtSession, student attendance) error,
) error {
	sessionID, err := pathID(r, "sessionId")
	if err != nil {
		return err
	}

	studentID, err := pathID(r, "studentId")
	if err != nil {
		return err
	}

	var sheet attendanceSheet

	if err := s.inOrg(r, identity.AttendanceMarkOwn, func(tx pgx.Tx, member identity.Member) error {
		ctx := r.Context()

		if err := lockTeaching(ctx, tx, member.OrganizationID); err != nil {
			return err
		}

		missed, err := findOwnSession(ctx, tx, member, sessionID, member.Can(identity.AttendanceMark))
		if err != nil {
			return err
		}

		if err := lockStudents(ctx, tx, member.OrganizationID, studentID); err != nil {
			return err
		}

		student, err := findAttendance(ctx, tx, member.OrganizationID, missed, studentID)
		if err != nil {
			return err
		}

		if student == nil {
			return httpapi.ErrNotFound
		}

		if err := change(ctx, tx, member, missed, *student); err != nil {
			return err
		}

		sheet, err = s.readSheet(ctx, tx, member, sessionID)

		return err
	}); err != nil {
		return err
	}

	httpapi.WriteJSON(w, http.StatusOK, sheet)

	return nil
}

// findAttendance returns a student of a session, or nil if they are not in it.
func findAttendance(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, of taughtSession, studentID uuid.UUID) (*attendance, error) {
	students, err := readAttendance(ctx, tx, orgID, of)
	if err != nil {
		return nil, err
	}

	at := slices.IndexFunc(students, func(a attendance) bool { return a.StudentID == studentID })
	if at < 0 {
		return nil, nil //nolint:nilnil // Not being there is an answer, not a failure.
	}

	return &students[at], nil
}

// bookMakeup puts student, who missed a session, into another one, instead of
// where they were to make up for it so far. The caller holds lockTeaching and
// has locked the student.
func bookMakeup(ctx context.Context, tx pgx.Tx, member identity.Member, missed taughtSession, student attendance, request makeupRequest) error {
	orgID, targetID := member.OrganizationID, request.SessionID

	// Whoever books must be able to mark both: this shows the student to the other class.
	target, err := findOwnSession(ctx, tx, member, targetID, member.Can(identity.AttendanceMark))
	if err != nil {
		return err
	}

	if err := checkBookable(missed, target, student); err != nil {
		return err
	}

	if student.Makeup.stands() && student.Makeup.SessionID == targetID {
		return nil
	}

	if err := student.checkSeen(request.Replaces); err != nil {
		return err
	}

	if student.Makeup.stands() {
		if err := cancelMakeup(ctx, tx, orgID, missed.id, student); err != nil {
			return err
		}
	}

	there, err := findAttendance(ctx, tx, orgID, target, student.StudentID)
	if err != nil {
		return err
	}

	if there != nil {
		return errAlreadyInSession
	}

	if _, err := clearDropped(ctx, tx, orgID, missed.id, student.StudentID, nil); err != nil {
		return err
	}

	// A record can be left from a makeup that was called off.
	if _, err := tx.Exec(ctx, `
		WITH booked AS (
			INSERT INTO learning.attendance_records AS a (organization_id, session_id, student_id, enrollment_id, makeup_for_session_id)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (organization_id, session_id, student_id) DO UPDATE SET enrollment_id = excluded.enrollment_id,
				makeup_for_session_id = excluded.makeup_for_session_id, version = a.version + 1
			RETURNING organization_id, id, version)
		`+logUnmarked+` booked`, orgID, targetID, student.StudentID, student.enrollmentID, missed.id); err != nil {
		return fmt.Errorf("book makeup: %w", err)
	}

	return audit.Record(ctx, tx, audit.Entry{
		Action: "makeup.book", EntityType: entitySession, EntityID: targetID,
		After: map[string]uuid.UUID{ofStudent: student.StudentID, "missed_session_id": missed.id},
	})
}

// checkBookable reports why student cannot make up for missed in target.
func checkBookable(missed, target taughtSession, student attendance) error {
	switch {
	case student.archived:
		return &httpapi.Error{Status: errStudentArchived.Status, Code: errStudentArchived.Code}
	case !student.Missed:
		return errNotMissed
	case consentStops(student.Consent):
		return errConsentRefused
	case target.id == missed.id || target.status == sessionCanceled:
		return httpapi.ErrConflict
	default:
		return nil
	}
}

// logUnmarked logs a new version of records that are not marked, before and after.
const logUnmarked = `
	INSERT INTO learning.attendance_changes
		(organization_id, attendance_id, version, old_status, new_status, changed_by, changed_at)
	SELECT organization_id, id, version, 'NOT_MARKED', 'NOT_MARKED', platform.current_user_id(), clock_timestamp() FROM`

// cancelMakeup calls off a makeup that has not been marked.
func cancelMakeup(ctx context.Context, tx pgx.Tx, orgID, missedID uuid.UUID, student attendance) error {
	if student.Makeup.Status != markNone {
		return errAlreadyMadeUp
	}

	if err := freeMakeups(ctx, tx, orgID, `NULL`, `a.makeup_for_session_id = $2 AND a.student_id = $3`, missedID, student.StudentID); err != nil {
		return err
	}

	return audit.Record(ctx, tx, audit.Entry{
		Action: "makeup.cancel", EntityType: entitySession, EntityID: student.Makeup.SessionID,
		Before: map[string]uuid.UUID{ofStudent: student.StudentID, "missed_session_id": missedID},
	})
}

// lostMakeup holds for a makeup a whose session is canceled or has become a
// lesson of the student's own.
var lostMakeup = `EXISTS (SELECT FROM learning.class_sessions s
	WHERE s.organization_id = a.organization_id AND s.id = a.session_id AND (s.status = 'CANCELLED'
		OR EXISTS (SELECT FROM learning.enrollments e WHERE e.organization_id = s.organization_id
			AND e.class_id = s.class_id AND e.student_id = a.student_id AND ` + attendsOn(sessionDay) + `)))`

// mootMakeup holds for a makeup a that cannot or need not take place: its session
// is canceled, the student has that lesson anyway or is archived, or they did not
// miss the other one: they were there after all, or had left the class or paused
// before the lesson that the center canceled.
var mootMakeup = `(NOT ` + stillOwed + ` OR EXISTS (SELECT FROM learning.students v
		WHERE v.organization_id = a.organization_id AND v.id = a.student_id AND v.archived_at IS NOT NULL)
	OR ` + lostMakeup + `
	OR EXISTS (SELECT FROM learning.class_sessions s
		JOIN learning.enrollments e ON e.organization_id = s.organization_id AND e.id = a.enrollment_id
		WHERE s.organization_id = a.organization_id AND s.id = a.makeup_for_session_id AND s.status = 'CANCELLED'
		  AND NOT ` + attendsOn(sessionDay) + `))`

// freeMootMakeups takes students out of the sessions where they no longer make up
// for another one. Whatever changes sessions or enrollments calls it. Those who
// still have to make up for it are listed as such: see readOwed.
func freeMootMakeups(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) error {
	return freeMakeups(ctx, tx, orgID, `CASE WHEN `+stillOwed+` AND `+lostMakeup+` THEN a.makeup_for_session_id END`, mootMakeup)
}

// freeMakeups takes the unmarked makeups a for which condition holds out of
// their sessions, and keeps dropped, an SQL expression, as the lesson that staff
// have to be told about. $1 is the organization.
func freeMakeups(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, dropped, condition string, args ...any) error {
	if _, err := tx.Exec(ctx, `
		WITH freed AS (
			UPDATE learning.attendance_records a SET makeup_for_session_id = NULL, dropped_makeup_for = coalesce(`+dropped+`, dropped_makeup_for), version = version + 1
			WHERE a.organization_id = $1 AND a.makeup_for_session_id IS NOT NULL AND a.status = 'NOT_MARKED' AND `+condition+`
			RETURNING a.organization_id, a.id, a.version)
		`+logUnmarked+` freed`, append([]any{orgID}, args...)...); err != nil {
		return fmt.Errorf("free makeups: %w", err)
	}

	return nil
}
