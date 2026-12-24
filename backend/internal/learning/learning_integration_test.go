//go:build integration

package learning_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/learning"
	"github.com/viettechno/vietedu/backend/internal/platform/db/pgtest"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/platform/textinput"
)

type (
	object = map[string]any
	list   = []any
)

const password = "mat khau du dai" //nolint:gosec // G101: only for tests.

type app struct {
	t     *testing.T
	url   string
	owner *pgx.Conn // past row-level security
	logs  *logBuffer
}

type logBuffer struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (l *logBuffer) Write(line []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.text.Write(line)
}

func (l *logBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.text.String()
}

func start(t *testing.T) *app {
	t.Helper()

	pg := pgtest.StartMigrated(t)
	a := &app{t: t, owner: pg.Owner(t), logs: &logBuffer{}}
	logger, database := slog.New(slog.NewJSONHandler(a.logs, nil)), pg.App(t)

	accounts, err := identity.New(t.Context(), identity.Options{DB: database, Logger: logger, PublicURL: "http://app.test"})
	require.NoError(t, err)

	classes := learning.New(learning.Options{DB: database, Logger: logger, Accounts: accounts})
	server := httptest.NewServer(httpapi.New(logger, database, accounts.Register, classes.Register))
	t.Cleanup(server.Close)

	a.url = server.URL

	return a
}

func (a *app) scan(into any, sql string, args ...any) {
	a.t.Helper()
	require.NoError(a.t, a.owner.QueryRow(a.t.Context(), sql, args...).Scan(into))
}

// person is someone signed in, working in one organization.
type person struct {
	app    *app
	client *http.Client
	org    string // path
	orgID  string
}

func (a *app) register(name string) *person {
	a.t.Helper()

	jar, err := cookiejar.New(nil)
	require.NoError(a.t, err)

	p := &person{app: a, client: &http.Client{Jar: jar}}
	p.must(http.StatusCreated, http.MethodPost, "/v1/auth/register",
		object{"email": name + "@example.test", "password": password, "display_name": name})

	return p
}

func (a *app) center(owner string) *person {
	a.t.Helper()

	p := a.register(owner)
	created := p.must(http.StatusCreated, http.MethodPost, "/v1/organizations", object{"kind": "CENTER", "name": owner})
	p.orgID, _ = created["organization_id"].(string)
	p.org = "/v1/organizations/" + p.orgID

	return p
}

// hire adds a new account to p's organization and returns it with its membership.
func (p *person) hire(name, role string) (*person, string) {
	p.app.t.Helper()

	hired := p.app.register(name)
	hired.org, hired.orgID = p.org, p.orgID

	var membership string

	p.app.scan(&membership, `
		INSERT INTO identity.memberships (organization_id, user_id, role)
		SELECT $1, id, $2 FROM identity.users WHERE email = $3 RETURNING id::text`, p.orgID, role, name+"@example.test")

	return hired, membership
}

func (p *person) send(method, path string, body []byte) (int, []byte) {
	p.app.t.Helper()

	request, err := http.NewRequestWithContext(p.app.t.Context(), method, p.app.url+path, bytes.NewReader(body))
	require.NoError(p.app.t, err)

	response, err := p.client.Do(request)
	require.NoError(p.app.t, err)

	defer func() { _ = response.Body.Close() }()

	answer, err := io.ReadAll(response.Body)
	require.NoError(p.app.t, err)

	return response.StatusCode, answer
}

func (p *person) must(status int, method, path string, body any) object {
	p.app.t.Helper()

	encoded, isFile := body.([]byte)
	if !isFile {
		var err error

		encoded, err = json.Marshal(body)
		require.NoError(p.app.t, err)
	}

	got, text := p.send(method, path, encoded)
	require.Equal(p.app.t, status, got, "%s %s: %s", method, path, text)

	answer := object{}
	require.NoError(p.app.t, json.Unmarshal(text, &answer))

	return answer
}

func (p *person) refused(status int, code, field, method, path string, body any) {
	p.app.t.Helper()

	want := object{"code": code}
	if field != "" {
		want["field"] = field
	}

	assert.Equal(p.app.t, want, p.must(status, method, path, body), "%s %s", method, path)
}

