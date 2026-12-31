package learning

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/platform/audit"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/platform/textinput"
)

const (
	pageSize   = 50
	maxPage    = 10_000
	maxQuery   = 100
	maxCode    = 30
	maxAddress = 300

	entityStudent = "student"
)

type studentSummary struct {
	ID        uuid.UUID  `json:"id"`
	Code      string     `json:"code"`
	FullName  string     `json:"full_name"`
	BirthDate string     `json:"birth_date"`
	Archived  bool       `json:"archived"`
	Erased    bool       `json:"erased"`
	Consent   string     `json:"consent"`
	Guardians []guardian `json:"guardians"`

	address string
}

type student struct {
	studentSummary

	Address     string              `json:"address"`
	Consents    []consentRecord     `json:"consents"`
	Enrollments []studentEnrollment `json:"enrollments"`
}

type studentPage struct {
	Students       []studentSummary `json:"students"`
	Total          int              `json:"total"`
	MissingConsent int              `json:"missing_consent"`
}

// visibleStudents selects the students of organization $1 that a member may
// see. $2 is NULL, or the membership of a teacher who sees only the classes
// they teach. Row-level security does not tell members apart: this does.
var visibleStudents = `(
	SELECT s.*, ` + consentOf("s") + ` AS consent
	FROM learning.students s
	WHERE s.organization_id = $1 AND ($2::uuid IS NULL OR EXISTS (
		SELECT FROM learning.enrollments e
		JOIN learning.classes k ON k.organization_id = e.organization_id AND k.id = e.class_id
		JOIN learning.class_teachers t ON t.organization_id = k.organization_id AND t.class_id = k.id
		WHERE e.organization_id = s.organization_id AND e.student_id = s.id AND ` + currentEnrollment + `
		  AND k.status = 'ACTIVE' AND t.membership_id = $2)))`

const summaryColumns = `id, code, full_name, coalesce(to_char(birth_date, 'YYYY-MM-DD'), ''), archived_at IS NOT NULL,
	erased_at IS NOT NULL, consent, coalesce(address, '')`

// ownClasses is $2 of visibleStudents.
func ownClasses(member identity.Member) *uuid.UUID {
	if member.Can(identity.StudentView) {
		return nil
	}

	return &member.ID
}

func scanSummary(row pgx.CollectableRow) (studentSummary, error) {
	found := studentSummary{Guardians: []guardian{}}
	err := row.Scan(&found.ID, &found.Code, &found.FullName, &found.BirthDate, &found.Archived, &found.Erased,
		&found.Consent, &found.address)

	return found, err
}

type studentFilter struct {
	key, phone     string
	missingConsent bool
	archived       bool
	page           int
}

func readFilter(r *http.Request) (studentFilter, error) {
	query := r.URL.Query()
	text := strings.Join(strings.Fields(query.Get("q")), " ")

	if !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return studentFilter{}, httpapi.ErrInvalidRequest.On("q")
	}

	if utf8.RuneCountInString(text) > maxQuery {
		return studentFilter{}, httpapi.ErrTooLong.On("q")
	}

	filter := studentFilter{key: textinput.Key(text), phone: phonePart(text), page: 1}

	switch query.Get("consent") {
	case "":
	case "missing":
		filter.missingConsent = true
	default:
		return studentFilter{}, httpapi.ErrInvalidRequest.On("consent")
	}

	var err error

	if value := query.Get("archived"); value != "" {
		if filter.archived, err = strconv.ParseBool(value); err != nil {
			return studentFilter{}, httpapi.ErrInvalidRequest.On("archived")
		}
	}

	if value := query.Get("page"); value != "" {
		if filter.page, err = strconv.Atoi(value); err != nil || filter.page < 1 || filter.page > maxPage {
			return studentFilter{}, httpapi.ErrInvalidRequest.On("page")
		}
	}

	return filter, nil
}

// phonePart returns the digits to look for in phone numbers, or "" if text is
// not part of one.
func phonePart(text string) string {
	text = strings.NewReplacer(" ", "", ".", "", "-", "").Replace(text)
	if rest, ok := strings.CutPrefix(text, "+84"); ok {
		text = "0" + rest
	}

	digits := strings.TrimPrefix(text, "+")
	if len(digits) < 3 || strings.Trim(digits, "0123456789") != "" {
		return ""
	}

	return digits
}

