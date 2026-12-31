package learning

import (
	"context"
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
	// owedDays is how far back missed lessons are listed.
	owedDays = 180
	// madeUpAhead is how long before a canceled lesson one that was added to the
	// class can stand for it.
	madeUpAhead = 31
)

// MissedLesson is a lesson that a student did not have, as far as tuition is concerned.
type MissedLesson struct {
	EnrollmentID uuid.UUID
	Policy       *uuid.UUID // that applies now. nil: the enrollment is not charged yet
	Month        string     // in which it is charged, such as 2027-01
	PeriodDay    int        // on which the months of the class begin
	Excused      bool
}

// droppedMakeup is a makeup that was called off because it could not take place,
// not by someone who chose to.
type droppedMakeup struct {
	missedLesson

	StartTime string `json:"start_time"`
	// Canceled: that lesson was. Otherwise the student has it as their own now.
	Canceled bool `json:"canceled"`
}

// owedLesson is a missed lesson that a student has not made up for.
type owedLesson struct {
	missedLesson

	Canceled bool   `json:"canceled"`
	Status   string `json:"status"`
	// Makeup is one that they missed as well.
	Makeup  *makeup        `json:"makeup"`
	Dropped *droppedMakeup `json:"dropped"`

	student StudentName
	on      time.Time
	weekly  bool // in the schedule, and not added to it
	charged MissedLesson
}

type owingStudent struct {
	StudentName

	Lessons []owedLesson `json:"lessons"`
}

type owedMakeups struct {
	Since    string         `json:"since"`
	Dropped  int            `json:"dropped"`
	Students []owingStudent `json:"students"`
}

// droppedFrom is the makeup of student v for session s that was called off.
const droppedFrom = `(SELECT json_build_object('session_id', m.id, 'class_name', k.name,
		'date', to_char(m.starts_at AT TIME ZONE 'Asia/Ho_Chi_Minh', 'YYYY-MM-DD'),
		'start_time', to_char(m.starts_at AT TIME ZONE 'Asia/Ho_Chi_Minh', 'HH24:MI'), 'canceled', m.status = 'CANCELLED')
	FROM learning.attendance_records x
	JOIN learning.class_sessions m ON m.organization_id = x.organization_id AND m.id = x.session_id
	JOIN learning.classes k ON k.organization_id = m.organization_id AND k.id = m.class_id
	WHERE x.organization_id = s.organization_id AND x.dropped_makeup_for = s.id AND x.student_id = v.id
	ORDER BY m.starts_at DESC, m.id LIMIT 1)`

// readMissed lists the lessons since a day that students missed and do not make
// up for, by student and time. Who has left the class or is archived is owed
// nothing, unless they are back in it, but whoever left can still expect a makeup that was dropped.
func readMissed(ctx context.Context, tx pgx.Tx, member identity.Member, since time.Time) ([]owedLesson, error) {
	var teacher *uuid.UUID
	if !member.Can(identity.AttendanceView) {
		teacher = &member.ID
	}

	rows, err := tx.Query(ctx, `
		SELECT v.id, v.code, v.full_name, `+consentOf("v")+`, e.id, s.id, k.name, `+sessionDay+`, s.status = 'CANCELLED',
			coalesce(a.status, 'NOT_MARKED'), s.planned_time IS NOT NULL, coalesce(e.policy_id, k.default_policy_id), `+periodMonth+`,
			k.tuition_day, `+makeupOf+`, `+droppedFrom+`
		FROM learning.class_sessions s
		JOIN `+visibleClasses+` k ON k.organization_id = s.organization_id AND k.id = s.class_id
		JOIN learning.enrollments e ON e.organization_id = s.organization_id AND e.class_id = s.class_id
		JOIN learning.students v ON v.organization_id = e.organization_id AND v.id = e.student_id
		LEFT JOIN learning.attendance_records a ON a.organization_id = s.organization_id AND a.session_id = s.id AND a.student_id = v.id
		WHERE s.organization_id = $1 AND s.starts_at >= $3 AND v.archived_at IS NULL
		  -- Whoever left as of an earlier day keeps the marks they have.
		  AND CASE WHEN a.status <> 'NOT_MARKED' THEN e.id = a.enrollment_id ELSE `+attendsOn(sessionDay)+` END
		  AND (NOT (e.status = 'WITHDRAWN' AND e.ends_on < `+sqlToday+`) OR EXISTS (SELECT FROM learning.enrollments n
			WHERE n.organization_id = e.organization_id AND n.class_id = e.class_id AND n.student_id = e.student_id
			  AND n.status IN ('ACTIVE', 'SUSPENDED')) OR EXISTS (SELECT FROM learning.attendance_records x
			WHERE x.organization_id = s.organization_id AND x.dropped_makeup_for = s.id AND x.student_id = v.id))
		  AND a.makeup_for_session_id IS NULL
		  AND ((s.status = 'CANCELLED' AND NOT s.retired) OR a.status IN ('ABSENT', 'EXCUSED'))
		ORDER BY substring(v.name_key FROM '[^ ]+$'), v.name_key, v.id, s.starts_at, s.id`, member.OrganizationID, teacher, since)
	if err != nil {
		return nil, fmt.Errorf("list missed lessons: %w", err)
	}

	missed, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (owedLesson, error) {
		var l owedLesson

		err := row.Scan(&l.student.ID, &l.student.Code, &l.student.FullName, &l.student.Consent, &l.charged.EnrollmentID, &l.SessionID, &l.ClassName,
			&l.on, &l.Canceled, &l.Status, &l.weekly, &l.charged.Policy, &l.charged.Month, &l.charged.PeriodDay, &l.Makeup, &l.Dropped)
		l.Date = l.on.Format(time.DateOnly)
		l.charged.Excused = l.Status == markExcused

		return l, err
	})
	if err != nil {
		return nil, fmt.Errorf("list missed lessons: %w", err)
	}

	return slices.DeleteFunc(missed, func(l owedLesson) bool { return l.Makeup.stands() }), nil
}