func guardian(name, phone string) object {
	return object{"full_name": name, "relation": "MOTHER", "phone": phone, "email": ""}
}

func newStudent(name, phone string) object {
	return object{"full_name": name, "guardian": guardian("Mẹ "+name, phone)}
}

func (p *person) add(student object) object {
	p.app.t.Helper()

	return p.must(http.StatusCreated, http.MethodPost, p.org+"/students", student)
}

func (p *person) path(student object) string {
	return fmt.Sprintf("%s/students/%v", p.org, student["id"])
}

func (p *person) names(query string) []string {
	p.app.t.Helper()

	page := p.must(http.StatusOK, http.MethodGet, p.org+"/students?"+query, nil)
	names := []string{}

	for _, item := range page["students"].(list) { //nolint:forcetypeassert,errcheck // A test may panic.
		names = append(names, item.(object)["full_name"].(string)) //nolint:forcetypeassert,errcheck // A test may panic.
	}

	return names
}

func firstGuardian(student object) object {
	return student["guardians"].(list)[0].(object) //nolint:forcetypeassert,errcheck // A test may panic.
}

// CON-01: birth date and address may be missing.
func TestStudentRecord(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an := p.add(newStudent(" Nguyễn  Minh An ", "+84 912 345 678"))

	assert.Equal(t, "Nguyễn Minh An", an["full_name"])
	assert.Equal(t, "HS0001", an["code"])
	assert.Equal(t, "PENDING", an["consent"])
	assert.Empty(t, an["birth_date"])
	assert.Empty(t, an["address"])
	assert.Equal(t, "0912345678", firstGuardian(an)["phone"])

	students := p.org + "/students"
	p.refused(http.StatusBadRequest, "required", "full_name", http.MethodPost, students, newStudent("", "0912345678"))
	p.refused(http.StatusBadRequest, "contact_required", "phone", http.MethodPost, students, newStudent("B", ""))
	p.refused(http.StatusBadRequest, "invalid_phone", "phone", http.MethodPost, students, newStudent("B", "0912"))

	future := newStudent("B", "0912345678")
	future["birth_date"] = "2999-01-01"
	p.refused(http.StatusBadRequest, "invalid_date", "birth_date", http.MethodPost, students, future)

	changed := p.must(http.StatusOK, http.MethodPatch, p.path(an),
		object{"code": "toan-01", "birth_date": "2015-09-30", "address": "12 Lê Lợi"})
	assert.Equal(t, "TOAN-01", changed["code"])
	assert.Equal(t, "2015-09-30", changed["birth_date"])
	assert.Equal(t, "Nguyễn Minh An", changed["full_name"], "what is not sent stays")

	cleared := p.must(http.StatusOK, http.MethodPatch, p.path(an), object{"birth_date": "", "address": ""})
	assert.Empty(t, cleared["birth_date"])
	assert.Empty(t, cleared["address"])

	b := p.add(newStudent("Bình", "0987654321"))
	p.refused(http.StatusConflict, "code_taken", "code", http.MethodPatch, p.path(b), object{"code": "TOAN-01"})

	taken := newStudent("Chi", "0987654322")
	taken["code"] = "toan-01"
	p.refused(http.StatusConflict, "code_taken", "code", http.MethodPost, students, taken)

	p.must(http.StatusOK, http.MethodPatch, p.path(b), object{"archived": true})
	assert.Equal(t, []string{"Nguyễn Minh An"}, p.names(""))
	assert.Equal(t, []string{"Bình"}, p.names("archived=true"))
	p.must(http.StatusOK, http.MethodPatch, p.path(b), object{"archived": false})
	assert.Len(t, p.names(""), 2)

	var audited string

	a.scan(&audited, `SELECT string_agg(coalesce(before::text, '') || after::text, '') FROM platform.audit_logs WHERE action LIKE 'student.%'`)
	assert.Contains(t, audited, "changed_fields")

	for _, private := range []string{"Minh An", "Lê Lợi", "2015-09-30", "0912345678"} {
		assert.NotContains(t, audited, private)
		assert.NotContains(t, a.logs.String(), private)
	}
}