func (s *Service) handleListStudents(w http.ResponseWriter, r *http.Request) error {
	filter, err := readFilter(r)
	if err != nil {
		return err
	}

	var page studentPage

	if err := s.inOrg(r, identity.StudentViewOwn, func(tx pgx.Tx, member identity.Member) error {
		page, err = listStudents(r.Context(), tx, member, filter)

		return err
	}); err != nil {
		return err
	}

	httpapi.WriteJSON(w, http.StatusOK, page)

	return nil
}

func listStudents(ctx context.Context, tx pgx.Tx, member identity.Member, filter studentFilter) (studentPage, error) {
	const matches = `(archived_at IS NOT NULL) = $3 AND (NOT $4 OR consent <> 'GRANTED')
		AND ($5 = '' OR strpos(name_key, $5) > 0 OR strpos(learning.name_key(code), $5) > 0 OR ($6 <> '' AND EXISTS (
			SELECT FROM learning.guardian_links l
			JOIN learning.guardians g ON g.organization_id = l.organization_id AND g.id = l.guardian_id
			WHERE l.organization_id = v.organization_id AND l.student_id = v.id AND strpos(g.phone, $6) > 0)))`

	args := []any{
		member.OrganizationID, ownClasses(member), filter.archived, filter.missingConsent, filter.key, filter.phone,
	}

	var page studentPage

	if err := tx.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE `+matches+`),
			count(*) FILTER (WHERE archived_at IS NULL AND consent <> 'GRANTED')
		FROM `+visibleStudents+` v`, args...).Scan(&page.Total, &page.MissingConsent); err != nil {
		return studentPage{}, fmt.Errorf("count students: %w", err)
	}

	// Vietnamese lists are ordered by given name, the last word.
	rows, err := tx.Query(ctx, `
		SELECT `+summaryColumns+` FROM `+visibleStudents+` v WHERE `+matches+`
		ORDER BY substring(name_key FROM '[^ ]+$'), name_key, id LIMIT $7 OFFSET $8`,
		append(args, pageSize, (filter.page-1)*pageSize)...)
	if err != nil {
		return studentPage{}, fmt.Errorf("list students: %w", err)
	}

	if page.Students, err = pgx.CollectRows(rows, scanSummary); err != nil {
		return studentPage{}, fmt.Errorf("list students: %w", err)
	}

	return page, attachGuardians(ctx, tx, member, page.Students)
}

func (s *Service) handleGetStudent(w http.ResponseWriter, r *http.Request) error {
	return sendOne(s, w, r, "studentId", identity.StudentViewOwn, readStudent)
}

func readStudent(ctx context.Context, tx pgx.Tx, member identity.Member, id uuid.UUID) (student, error) {
	rows, err := tx.Query(ctx, `SELECT `+summaryColumns+` FROM `+visibleStudents+` v WHERE id = $3`,
		member.OrganizationID, ownClasses(member), id)
	if err != nil {
		return student{}, fmt.Errorf("read student: %w", err)
	}

	found, err := pgx.CollectRows(rows, scanSummary)
	if err != nil {
		return student{}, fmt.Errorf("read student: %w", err)
	}

	if len(found) == 0 {
		return student{}, httpapi.ErrNotFound
	}

	if err := attachGuardians(ctx, tx, member, found); err != nil {
		return student{}, err
	}

	consents, err := readConsents(ctx, tx, member.OrganizationID, id)
	if err != nil {
		return student{}, err
	}

	enrollments, err := readStudentEnrollments(ctx, tx, member, id)
	if err != nil {
		return student{}, err
	}

	return student{studentSummary: found[0], Address: found[0].address, Consents: consents, Enrollments: enrollments}, nil
}

// changeStudent answers a request that changes the student in the path: it
// locks the student, runs change and sends the result. Marking and enrolling lock
// in the same order: lockTeaching, then the students.
func (s *Service) changeStudent(w http.ResponseWriter, r *http.Request, status int,
	change func(tx pgx.Tx, member identity.Member, studentID uuid.UUID) error,
) error {
	id, err := pathID(r, "studentId")
	if err != nil {
		return err
	}

	var changed student

	if err := s.inOrg(r, identity.StudentManage, func(tx pgx.Tx, member identity.Member) error {
		if err := lockStudent(r.Context(), tx, member.OrganizationID, id); err != nil {
			return err
		}

		if err := change(tx, member, id); err != nil {
			return err
		}

		changed, err = readStudent(r.Context(), tx, member, id)

		return err
	}); err != nil {
		return err
	}

	httpapi.WriteJSON(w, status, changed)

	return nil
}

// lockStudent takes lockTeaching and then locks a student, who has not been erased.
func lockStudent(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID) error {
	if err := lockTeaching(ctx, tx, orgID); err != nil {
		return err
	}

	var erased bool

	err := tx.QueryRow(ctx, `
		SELECT erased_at IS NOT NULL FROM learning.students WHERE organization_id = $1 AND id = $2 FOR NO KEY UPDATE`,
		orgID, id).Scan(&erased)

	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return httpapi.ErrNotFound
	case err != nil:
		return fmt.Errorf("lock student: %w", err)
	case erased:
		return errErased
	default:
		return nil
	}
}

// studentInput is what a person enters about a student.
type studentInput struct {
	FullName  string `json:"full_name"`
	Code      string `json:"code"`
	BirthDate string `json:"birth_date"`
	Address   string `json:"address"`
}

func cleanCode(text string) (string, error) {
	code, err := textinput.Line(fieldCode, text, maxCode)

	return strings.ToUpper(code), err
}

// clean normalizes the input. An empty code asks for a generated one.
func (s *Service) clean(input studentInput) (studentInput, error) {
	var err error

	if input.FullName, err = textinput.Name(fieldFullName, input.FullName); err != nil {
		return input, err
	}

	if input.Code = strings.TrimSpace(input.Code); input.Code != "" {
		if input.Code, err = cleanCode(input.Code); err != nil {
			return input, err
		}
	}

	if input.BirthDate != "" {
		if _, err = s.parseDate(fieldBirthDate, input.BirthDate); err != nil {
			return input, err
		}
	}

	if input.Address = strings.TrimSpace(input.Address); input.Address != "" {
		if input.Address, err = textinput.Line(fieldAddress, input.Address, maxAddress); err != nil {
			return input, err
		}
	}

	return input, nil
}

type studentCreation struct {
	studentInput

	Guardian       guardianInput `json:"guardian"`
	AllowDuplicate bool          `json:"allow_duplicate"`
}

func (s *Service) handleCreateStudent(w http.ResponseWriter, r *http.Request) error {
	request, err := httpapi.ReadJSON[studentCreation](w, r)
	if err != nil {
		return err
	}

	var draft studentDraft

	if draft.studentInput, err = s.clean(request.studentInput); err != nil {
		return err
	}

	if draft.guardian, err = request.Guardian.clean(); err != nil {
		return err
	}

	var created student

	if err := s.inOrg(r, identity.StudentManage, func(tx pgx.Tx, member identity.Member) error {
		ctx := r.Context()

		if err := lockStudentList(ctx, tx, member.OrganizationID); err != nil {
			return err
		}

		known, err := findKnown(ctx, tx, member.OrganizationID, []studentDraft{draft})
		if err != nil {
			return err
		}

		if known.withCode(draft.Code) != nil {
			return errCodeTaken
		}

		if !request.AllowDuplicate && known.like(draft) != nil {
			return errPossibleDuplicate
		}

		ids, err := s.addStudents(ctx, tx, member, []studentDraft{draft}, []string{draft.Code})
		if err != nil {
			return err
		}

		created, err = readStudent(ctx, tx, member, ids[0])

		return err
	}); err != nil {
		return err
	}

	httpapi.WriteJSON(w, http.StatusCreated, created)

	return nil
}

// studentDraft is a checked student who is not stored yet.
type studentDraft struct {
	studentInput

	guardian guardianInput
	consent  *consentInput // for guardian, whose ID is not known yet
}

// lockStudentList makes additions to an organization's students wait for each
// other, so that codes stay unique and duplicates are seen.
func lockStudentList(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) error {
	if _, err := tx.Exec(ctx,
		`SELECT pg_advisory_xact_lock(hashtextextended('learning.students:' || $1, 0))`, orgID.String()); err != nil {
		return fmt.Errorf("lock student list: %w", err)
	}

	return nil
}

// planStudents makes sure that the organization's plan has room for more active
// students, or tells it about fewer. The caller holds lockStudentList.
func (s *Service) planStudents(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, more int) error {
	var active int
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM learning.students WHERE organization_id = $1 AND archived_at IS NULL`, orgID).Scan(&active); err != nil {
		return fmt.Errorf("count active students: %w", err)
	}

	return s.Plans.StudentsChange(ctx, tx, orgID, active, active+more)
}