// readAdded returns the days of the lessons that were added to the schedule while
// each student of missed had lessons, in order.
func readAdded(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, missed []owedLesson, since time.Time) (map[uuid.UUID][]time.Time, error) {
	enrollments := make([]uuid.UUID, len(missed))
	for i, lesson := range missed {
		enrollments[i] = lesson.charged.EnrollmentID
	}

	rows, err := tx.Query(ctx, `
		SELECT e.id, `+sessionDay+` FROM learning.enrollments e
		JOIN learning.class_sessions s ON s.organization_id = e.organization_id AND s.class_id = e.class_id
		WHERE e.organization_id = $1 AND e.id = ANY ($2) AND s.status <> 'CANCELLED' AND s.planned_time IS NULL
		  AND s.starts_at >= $3 AND `+attendsOn(sessionDay)+`
		ORDER BY s.starts_at, s.id`, orgID, enrollments, since)
	if err != nil {
		return nil, fmt.Errorf("list added lessons: %w", err)
	}

	added := map[uuid.UUID][]time.Time{}

	var (
		enrollment uuid.UUID
		on         time.Time
	)

	if _, err := pgx.ForEachRow(rows, []any{&enrollment, &on}, func() error {
		added[enrollment] = append(added[enrollment], on)

		return nil
	}); err != nil {
		return nil, fmt.Errorf("list added lessons: %w", err)
	}

	return added, nil
}

// stillOwing leaves out of missed what nobody has to make up for: absences
// without an excuse, what tuition settles, and lessons the center canceled but
// gave the whole class on another day. Each added lesson stands for one canceled
// one. A dropped makeup stays in any case, because someone expects that lesson.
// The lessons of missed and added are in order of time for each enrollment.
func stillOwing(missed []owedLesson, settled []bool, added map[uuid.UUID][]time.Time) []owedLesson {
	owed := []owedLesson{}

	for i, lesson := range missed {
		owes := !settled[i] && (lesson.Status == markExcused || (lesson.Canceled && lesson.weekly))

		if lesson.Canceled && lesson.weekly {
			days := added[lesson.charged.EnrollmentID]

			at := slices.IndexFunc(days, func(on time.Time) bool { return !on.Before(lesson.on.AddDate(0, 0, -madeUpAhead)) })
			if at >= 0 {
				added[lesson.charged.EnrollmentID] = days[at+1:]
				owes = false
			}
		}

		if owes || lesson.Dropped != nil {
			owed = append(owed, lesson)
		}
	}

	return owed
}