func TestSearchAndPages(t *testing.T) {
	t.Parallel()

	p := start(t).center("chu")
	p.add(newStudent("Trần Đức Bình", "0911111111"))
	p.add(newStudent("Lê Hoài An", "0922222222"))
	p.add(newStudent("Nguyễn An", "0933333333"))

	assert.Equal(t, []string{"Lê Hoài An", "Nguyễn An", "Trần Đức Bình"}, p.names(""), "by given name")
	assert.Equal(t, []string{"Trần Đức Bình"}, p.names("q=duc+binh"))
	assert.Equal(t, []string{"Lê Hoài An"}, p.names("q="+url.QueryEscape("HOÀI")))
	assert.Equal(t, []string{"Nguyễn An"}, p.names("q=0933+333"))
	assert.Equal(t, []string{"Trần Đức Bình"}, p.names("q=hs0001"))

	accented := newStudent("Phạm Chi", "0944444444")
	accented["code"] = "lớp1-Đ"
	p.add(accented)
	assert.Equal(t, []string{"Phạm Chi"}, p.names("q="+url.QueryEscape("LỚP1-đ")))
	assert.Empty(t, p.names("q=%25"), "a wildcard is plain text")
	assert.Empty(t, p.names("page=2"))

	p.refused(http.StatusBadRequest, "invalid_request", "page", http.MethodGet, p.org+"/students?page=0", nil)
	p.refused(http.StatusBadRequest, "invalid_request", "q", http.MethodGet, p.org+"/students?q=%00", nil)
}

func TestPossibleDuplicate(t *testing.T) {
	t.Parallel()

	p := start(t).center("chu")
	first := newStudent("Nguyễn Hòa", "0912345678")
	first["birth_date"] = "2015-01-02"
	p.add(first)

	again := newStudent("nguyen hoà", "0912345678")
	p.refused(http.StatusConflict, "possible_duplicate", "", http.MethodPost, p.org+"/students", again)

	again["allow_duplicate"] = true
	p.add(again)

	corrected := newStudent("Nguyễn Hòa", "0912345678")
	corrected["birth_date"] = "2015-02-01"
	p.refused(http.StatusConflict, "possible_duplicate", "", http.MethodPost, p.org+"/students", corrected)

	p.add(newStudent("Nguyễn Hòa", "0999999999"))

	sibling := newStudent("Nguyễn Hoa", "0999999998")
	sibling["birth_date"] = "2016-01-02"
	p.add(sibling)

	sibling = newStudent("Nguyễn Hoá", "0999999998")
	sibling["birth_date"] = "2017-01-02"
	p.add(sibling)
}

// Two people pressing "add" at once must not both get the same code, or both
// miss the duplicate.
func TestConcurrentCreation(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")

	var wait sync.WaitGroup

	statuses := make([]int, 8)
	for i := range statuses {
		body, err := json.Marshal(newStudent("An", "0912345678"))
		require.NoError(t, err)
		wait.Go(func() { statuses[i], _ = p.send(http.MethodPost, p.org+"/students", body) })
	}

	wait.Wait()

	assert.ElementsMatch(t, []int{201, 409, 409, 409, 409, 409, 409, 409}, statuses)
}

