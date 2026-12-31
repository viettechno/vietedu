package learning

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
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
	classActive = "ACTIVE"

	mainTeacher      = "MAIN"
	assistantTeacher = "ASSISTANT"
	maxTeachers      = 10

	fieldName     = "name"
	fieldSubject  = "subject"
	fieldCourse   = "course"
	fieldTeachers = "teachers"

	entityClass = "class"
)

var (
	errClassNameTaken = &httpapi.Error{Status: http.StatusConflict, Code: "class_name_taken", Field: fieldName}
	errClassEnded     = &httpapi.Error{Status: http.StatusConflict, Code: "class_ended"}
)

type teacherInput struct {
	MembershipID uuid.UUID `json:"membership_id"`
	Role         string    `json:"role"`
}

type classTeacher struct {
	teacherInput

	DisplayName string `json:"display_name"`
	Active      bool   `json:"active"`
}

type classSummary struct {
	ID       uuid.UUID       `json:"id"`
	Name     string          `json:"name"`
	Subject  string          `json:"subject"`
	Course   string          `json:"course"`
	Status   string          `json:"status"`
	Teachers []classTeacher  `json:"teachers"`
	Schedule []scheduledSlot `json:"schedule"`
	Students int             `json:"students"`
	Pending  int             `json:"pending"`

	needsApproval *bool
}

type class struct {
	classSummary

	NeedsApproval bool         `json:"needs_approval"`
	Enrollments   []enrollment `json:"enrollments"`
}

// visibleClasses selects the classes of organization $1 that a member may see.
// $2 is NULL, or the membership of a teacher who sees only the classes they
// teach. Row-level security does not tell members apart: this does.
const visibleClasses = `(
	SELECT k.*, c.name AS course, b.name AS subject
	FROM learning.classes k
	JOIN learning.courses c ON c.organization_id = k.organization_id AND c.id = k.course_id
	JOIN learning.subjects b ON b.organization_id = c.organization_id AND b.id = c.subject_id
	WHERE k.organization_id = $1 AND ($2::uuid IS NULL OR EXISTS (
		SELECT FROM learning.class_teachers t
		WHERE t.organization_id = k.organization_id AND t.class_id = k.id AND t.membership_id = $2)))`

// taughtClasses is $2 of visibleClasses.
func taughtClasses(member identity.Member) *uuid.UUID {
	if member.Can(identity.ClassView) {
		return nil
	}

	return &member.ID
}