func (s *Service) settled(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, missed []owedLesson) ([]bool, error) {
	if s.Billing == nil {
		return make([]bool, len(missed)), nil
	}

	lessons := make([]MissedLesson, len(missed))
	for i, lesson := range missed {
		lessons[i] = lesson.charged
	}

	return s.Billing.Settled(ctx, tx, orgID, lessons)
}

// readOwed lists the students who are owed a makeup in the classes whose
// attendance the member may see. Those whose makeup was dropped come first.
func (s *Service) readOwed(ctx context.Context, tx pgx.Tx, member identity.Member) (owedMakeups, error) {
	since := s.today().AddDate(0, 0, -owedDays)
	found := owedMakeups{Since: since.Format(time.DateOnly), Students: []owingStudent{}}

	if !member.Can(identity.AttendanceView) && !member.Can(identity.AttendanceMarkOwn) {
		return found, httpapi.ErrForbidden
	}

	// Older lessons show which of the added ones already stand for them.
	before := since.AddDate(0, 0, -owedDays)

	missed, err := readMissed(ctx, tx, member, before)
	if err != nil {
		return found, err
	}

	settled, err := s.settled(ctx, tx, member.OrganizationID, missed)
	if err != nil {
		return found, err
	}

	added, err := readAdded(ctx, tx, member.OrganizationID, missed, before)
	if err != nil {
		return found, err
	}

	for _, lesson := range stillOwing(missed, settled, added) {
		if lesson.Date < found.Since && lesson.Dropped == nil {
			continue
		}

		if last := len(found.Students) - 1; last < 0 || found.Students[last].ID != lesson.student.ID {
			found.Students = append(found.Students, owingStudent{StudentName: lesson.student})
		}

		last := &found.Students[len(found.Students)-1]
		last.Lessons = append(last.Lessons, lesson)

		if lesson.Dropped != nil {
			found.Dropped++
		}
	}

	calm := func(student owingStudent) int {
		if slices.ContainsFunc(student.Lessons, func(l owedLesson) bool { return l.Dropped != nil }) {
			return 0
		}

		return 1
	}

	slices.SortStableFunc(found.Students, func(a, b owingStudent) int { return calm(a) - calm(b) })

	return found, nil
}

func (s *Service) handleListOwedMakeups(w http.ResponseWriter, r *http.Request) error {
	var found owedMakeups

	if err := s.inOrg(r, identity.ClassViewOwn, func(tx pgx.Tx, member identity.Member) error {
		if err := s.Plans.CheckFeature(r.Context(), tx, member.OrganizationID, subscription.OwedMakeups); err != nil {
			return err
		}

		var err error

		found, err = s.readOwed(r.Context(), tx, member)

		return err
	}); err != nil {
		return err
	}

	httpapi.WriteJSON(w, http.StatusOK, found)

	return nil
}

// handleDismissDropped takes away the notice that a makeup was dropped, once
// someone has told the family. The lesson is owed as before.
func (s *Service) handleDismissDropped(w http.ResponseWriter, r *http.Request) error {
	seen, err := uuid.Parse(r.URL.Query().Get("session_id"))
	if err != nil {
		return httpapi.ErrInvalidRequest.On("session_id")
	}

	return s.changeMakeup(w, r, func(ctx context.Context, tx pgx.Tx, member identity.Member, missed taughtSession, student attendance) error {
		dismissed, err := clearDropped(ctx, tx, member.OrganizationID, missed.id, student.StudentID, &seen)
		if err != nil || !dismissed {
			return err
		}

		return audit.Record(ctx, tx, audit.Entry{
			Action: "makeup.dismiss_dropped", EntityType: entitySession, EntityID: seen,
			Before: map[string]uuid.UUID{ofStudent: student.StudentID, "missed_session_id": missed.id},
		})
	})
}

// clearDropped forgets that makeups of a student for a missed session were
// dropped, or only the one in session, and reports whether there were any.
func clearDropped(ctx context.Context, tx pgx.Tx, orgID, missedID, studentID uuid.UUID, session *uuid.UUID) (bool, error) {
	tag, err := tx.Exec(ctx, `
		UPDATE learning.attendance_records SET dropped_makeup_for = NULL
		WHERE organization_id = $1 AND dropped_makeup_for = $2 AND student_id = $3 AND ($4::uuid IS NULL OR session_id = $4)`,
		orgID, missedID, studentID, session)
	if err != nil {
		return false, fmt.Errorf("clear dropped makeup: %w", err)
	}

	return tag.RowsAffected() > 0, nil
}