func TestGuardians(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an := p.add(object{"full_name": "An", "guardian": guardian("Hoa", "0912345678")})
	binh := p.add(object{"full_name": "Bình", "guardian": guardian("Hoa", "0912345678")})
	mother := firstGuardian(binh)

	assert.Equal(t, firstGuardian(an)["id"], mother["id"], "siblings share their mother")
	assert.InDelta(t, 1, mother["other_students"], 0)

	motherPath := fmt.Sprintf("%s/guardians/%v", p.path(an), mother["id"])
	p.refused(http.StatusConflict, "last_guardian", "", http.MethodDelete, motherPath, nil)

	changed := guardian("Hoa Lê", "0987654321")
	p.must(http.StatusOK, http.MethodPatch, motherPath, changed)
	assert.Equal(t, "0987654321", firstGuardian(p.must(http.StatusOK, http.MethodGet, p.path(binh), nil))["phone"])

	p.must(http.StatusOK, http.MethodPatch, motherPath, object{"relation": "GUARDIAN"})
	kept := firstGuardian(p.must(http.StatusOK, http.MethodGet, p.path(an), nil))
	assert.Equal(t, "0987654321", kept["phone"], "what is not sent stays")
	assert.Equal(t, "GUARDIAN", kept["relation"])
	p.refused(http.StatusBadRequest, "contact_required", "phone", http.MethodPatch, motherPath, object{"phone": ""})

	father := object{"full_name": "Nam", "relation": "FATHER", "phone": "", "email": "NAM@example.test"}
	an = p.must(http.StatusCreated, http.MethodPost, p.path(an)+"/guardians", father)
	assert.Len(t, an["guardians"], 2)
	p.refused(http.StatusConflict, "conflict", "", http.MethodPost, p.path(an)+"/guardians", father)

	an = p.must(http.StatusOK, http.MethodDelete, motherPath, nil)
	assert.Equal(t, "nam@example.test", firstGuardian(an)["email"])
	p.refused(http.StatusNotFound, "not_found", "", http.MethodDelete, motherPath, nil)
	p.refused(http.StatusNotFound, "not_found", "", http.MethodPatch, motherPath, changed)

	p.must(http.StatusCreated, http.MethodPost, p.path(binh)+"/guardians", guardian("Bà", "0900000001"))
	p.must(http.StatusOK, http.MethodDelete, fmt.Sprintf("%s/guardians/%v", p.path(binh), mother["id"]), nil)

	var left int

	a.scan(&left, `SELECT count(*) FROM learning.guardians WHERE full_name = 'Hoa Lê'`)
	assert.Zero(t, left, "a contact of nobody is not kept")
}

func consent(student object, decision, on string) object {
	return object{
		"guardian_id": firstGuardian(student)["id"], "decision": decision, "method": "PAPER", "decided_on": on,
		"evidence_note": "Tủ hồ sơ", "form_version": 1,
	}
}

// CON-02 and the states of consent in PRD section 7.
func TestConsent(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an := p.add(newStudent("An", "0912345678"))
	path := p.path(an) + "/consents"

	for _, test := range []struct {
		field string
		value any
		code  string
	}{
		{"guardian_id", uuid.NewString(), "invalid_request"},
		{"decided_on", "", "required"},
		{"decided_on", "2999-01-01", "invalid_date"},
		{"evidence_note", " ", "required"},
		{"form_version", 0, "invalid_request"},
		{"method", "ACCOUNT", "invalid_request"},
		{"decision", "PENDING", "invalid_request"},
	} {
		body := consent(an, "GRANTED", "2026-12-01")
		body[test.field] = test.value
		p.refused(http.StatusBadRequest, test.code, test.field, http.MethodPost, path, body)
	}

	p.refused(http.StatusConflict, "conflict", "decision", http.MethodPost, path, consent(an, "WITHDRAWN", "2026-12-01"))
	assert.Equal(t, []string{"An"}, p.names("consent=missing"))

	granted := p.must(http.StatusCreated, http.MethodPost, path, consent(an, "GRANTED", "2026-12-02"))
	assert.Equal(t, "GRANTED", granted["consent"])
	assert.Empty(t, p.names("consent=missing"))

	record := granted["consents"].(list)[0].(object) //nolint:forcetypeassert,errcheck // A test may panic.
	assert.Equal(t, "2026-12-02", record["decided_on"], "the day in Vietnam")
	assert.Equal(t, "chu", record["recorded_by"])
	assert.Equal(t, "MOTHER", record["relation"])

	mother := fmt.Sprintf("%s/guardians/%v", p.path(an), firstGuardian(an)["id"])
	renamed := p.must(http.StatusOK, http.MethodPatch, mother, guardian("Tên khác", "0912345678"))
	assert.Equal(t, "Mẹ An", renamed["consents"].(list)[0].(object)["guardian_name"], //nolint:forcetypeassert,errcheck // A test may panic.
		"evidence keeps the name of that day")

	p.must(http.StatusCreated, http.MethodPost, p.path(an)+"/guardians", guardian("Nam", "0900000001"))
	p.refused(http.StatusConflict, "guardian_has_consent", "", http.MethodDelete, mother, nil)

	p.refused(http.StatusConflict, "conflict", "decision", http.MethodPost, path, consent(an, "DECLINED", "2026-12-03"))
	p.refused(http.StatusConflict, "consent_out_of_order", "decided_on", http.MethodPost, path, consent(an, "WITHDRAWN", "2026-12-01"))

	withdrawn := p.must(http.StatusCreated, http.MethodPost, path, consent(an, "WITHDRAWN", "2026-12-02"))
	assert.Equal(t, "WITHDRAWN", withdrawn["consent"], "the same day, recorded later")
	assert.Equal(t, []string{"An"}, p.names("consent=missing"))

	other := newStudent("Bình", "0987654321")
	other["guardian"].(object)["relation"] = "OTHER" //nolint:forcetypeassert,errcheck // A test may panic.
	binh := p.add(other)
	p.refused(http.StatusBadRequest, "consent_needs_parent", "guardian_id", http.MethodPost, p.path(binh)+"/consents",
		consent(binh, "GRANTED", "2026-12-02"))

	form := p.must(http.StatusOK, http.MethodGet, p.org+"/consent-form", nil)

	var stored string

	a.scan(&stored, `SELECT body FROM learning.consent_forms`)
	assert.Equal(t, form["body"], stored, "the text agreed to is kept")
}