// readClasses lists the ended or the active classes, or only class id if it is set.
func readClasses(ctx context.Context, tx pgx.Tx, member identity.Member, id *uuid.UUID, ended bool) ([]classSummary, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, name, subject, course, status, enrollment_needs_approval,
			(SELECT count(DISTINCT e.student_id) FROM learning.enrollments e
				WHERE e.organization_id = v.organization_id AND e.class_id = v.id AND `+currentEnrollment+`),
			(SELECT count(*) FROM learning.enrollments e WHERE e.organization_id = v.organization_id AND e.class_id = v.id
				AND e.status = 'PENDING')
		FROM `+visibleClasses+` v
		WHERE CASE WHEN $3::uuid IS NULL THEN (status = 'ENDED') = $4 ELSE id = $3 END
		ORDER BY lower(name), id`, member.OrganizationID, taughtClasses(member), id, ended)
	if err != nil {
		return nil, fmt.Errorf("list classes: %w", err)
	}

	classes, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (classSummary, error) {
		found := classSummary{Teachers: []classTeacher{}, Schedule: []scheduledSlot{}}
		err := row.Scan(&found.ID, &found.Name, &found.Subject, &found.Course, &found.Status, &found.needsApproval,
			&found.Students, &found.Pending)

		return found, err
	})
	if err != nil {
		return nil, fmt.Errorf("list classes: %w", err)
	}

	byID := make(map[uuid.UUID]*classSummary, len(classes))
	for i := range classes {
		byID[classes[i].ID] = &classes[i]
	}

	teachers, err := readTeachers(ctx, tx, member.OrganizationID)
	if err != nil {
		return nil, err
	}

	for classID, found := range byID {
		found.Teachers = append(found.Teachers, teachers[classID]...)
	}

	return classes, attachSchedules(ctx, tx, member.OrganizationID, byID)
}

// readTeachers returns the teachers of every class of an organization, main
// teachers first.
func readTeachers(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) (map[uuid.UUID][]classTeacher, error) {
	colleagues, err := identity.Colleagues(ctx, tx, orgID)
	if err != nil {
		return nil, err
	}

	rows, err := tx.Query(ctx, `
		SELECT membership_id, class_id, role FROM learning.class_teachers WHERE organization_id = $1`, orgID)
	if err != nil {
		return nil, fmt.Errorf("list class teachers: %w", err)
	}

	type assignment struct {
		classID uuid.UUID
		role    string
	}

	assigned := map[uuid.UUID][]assignment{}

	var (
		membershipID uuid.UUID
		found        assignment
	)

	if _, err := pgx.ForEachRow(rows, []any{&membershipID, &found.classID, &found.role}, func() error {
		assigned[membershipID] = append(assigned[membershipID], found)

		return nil
	}); err != nil {
		return nil, fmt.Errorf("list class teachers: %w", err)
	}

	teachers := map[uuid.UUID][]classTeacher{}

	for _, role := range []string{mainTeacher, assistantTeacher} {
		for _, colleague := range colleagues {
			for _, assignment := range assigned[colleague.MembershipID] {
				if assignment.role == role {
					teachers[assignment.classID] = append(teachers[assignment.classID], classTeacher{
						MembershipID: colleague.MembershipID, Role: role,
						DisplayName: colleague.DisplayName, Active: colleague.Active,
					})
				}
			}
		}
	}

	return teachers, nil
}

func readClass(ctx context.Context, tx pgx.Tx, member identity.Member, id uuid.UUID) (class, error) {
	found, err := readClasses(ctx, tx, member, &id, false)
	if err != nil {
		return class{}, err
	}

	if len(found) == 0 {
		return class{}, httpapi.ErrNotFound
	}

	read := class{classSummary: found[0]}

	if read.NeedsApproval, err = needsApproval(ctx, tx, member.OrganizationID, read.needsApproval); err != nil {
		return class{}, err
	}

	read.Enrollments, err = readClassEnrollments(ctx, tx, member, id)

	return read, err
}

// needsApproval applies the organization's setting where the class has none.
func needsApproval(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, ofClass *bool) (bool, error) {
	if ofClass != nil {
		return *ofClass, nil
	}

	return identity.EnrollmentNeedsApproval(ctx, tx, orgID)
}

func (s *Service) handleListClasses(w http.ResponseWriter, r *http.Request) error {
	ended := false

	if value := r.URL.Query().Get("ended"); value != "" {
		var err error
		if ended, err = strconv.ParseBool(value); err != nil {
			return httpapi.ErrInvalidRequest.On("ended")
		}
	}

	var classes []classSummary

	if err := s.inOrg(r, identity.ClassViewOwn, func(tx pgx.Tx, member identity.Member) error {
		var err error

		classes, err = readClasses(r.Context(), tx, member, nil, ended)

		return err
	}); err != nil {
		return err
	}

	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"classes": classes})

	return nil
}

func (s *Service) handleGetClass(w http.ResponseWriter, r *http.Request) error {
	return sendOne(s, w, r, "classId", identity.ClassViewOwn, readClass)
}

type subjectOption struct {
	Name    string   `json:"name"`
	Courses []string `json:"courses"`
}

type teacherOption struct {
	MembershipID uuid.UUID     `json:"membership_id"`
	DisplayName  string        `json:"display_name"`
	Role         identity.Role `json:"role"`
	IsSelf       bool          `json:"is_self"`
}

type classOptions struct {
	Subjects []subjectOption `json:"subjects"`
	Teachers []teacherOption `json:"teachers"`
}

func (s *Service) handleClassOptions(w http.ResponseWriter, r *http.Request) error {
	options := classOptions{Teachers: []teacherOption{}}

	if err := s.inOrg(r, identity.ClassManage, func(tx pgx.Tx, member identity.Member) error {
		rows, err := tx.Query(r.Context(), `
			SELECT b.name, ARRAY(SELECT c.name FROM learning.courses c
				WHERE c.organization_id = b.organization_id AND c.subject_id = b.id ORDER BY lower(c.name))
			FROM learning.subjects b WHERE b.organization_id = $1 ORDER BY lower(b.name)`, member.OrganizationID)
		if err != nil {
			return fmt.Errorf("list subjects: %w", err)
		}

		if options.Subjects, err = pgx.CollectRows(rows, pgx.RowToStructByPos[subjectOption]); err != nil {
			return fmt.Errorf("list subjects: %w", err)
		}

		colleagues, err := identity.Colleagues(r.Context(), tx, member.OrganizationID)
		if err != nil {
			return err
		}

		for _, colleague := range colleagues {
			if colleague.Active {
				options.Teachers = append(options.Teachers, teacherOption{
					MembershipID: colleague.MembershipID, DisplayName: colleague.DisplayName, Role: colleague.Role,
					IsSelf: colleague.MembershipID == member.ID,
				})
			}
		}

		return nil
	}); err != nil {
		return err
	}

	httpapi.WriteJSON(w, http.StatusOK, options)

	return nil
}

// cleanCourse returns the subject and the course, which is named after the
// subject unless it has its own name.
func cleanCourse(subject, course string) (string, string, error) {
	subject, err := textinput.Name(fieldSubject, subject)
	if err != nil || strings.TrimSpace(course) == "" {
		return subject, subject, err
	}

	course, err = textinput.Name(fieldCourse, course)

	return subject, course, err
}

func checkTeachers(teachers []teacherInput) error {
	if len(teachers) > maxTeachers {
		return httpapi.ErrInvalidRequest.On(fieldTeachers)
	}

	seen := map[uuid.UUID]bool{}

	for _, teacher := range teachers {
		if seen[teacher.MembershipID] || (teacher.Role != mainTeacher && teacher.Role != assistantTeacher) {
			return httpapi.ErrInvalidRequest.On(fieldTeachers)
		}

		seen[teacher.MembershipID] = true
	}

	return nil
}

type classCreation struct {
	Name          string         `json:"name"`
	Subject       string         `json:"subject"`
	Course        string         `json:"course"`
	Teachers      []teacherInput `json:"teachers"`
	NeedsApproval *bool          `json:"needs_approval"`
	Schedule      *scheduleInput `json:"schedule"`
}

func (s *Service) handleCreateClass(w http.ResponseWriter, r *http.Request) error {
	request, err := httpapi.ReadJSON[classCreation](w, r)
	if err != nil {
		return err
	}

	if request.Name, err = textinput.Name(fieldName, request.Name); err != nil {
		return err
	}

	if request.Subject, request.Course, err = cleanCourse(request.Subject, request.Course); err != nil {
		return err
	}

	if err := checkTeachers(request.Teachers); err != nil {
		return err
	}

	var plan schedulePlan

	if request.Schedule != nil {
		if plan, err = s.cleanSchedule(*request.Schedule); err != nil {
			return err
		}
	}

	var created class

	if err := s.inOrg(r, identity.ClassManage, func(tx pgx.Tx, member identity.Member) error {
		if err := s.Plans.CheckGrowth(r.Context(), tx, member.OrganizationID); err != nil {
			return err
		}

		if err := lockTeaching(r.Context(), tx, member.OrganizationID); err != nil {
			return err
		}

		id, err := createClass(r.Context(), tx, member, request, plan, s.today())
		if err != nil {
			return err
		}

		created, err = readClass(r.Context(), tx, member, id)

		return err
	}); err != nil {
		return err
	}

	httpapi.WriteJSON(w, http.StatusCreated, created)

	return nil
}

// createClass adds a class with its teachers and schedule. The caller holds
// lockTeaching.
func createClass(ctx context.Context, tx pgx.Tx, member identity.Member, request classCreation, plan schedulePlan, now time.Time,
) (uuid.UUID, error) {
	id, err := insertClass(ctx, tx, member, request)
	if err != nil {
		return uuid.Nil, err
	}

	if err := setTeachers(ctx, tx, member.OrganizationID, id, request.Teachers); err != nil {
		return uuid.Nil, err
	}

	return id, setSchedule(ctx, tx, member.OrganizationID, id, plan, now)
}

func insertClass(ctx context.Context, tx pgx.Tx, member identity.Member, request classCreation) (uuid.UUID, error) {
	branch, err := identity.DefaultBranch(ctx, tx, member.OrganizationID)
	if err != nil {
		return uuid.Nil, err
	}

	course, err := findCourse(ctx, tx, member.OrganizationID, request.Subject, request.Course)
	if err != nil {
		return uuid.Nil, err
	}

	var id uuid.UUID

	if err := tx.QueryRow(ctx, `
		INSERT INTO learning.classes (organization_id, branch_id, course_id, name, enrollment_needs_approval)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		member.OrganizationID, branch, course, request.Name, request.NeedsApproval).Scan(&id); err != nil {
		return uuid.Nil, fmt.Errorf("insert class: %w", classNameError(err))
	}

	return id, audit.Record(ctx, tx, audit.Entry{
		Action: "class.create", EntityType: entityClass, EntityID: id,
		After: map[string]any{fieldName: request.Name, fieldTeachers: request.Teachers},
	})
}