// planArchiving is planStudents for a student who leaves or comes back.
func (s *Service) planArchiving(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, archived bool) error {
	if err := lockStudentList(ctx, tx, orgID); err != nil {
		return err
	}

	if archived {
		return s.planStudents(ctx, tx, orgID, -1)
	}

	return s.planStudents(ctx, tx, orgID, 1)
}

// addStudents stores drafts and returns their IDs in the same order. The caller
// holds lockStudentList and has checked codes and duplicates.
//
// Generated codes avoid reserved ones, which include the codes in drafts.
func (s *Service) addStudents(
	ctx context.Context, tx pgx.Tx, member identity.Member, drafts []studentDraft, reserved []string,
) ([]uuid.UUID, error) {
	if err := s.planStudents(ctx, tx, member.OrganizationID, len(drafts)); err != nil {
		return nil, err
	}

	branch, err := identity.DefaultBranch(ctx, tx, member.OrganizationID)
	if err != nil {
		return nil, err
	}

	nextCode, err := codeGenerator(ctx, tx, member.OrganizationID, reserved)
	if err != nil {
		return nil, err
	}

	form, err := storedConsentForm(ctx, tx, member.OrganizationID)
	if err != nil {
		return nil, err
	}

	ids := make([]uuid.UUID, 0, len(drafts))

	for _, draft := range drafts {
		if draft.Code == "" {
			draft.Code = nextCode()
		}

		var id uuid.UUID

		if err := tx.QueryRow(ctx, `
			INSERT INTO learning.students (organization_id, home_branch_id, code, full_name, birth_date, address)
			VALUES ($1, $2, $3, $4, nullif($5, '')::date, nullif($6, '')) RETURNING id`,
			member.OrganizationID, branch, draft.Code, draft.FullName, draft.BirthDate, draft.Address).Scan(&id); err != nil {
			return nil, fmt.Errorf("insert student: %w", codeError(err))
		}

		if err := audit.Record(ctx, tx, audit.Entry{
			Action: "student.create", EntityType: entityStudent, EntityID: id, After: map[string]string{fieldCode: draft.Code},
		}); err != nil {
			return nil, err
		}

		guardianID, err := linkGuardian(ctx, tx, member.OrganizationID, id, draft.guardian)
		if err != nil {
			return nil, err
		}

		if draft.consent != nil {
			draft.consent.GuardianID = guardianID
			if err := insertConsent(ctx, tx, member, id, form, draft.guardian, *draft.consent); err != nil {
				return nil, err
			}
		}

		ids = append(ids, id)
	}

	return ids, nil
}