// Row-level security does not tell members of one organization apart.
func TestWhoSeesWhom(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an := p.add(newStudent("An", "0912345678"))
	binh := p.add(object{"full_name": "Bình", "guardian": guardian("Mẹ An", "0912345678")})
	teacher, membership := p.hire("co", "TEACHER")
	accountant, _ := p.hire("ketoan", "ACCOUNTANT")
	receptionist, _ := p.hire("letan", "RECEPTIONIST")
	stranger := a.center("khac")

	assert.Empty(t, teacher.names(""), "no class yet")

	_, err := a.owner.Exec(t.Context(), `
		WITH subject AS (INSERT INTO learning.subjects (organization_id, name) VALUES ($1, 'Toán') RETURNING id),
		course AS (INSERT INTO learning.courses (organization_id, subject_id, name) SELECT $1, id, 'Toán 6' FROM subject RETURNING id),
		class AS (INSERT INTO learning.classes (organization_id, branch_id, course_id, name)
			SELECT $1, b.id, course.id, '6A' FROM course, identity.branches b WHERE b.organization_id = $1 RETURNING id),
		teaches AS (INSERT INTO learning.class_teachers (organization_id, class_id, membership_id, role)
			SELECT $1, id, $2, 'MAIN' FROM class)
		INSERT INTO learning.enrollments (organization_id, class_id, student_id, status, starts_on)
		SELECT $1, id, $3, 'ACTIVE', '2026-12-01' FROM class`, p.orgID, membership, an["id"])
	require.NoError(t, err)

	page := teacher.must(http.StatusOK, http.MethodGet, p.org+"/students", nil)
	assert.InDelta(t, 1, page["total"], 0)
	assert.InDelta(t, 1, page["missing_consent"], 0, "counts reveal nothing either")

	seen := teacher.must(http.StatusOK, http.MethodGet, p.path(an), nil)
	assert.InDelta(t, 0, firstGuardian(seen)["other_students"], 0, "nor that An has a sibling here")
	teacher.refused(http.StatusNotFound, "not_found", "", http.MethodGet, p.path(binh), nil)

	_, err = a.owner.Exec(t.Context(), `UPDATE learning.enrollments SET status = 'WITHDRAWN'`)
	require.NoError(t, err)
	teacher.refused(http.StatusNotFound, "not_found", "", http.MethodGet, p.path(an), nil)

	assert.Len(t, accountant.names(""), 2)
	receptionist.must(http.StatusOK, http.MethodPatch, p.path(an), object{"address": "Huế"})

	guardianPath := fmt.Sprintf("%s/guardians/%v", p.path(an), firstGuardian(an)["id"])

	writes := []struct {
		method, path string
		body         any
	}{
		{http.MethodPost, p.org + "/students", newStudent("Chi", "0900000001")},
		{http.MethodPatch, p.path(an), object{"full_name": "X"}},
		{http.MethodPost, p.path(an) + "/guardians", guardian("X", "0900000001")},
		{http.MethodPatch, guardianPath, guardian("X", "0900000001")},
		{http.MethodDelete, guardianPath, nil},
		{http.MethodPost, p.path(an) + "/consents", consent(an, "GRANTED", "2026-12-01")},
		{http.MethodPost, p.org + "/student-imports/preview", []byte("x")},
		{http.MethodPost, p.org + "/student-imports", []byte("x")},
	}
	for _, write := range writes {
		teacher.refused(http.StatusForbidden, "forbidden", "", write.method, write.path, write.body)
		accountant.refused(http.StatusForbidden, "forbidden", "", write.method, write.path, write.body)
		stranger.refused(http.StatusNotFound, "not_found", "", write.method, write.path, write.body)
	}

	stranger.refused(http.StatusNotFound, "not_found", "", http.MethodGet, p.org+"/students", nil)
	stranger.refused(http.StatusNotFound, "not_found", "", http.MethodGet, p.org+"/consent-form", nil)
	stranger.refused(http.StatusNotFound, "not_found", "", http.MethodGet,
		fmt.Sprintf("%s/students/%v", stranger.org, an["id"]), nil)
	stranger.refused(http.StatusNotFound, "not_found", "", http.MethodPatch,
		fmt.Sprintf("%s/students/%v", stranger.org, an["id"]), object{"full_name": "X"})
}