func classNameError(err error) error {
	if violates(err, "one_active_class_name") {
		return errClassNameTaken
	}

	return err
}

// findCourse returns the course with these names, and adds what is missing.
// Names that differ only in case are the same; accents tell Hóa from Họa.
// The caller holds lockTeaching.
func findCourse(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, subject, course string) (uuid.UUID, error) {
	var subjectID, courseID uuid.UUID

	if err := tx.QueryRow(ctx, `
		WITH found AS (SELECT id FROM learning.subjects WHERE organization_id = $1 AND lower(name) = lower($2) ORDER BY id LIMIT 1),
		added AS (INSERT INTO learning.subjects (organization_id, name) SELECT $1, $2 WHERE NOT EXISTS (SELECT FROM found) RETURNING id)
		SELECT id FROM found UNION ALL SELECT id FROM added`, orgID, subject).Scan(&subjectID); err != nil {
		return uuid.Nil, fmt.Errorf("find subject: %w", err)
	}

	if err := tx.QueryRow(ctx, `
		WITH found AS (SELECT id FROM learning.courses
			WHERE organization_id = $1 AND subject_id = $2 AND lower(name) = lower($3) ORDER BY id LIMIT 1),
		added AS (INSERT INTO learning.courses (organization_id, subject_id, name)
			SELECT $1, $2, $3 WHERE NOT EXISTS (SELECT FROM found) RETURNING id)
		SELECT id FROM found UNION ALL SELECT id FROM added`, orgID, subjectID, course).Scan(&courseID); err != nil {
		return uuid.Nil, fmt.Errorf("find course: %w", err)
	}

	return courseID, nil
}