// codeError turns a clash of student codes into a refusal.
func codeError(err error) error {
	if violates(err, "students_organization_id_code_key") {
		return errCodeTaken
	}

	return err
}

var generatedCode = regexp.MustCompile(`^HS([0-9]{1,6})$`)

// codeGenerator returns HS0001, HS0002 and so on: after every such code that is
// stored or reserved, and never one of them. Codes with more digits were typed
// by someone, and do not push the numbering up.
func codeGenerator(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, reserved []string) (func() string, error) {
	rows, err := tx.Query(ctx, `SELECT code FROM learning.students WHERE organization_id = $1 AND code LIKE 'HS%'`, orgID)
	if err != nil {
		return nil, fmt.Errorf("read student codes: %w", err)
	}

	codes, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("read student codes: %w", err)
	}

	last, taken := 0, map[string]bool{}

	for _, code := range append(codes, reserved...) {
		taken[code] = true

		if digits := generatedCode.FindStringSubmatch(code); digits != nil {
			if number, err := strconv.Atoi(digits[1]); err == nil {
				last = max(last, number)
			}
		}
	}

	return func() string {
		for {
			last++

			if code := fmt.Sprintf("HS%04d", last); !taken[code] {
				taken[code] = true

				return code
			}
		}
	}, nil
}