var importHeader = []any{
	"Họ và tên học sinh", "Ngày sinh", "Tên phụ huynh", "Số điện thoại", "Quan hệ", "Phụ huynh đã đồng ý",
	"Hình thức đồng ý", "Ngày đồng ý", "Bằng chứng đồng ý", "Mã học sinh",
}

type previewed struct {
	Row    int
	Status string
	Errors []struct{ Column, Code string }

	DuplicateOf *struct {
		Row     int
		Code    string
		Certain bool
	} `json:"duplicate_of"`
}

func (p *person) preview(file []byte) []previewed {
	p.app.t.Helper()

	status, text := p.send(http.MethodPost, p.org+"/student-imports/preview", file)
	require.Equal(p.app.t, http.StatusOK, status, string(text))

	var answer struct{ Rows []previewed }
	require.NoError(p.app.t, json.Unmarshal(text, &answer))

	return answer.Rows
}

// IMP-01 and IMP-02.
func TestImport(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	rows := [][]any{importHeader}

	for i := range 300 {
		phone := fmt.Sprintf("09%08d", i)
		if i%30 == 7 {
			phone = "sai"
		}

		rows = append(rows, []any{fmt.Sprintf("Học Sinh %d", i), "30/09/2015", "Phụ huynh", phone, "Mẹ", "Chưa"})
	}

	file := workbook(t, rows...).Bytes()
	wrong := []int{}

	for _, row := range p.preview(file) {
		if row.Status == "ERROR" {
			wrong = append(wrong, row.Row)
			assert.Equal(t, []struct{ Column, Code string }{{"phone", "invalid_phone"}}, row.Errors)
		}
	}

	assert.Equal(t, []int{9, 39, 69, 99, 129, 159, 189, 219, 249, 279}, wrong)

	var stored int

	a.scan(&stored, `SELECT count(*) FROM learning.students`)
	assert.Zero(t, stored, "a preview stores nothing")

	imported := p.must(http.StatusCreated, http.MethodPost, p.org+"/student-imports", file)
	assert.Equal(t, object{"added": 290.0, "duplicates_skipped": 0.0, "errors_skipped": 10.0}, imported)
	p.refused(http.StatusConflict, "already_imported", "", http.MethodPost, p.org+"/student-imports", file)

	for i := range rows {
		if i%30 == 8 {
			rows[i][3] = fmt.Sprintf("08%08d", i)
		}
	}

	fixed := workbook(t, rows...).Bytes()
	imported = p.must(http.StatusCreated, http.MethodPost, p.org+"/student-imports", fixed)
	assert.Equal(t, object{"added": 10.0, "duplicates_skipped": 290.0, "errors_skipped": 0.0}, imported)

	a.scan(&stored, `SELECT count(DISTINCT code) FROM learning.students`)
	assert.Equal(t, 300, stored)
	a.scan(&stored, `SELECT count(*) FROM platform.import_rows WHERE student_id IS NOT NULL AND data = '{}'`)
	assert.Equal(t, 300, stored, "rows are traced without a copy of the data")
}