// setTeachers replaces the teachers of a class. Someone who no longer works
// here can stay in the list, but cannot be added.
func setTeachers(ctx context.Context, tx pgx.Tx, orgID, classID uuid.UUID, teachers []teacherInput) error {
	rows, err := tx.Query(ctx, `
		DELETE FROM learning.class_teachers WHERE organization_id = $1 AND class_id = $2 RETURNING membership_id`, orgID, classID)
	if err != nil {
		return fmt.Errorf("clear class teachers: %w", err)
	}

	allowed, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return fmt.Errorf("clear class teachers: %w", err)
	}

	colleagues, err := identity.Colleagues(ctx, tx, orgID)
	if err != nil {
		return err
	}

	for _, colleague := range colleagues {
		if colleague.Active {
			allowed = append(allowed, colleague.MembershipID)
		}
	}

	for _, teacher := range teachers {
		if !slices.Contains(allowed, teacher.MembershipID) {
			return httpapi.ErrInvalidRequest.On(fieldTeachers)
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO learning.class_teachers (organization_id, class_id, membership_id, role) VALUES ($1, $2, $3, $4)`,
			orgID, classID, teacher.MembershipID, teacher.Role); err != nil {
			return fmt.Errorf("insert class teacher: %w", err)
		}
	}

	return nil
}

// changeTeachers gives a class other teachers from now on.
func (s *Service) changeTeachers(ctx context.Context, tx pgx.Tx, orgID, classID uuid.UUID, teachers []teacherInput) error {
	// Lessons that have begun were taught by the teachers until now, even if
	// attendance is only taken later.
	if err := extendSessions(ctx, tx, orgID, s.today()); err != nil {
		return err
	}

	if err := keepTeachers(ctx, tx, orgID, classID, `s.starts_at <= $3 AND s.status = 'SCHEDULED'`, s.Now()); err != nil {
		return err
	}

	before, err := readTeachersOf(ctx, tx, orgID, classID)
	if err != nil {
		return err
	}

	if err := setTeachers(ctx, tx, orgID, classID, teachers); err != nil {
		return err
	}

	return reviseSessionTeachers(ctx, tx, orgID, classID, before, s.Now())
}

// lockTeaching makes changes to the classes, lessons and enrollments of an
// organization wait for each other. Take it before reading what the change
// depends on. Lessons are made under it too, so there is only one lock to wait for.
func lockTeaching(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) error {
	if _, err := tx.Exec(ctx,
		`SELECT pg_advisory_xact_lock(hashtextextended('learning.classes:' || $1, 0))`, orgID.String()); err != nil {
		return fmt.Errorf("lock classes: %w", err)
	}

	return nil
}

// lockClasses is lockTeaching for a change to classes, which must exist and be
// active.
func lockClasses(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, ids ...uuid.UUID) error {
	if err := lockTeaching(ctx, tx, orgID); err != nil {
		return err
	}

	return checkActive(ctx, tx, orgID, ids...)
}

func checkActive(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, ids ...uuid.UUID) error {
	rows, err := tx.Query(ctx, `SELECT status FROM learning.classes WHERE organization_id = $1 AND id = ANY ($2)`, orgID, ids)
	if err != nil {
		return fmt.Errorf("read classes: %w", err)
	}

	statuses, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return fmt.Errorf("read classes: %w", err)
	}

	if len(statuses) != len(ids) {
		return httpapi.ErrNotFound
	}

	if slices.ContainsFunc(statuses, func(status string) bool { return status != classActive }) {
		return errClassEnded
	}

	return nil
}

// changeClass answers a request that changes the class in the path, and perhaps
// those in with: it locks them, runs change and sends the result.
func (s *Service) changeClass(w http.ResponseWriter, r *http.Request, permission identity.Permission, status int,
	change func(tx pgx.Tx, member identity.Member, classID uuid.UUID) error, with ...uuid.UUID,
) error {
	id, err := pathID(r, "classId")
	if err != nil {
		return err
	}

	var changed class

	if err := s.inOrg(r, permission, func(tx pgx.Tx, member identity.Member) error {
		if err := lockClasses(r.Context(), tx, member.OrganizationID, append(with, id)...); err != nil {
			return err
		}

		if err := change(tx, member, id); err != nil {
			return err
		}

		changed, err = readClass(r.Context(), tx, member, id)

		return err
	}); err != nil {
		return err
	}

	httpapi.WriteJSON(w, status, changed)

	return nil
}

type classChange struct {
	Name          *string         `json:"name"`
	Subject       *string         `json:"subject"`
	Course        *string         `json:"course"`
	Teachers      *[]teacherInput `json:"teachers"`
	NeedsApproval *bool           `json:"needs_approval"`
}

func (c *classChange) clean() error {
	if c.Name != nil {
		name, err := textinput.Name(fieldName, *c.Name)
		if err != nil {
			return err
		}

		c.Name = &name
	}

	if (c.Subject == nil) != (c.Course == nil) {
		return httpapi.ErrInvalidRequest.On(fieldSubject)
	}

	if c.Subject != nil {
		subject, course, err := cleanCourse(*c.Subject, *c.Course)
		if err != nil {
			return err
		}

		c.Subject, c.Course = &subject, &course
	}

	if c.Teachers != nil {
		return checkTeachers(*c.Teachers)
	}

	return nil
}

func (s *Service) handleUpdateClass(w http.ResponseWriter, r *http.Request) error {
	request, err := httpapi.ReadJSON[classChange](w, r)
	if err != nil {
		return err
	}

	if err := request.clean(); err != nil {
		return err
	}

	return s.changeClass(w, r, identity.ClassManage, http.StatusOK, func(tx pgx.Tx, member identity.Member, id uuid.UUID) error {
		ctx, orgID := r.Context(), member.OrganizationID

		var course *uuid.UUID

		if request.Subject != nil {
			found, err := findCourse(ctx, tx, orgID, *request.Subject, *request.Course)
			if err != nil {
				return err
			}

			course = &found
		}

		if _, err := tx.Exec(ctx, `
			UPDATE learning.classes SET name = coalesce($3, name), course_id = coalesce($4, course_id),
				enrollment_needs_approval = coalesce($5, enrollment_needs_approval)
			WHERE organization_id = $1 AND id = $2`, orgID, id, request.Name, course, request.NeedsApproval); err != nil {
			return fmt.Errorf("update class: %w", classNameError(err))
		}

		if request.Teachers != nil {
			if err := s.changeTeachers(ctx, tx, orgID, id, *request.Teachers); err != nil {
				return err
			}
		}

		return audit.Record(ctx, tx, audit.Entry{
			Action: "class.update", EntityType: entityClass, EntityID: id, After: request,
		})
	})
}

type classEnding struct {
	On string `json:"on"`
}

func (s *Service) handleEndClass(w http.ResponseWriter, r *http.Request) error {
	request, err := httpapi.ReadJSON[classEnding](w, r)
	if err != nil {
		return err
	}

	last, err := s.nearDate(fieldOn, request.On)
	if err != nil {
		return err
	}

	if last.After(s.today()) {
		return errInvalidDate.On(fieldOn)
	}

	return s.changeClass(w, r, identity.ClassManage, http.StatusOK, func(tx pgx.Tx, member identity.Member, id uuid.UUID) error {
		return endClass(r.Context(), tx, member.OrganizationID, id, last, s.today())
	})
}

func endClass(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID, last, now time.Time) error {
	if err := setSchedule(ctx, tx, orgID, id, schedulePlan{from: dayAfter(last)}, now); err != nil {
		return err
	}

	// A lesson that moved past the last day must not be made again on its own day.
	if err := extendSessions(ctx, tx, orgID, last); err != nil {
		return err
	}

	// Lessons that were moved or added after the last day have no class to meet.
	if _, err := tx.Exec(ctx, dropping(`s
		WHERE organization_id = $1 AND class_id = $2 AND status = 'SCHEDULED' AND starts_at >= $3 AND `+notMarked),
		orgID, id, dayAfter(last)); err != nil {
		return fmt.Errorf("drop later sessions: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE learning.class_sessions SET `+retired+`
		WHERE organization_id = $1 AND class_id = $2 AND status = 'SCHEDULED' AND starts_at >= $3`,
		orgID, id, dayAfter(last)); err != nil {
		return fmt.Errorf("cancel later sessions: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE learning.enrollments SET
			status = CASE WHEN status = 'PENDING' THEN 'REJECTED' WHEN status = 'WITHDRAWN' OR starts_on > $3 THEN 'WITHDRAWN'
				ELSE 'COMPLETED' END,
			ends_on = CASE WHEN status <> 'PENDING' AND starts_on <= $3 THEN $3::date END
		WHERE organization_id = $1 AND class_id = $2 AND (status IN ('PENDING', 'ACTIVE', 'SUSPENDED') OR ends_on > $3)`,
		orgID, id, last); err != nil {
		return fmt.Errorf("complete enrollments: %w", err)
	}

	if err := freeMootMakeups(ctx, tx, orgID); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx,
		`UPDATE learning.classes SET status = 'ENDED' WHERE organization_id = $1 AND id = $2`, orgID, id); err != nil {
		return fmt.Errorf("end class: %w", err)
	}

	return audit.Record(ctx, tx, audit.Entry{
		Action: "class.end", EntityType: entityClass, EntityID: id, After: map[string]string{fieldOn: last.Format(time.DateOnly)},
	})
}