type studentChange struct {
	FullName  *string `json:"full_name"`
	Code      *string `json:"code"`
	BirthDate *string `json:"birth_date"`
	Address   *string `json:"address"`
	Archived  *bool   `json:"archived"`
}

func (s *Service) handleUpdateStudent(w http.ResponseWriter, r *http.Request) error {
	request, err := httpapi.ReadJSON[studentChange](w, r)
	if err != nil {
		return err
	}

	if request.Code != nil && strings.TrimSpace(*request.Code) == "" {
		return httpapi.ErrRequired.On(fieldCode)
	}

	return s.changeStudent(w, r, http.StatusOK, func(tx pgx.Tx, member identity.Member, id uuid.UUID) error {
		if err := s.updateStudent(r.Context(), tx, member, id, request); err != nil {
			return err
		}

		if request.Archived != nil && *request.Archived {
			if err := withdrawFromLinks(r.Context(), tx, member.OrganizationID, id); err != nil {
				return err
			}
		}

		return freeMootMakeups(r.Context(), tx, member.OrganizationID)
	})
}

// enrolledAfter reports whether a student still is in a class after a day.
func (s student) enrolledAfter(date time.Time) bool {
	day := date.Format(time.DateOnly)

	return slices.ContainsFunc(s.Enrollments, func(e studentEnrollment) bool { return e.open(day) })
}

func (s *Service) updateStudent(ctx context.Context, tx pgx.Tx, member identity.Member, id uuid.UUID, change studentChange) error {
	current, err := readStudent(ctx, tx, member, id)
	if err != nil {
		return err
	}

	after := studentInput{
		FullName: current.FullName, Code: current.Code, BirthDate: current.BirthDate, Address: current.Address,
	}
	changed := []string{}

	for _, field := range []struct {
		name  string
		value *string
		into  *string
	}{
		{fieldFullName, change.FullName, &after.FullName},
		{fieldCode, change.Code, &after.Code},
		{fieldBirthDate, change.BirthDate, &after.BirthDate},
		{fieldAddress, change.Address, &after.Address},
	} {
		if field.value != nil && *field.value != *field.into {
			*field.into = *field.value
			changed = append(changed, field.name)
		}
	}

	if after, err = s.clean(after); err != nil {
		return err
	}

	archived := current.Archived
	if change.Archived != nil && *change.Archived != archived {
		archived = *change.Archived
		if archived && current.enrolledAfter(s.today()) {
			return errStillEnrolled
		}

		if err := s.planArchiving(ctx, tx, member.OrganizationID, archived); err != nil {
			return err
		}

		changed = append(changed, "archived")
	}

	if len(changed) == 0 {
		return nil
	}

	if _, err := tx.Exec(ctx, `
		UPDATE learning.students SET full_name = $3, code = $4, birth_date = nullif($5, '')::date, address = nullif($6, ''),
			archived_at = CASE WHEN $7 THEN coalesce(archived_at, now()) END
		WHERE organization_id = $1 AND id = $2`,
		member.OrganizationID, id, after.FullName, after.Code, after.BirthDate, after.Address, archived); err != nil {
		return fmt.Errorf("update student: %w", codeError(err))
	}

	return audit.Record(ctx, tx, audit.Entry{
		Action: "student.update", EntityType: entityStudent, EntityID: id,
		Before: map[string]any{"archived": current.Archived},
		After:  map[string]any{"archived": archived, "changed_fields": changed},
	})
}