func TestImportRows(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	known := newStudent("Nguyễn An", "0912345678")
	known["code"] = "A1"
	p.add(known)

	file := workbook(
		t, importHeader,
		[]any{"Bình", "", "Lan", 987654321, "Ba", "Có", "Tin nhắn", "20/12/2026", "Zalo cô Lan"}, // 2
		[]any{"Nguyen An", "", "Hoa", "0912 345 678", "", "Chưa"},                                // 3: may be stored
		[]any{"binh", "", "Lan", "0987654321", "", "Chưa"},                                       // 4: may be row 2
		[]any{"Nguyễn An", "", "Hoa", "0900000001", "", "Chưa", "", "", "", "a1"},                // 5: is stored
		[]any{"Chi", "", "Hoa", "0900000002", "", "Chưa", "", "", "", "A1"},                      // 6
		[]any{"", "32/13/2015", "", "", "hàng xóm", ""},                                          // 7
		[]any{"Dũng", "", "Bà", "0900000003", "Bà", "Có", "", "", ""},                            // 8
		[]any{"Em", 2015, "Hoa", "0900000004", "", "không"},                                      // 9
	).Bytes()

	preview := p.preview(file)
	require.Len(t, preview, 8)

	statuses := map[int]string{}
	errs := map[int]map[string]string{}

	for _, row := range preview {
		statuses[row.Row] = row.Status
		errs[row.Row] = map[string]string{}

		for _, e := range row.Errors {
			errs[row.Row][e.Column] = e.Code
		}
	}

	assert.Equal(t, map[int]string{
		2: "READY", 3: "DUPLICATE", 4: "DUPLICATE", 5: "DUPLICATE", 6: "ERROR", 7: "ERROR", 8: "ERROR", 9: "ERROR",
	}, statuses)
	assert.Equal(t, "A1", preview[1].DuplicateOf.Code)
	assert.False(t, preview[1].DuplicateOf.Certain)
	assert.Equal(t, 2, preview[2].DuplicateOf.Row)
	assert.True(t, preview[3].DuplicateOf.Certain)
	assert.Equal(t, map[string]string{"code": "code_taken"}, errs[6])
	assert.Equal(t, map[string]string{
		"full_name": "required", "birth_date": "invalid_date", "guardian_name": "required", "phone": "contact_required",
		"relation": "invalid_choice", "consent": "required",
	}, errs[7])
	assert.Equal(t, map[string]string{
		"relation": "consent_needs_parent", "consent_method": "required", "consent_date": "required", "consent_evidence": "required",
	}, errs[8])
	assert.Equal(t, map[string]string{"birth_date": "invalid_date", "consent": "invalid_choice"}, errs[9])

	imported := p.must(http.StatusCreated, http.MethodPost, p.org+"/student-imports?add_duplicates=3,5", file)
	assert.Equal(t, object{"added": 2.0, "duplicates_skipped": 2.0, "errors_skipped": 4.0}, imported)
	assert.Equal(t, []string{"Nguyễn An", "Nguyen An"}, p.names("q=nguyen"))
	assert.Equal(t, []string{"Nguyễn An", "Nguyen An"}, p.names("consent=missing"), "Bình came with consent")

	p.refused(http.StatusConflict, "nothing_to_import", "", http.MethodPost, p.org+"/student-imports",
		workbook(t, importHeader, []any{"Nguyễn An", "", "Hoa", "0912345678", "", "Chưa"}).Bytes())
	p.refused(http.StatusBadRequest, "missing_columns", "consent", http.MethodPost, p.org+"/student-imports/preview",
		workbook(t, importHeader[:4]).Bytes())
	p.refused(http.StatusRequestEntityTooLarge, "file_too_large", "", http.MethodPost, p.org+"/student-imports/preview",
		make([]byte, learning.MaxFile+1))

	status, template := p.send(http.MethodGet, "/v1/student-import-template", nil)
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, "PK", string(template[:2]))
	assert.NotContains(t, a.logs.String(), "0912345678")
}

func TestGeneratedCodes(t *testing.T) {
	t.Parallel()

	p := start(t).center("chu")
	typed := newStudent("Chị", "0900000009")
	typed["code"] = "HS99999999"
	p.add(typed)
	assert.Equal(t, "HS0001", p.add(newStudent("An", "0900000001"))["code"], "a long code does not count")

	file := workbook(
		t, importHeader,
		[]any{"Bình", "", "Hoa", "sai", "", "Chưa", "", "", "", "HS0002"},
		[]any{"Chi", "", "Hoa", "0900000002", "", "Chưa"},
	).Bytes()
	p.must(http.StatusCreated, http.MethodPost, p.org+"/student-imports", file)
	assert.Equal(t, []string{"Chi"}, p.names("q=HS0003"), "HS0002 waits for its row to be corrected")
}

// Many cells can point to one huge text.
func TestPreviewStaysSmall(t *testing.T) {
	t.Parallel()

	p := start(t).center("chu")
	huge := strings.Repeat("ă", 30_000)
	rows := [][]any{importHeader}

	for range 200 {
		rows = append(rows, []any{huge, huge, huge, huge, huge, huge, huge, huge, huge, huge})
	}

	status, answer := p.send(http.MethodPost, p.org+"/student-imports/preview", workbook(t, rows...).Bytes())
	assert.Equal(t, http.StatusOK, status)
	assert.Less(t, len(answer), 4<<20)
	assert.Contains(t, string(answer), `{"column":"full_name","code":"too_long"}`)
}

// The largest file must be stored well before the browser gives up. It is timed,
// so it does not run along with the other tests of this package.
func TestLargestImport(t *testing.T) { //nolint:paralleltest // See above.
	p := start(t).center("chu")
	rows := [][]any{importHeader}

	for i := range 1000 {
		rows = append(rows, []any{
			fmt.Sprintf("Học Sinh %d", i), "", fmt.Sprintf("Mẹ %d", i), fmt.Sprintf("09%08d", i), "Mẹ", "Có", "Giấy", "20/12/2026", "Tủ",
		})
	}

	file := workbook(t, rows...).Bytes()
	began := time.Now()

	imported := p.must(http.StatusCreated, http.MethodPost, p.org+"/student-imports", file)
	assert.InDelta(t, 1000, imported["added"], 0)
	assert.Less(t, time.Since(began), 20*time.Second)
	t.Logf("imported in %s", time.Since(began))

	page := p.must(http.StatusOK, http.MethodGet, p.org+"/students?page=20", nil)
	assert.Len(t, page["students"], 50)
	assert.InDelta(t, 0, page["missing_consent"], 0)
}

// Pressing "import" twice at once must not add everyone twice.
func TestConcurrentImport(t *testing.T) {
	t.Parallel()

	p := start(t).center("chu")
	file := workbook(t, importHeader, []any{"An", "", "Hoa", "0912345678", "", "Chưa"}).Bytes()

	var wait sync.WaitGroup

	statuses := make([]int, 4)
	for i := range statuses {
		wait.Go(func() { statuses[i], _ = p.send(http.MethodPost, p.org+"/student-imports", file) })
	}

	wait.Wait()

	assert.ElementsMatch(t, []int{201, 409, 409, 409}, statuses)
	assert.Equal(t, []string{"An"}, p.names(""))
}

// The database searches with learning.name_key, the server with textinput.Key.
func TestNameKeysAgree(t *testing.T) {
	t.Parallel()

	a := start(t)

	for _, name := range []string{"Đặng Thị Hoà", "NGUYỄN ƯỚC", "Trần Văn Ý", "ĐỖ Quỳnh", "a\u0323\u0302 B", "Zoë O'Neil", "%_\\"} {
		var key string

		a.scan(&key, `SELECT learning.name_key($1)`, name)
		assert.Equal(t, textinput.Key(name), key)
	}
}
