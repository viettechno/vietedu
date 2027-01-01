package scenarios_test

import (
	"bytes"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"
)

func workbook(t *testing.T, rows ...[]any) upload {
	t.Helper()

	book := excelize.NewFile()
	defer func() { _ = book.Close() }()

	for i, row := range rows {
		require.NoError(t, book.SetSheetRow("Sheet1", fmt.Sprintf("A%d", i+1), &row))
	}

	var file bytes.Buffer

	require.NoError(t, book.Write(&file))

	return file.Bytes()
}

// sheets reads an Excel file as text, by the name of the sheet.
func (a *actor) sheets(path string) map[string]string {
	a.t.Helper()

	status, file := a.send(http.MethodGet, path, nil)
	require.Equal(a.t, http.StatusOK, status, "%s", file)

	book, err := excelize.OpenReader(bytes.NewReader(file))
	require.NoError(a.t, err)

	defer func() { _ = book.Close() }()

	found := map[string]string{}

	for _, sheet := range book.GetSheetList() {
		rows, err := book.GetRows(sheet)
		require.NoError(a.t, err)

		found[sheet] = fmt.Sprint(rows)
	}

	return found
}

// studentRows is a file with good and wrong rows; every wrong one has no parent.
func studentRows(t *testing.T, good, wrong int) upload {
	t.Helper()

	rows := [][]any{{"Họ và tên học sinh", "Tên phụ huynh", "Số điện thoại phụ huynh", "Quan hệ với học sinh", "Phụ huynh đã đồng ý"}}
	for i := range good {
		rows = append(rows, []any{fmt.Sprintf("Học sinh %d", i+1), fmt.Sprintf("Phụ huynh %d", i+1), phone(), "Mẹ", "Chưa"})
	}

	for i := range wrong {
		rows = append(rows, []any{fmt.Sprintf("Thiếu %d", i+1), "", phone(), "Mẹ", "Chưa"})
	}

	return workbook(t, rows...)
}

// Scenario: E2E-STU-001.
func TestAddStudentWithTheLeastData(t *testing.T) {
	t.Parallel()

	a := center(t)
	student := a.student("Nguyễn Minh An")
	assert.Equal(t, []string{"", "", "PENDING"}, []string{student.text("birth_date"), student.text("address"), student.text("consent")})
	assert.NotEmpty(t, student.text("code"))

	page := a.get("/students?q=minh%20an")
	assert.Equal(t, []int{1, 1}, page.numbers("total", "missing_consent"))

	body := newStudent("Bình")
	body["guardian"] = object{"full_name": "Mẹ Bình", "relation": "MOTHER", "phone": "", "email": ""}
	a.refused(http.StatusBadRequest, "contact_required", http.MethodPost, "/students", body)

	changed := a.patch("/students/"+student.text("id"), object{"birth_date": "2015-09-30", "address": "12 Ngõ Sáng"})
	assert.Equal(t, "2015-09-30", changed.text("birth_date"))
}

// Scenario: E2E-STU-002.
func TestPossibleDuplicate(t *testing.T) {
	t.Parallel()

	a := center(t)
	body := newStudent("Nguyễn An")
	first := a.create("/students", body)
	a.refused(http.StatusConflict, "possible_duplicate", http.MethodPost, "/students", body)

	body["allow_duplicate"] = true
	assert.NotEqual(t, first.text("code"), a.create("/students", body).text("code"))
	assert.Equal(t, 2, a.get("/students").number("total"))
}

// Scenario: E2E-STU-003.
func TestImportStudents(t *testing.T) {
	t.Parallel()

	a := center(t)
	assert.Contains(t, fmt.Sprint(a.sheets("/v1/student-import-template")), "Họ và tên học sinh")

	file := studentRows(t, 290, 10)
	preview := a.post("/student-imports/preview", file)
	wrong := []string{}

	for _, row := range preview.items("rows") {
		if row.text("status") == "ERROR" {
			wrong = append(wrong, row.text("full_name")+" "+row.items("errors")[0].text("column"))
		}
	}

	require.Len(t, preview.items("rows"), 300)
	require.Len(t, wrong, 10)
	assert.Equal(t, "Thiếu 1 guardian_name", wrong[0])
	assert.Zero(t, a.get("/students").number("total"), "a preview stores nothing")

	assert.Equal(t, []int{290, 0, 10}, a.create("/student-imports", file).numbers("added", "duplicates_skipped", "errors_skipped"))
	assert.Equal(t, 290, a.get("/students").number("total"))

	assert.Equal(t, true, a.post("/student-imports/preview", file)["already_imported"])
	a.refused(http.StatusConflict, "already_imported", http.MethodPost, "/student-imports", file)
	assert.Equal(t, 290, a.get("/students").number("total"))
	a.refused(http.StatusBadRequest, "unreadable_file", http.MethodPost, "/student-imports/preview", upload("không phải Excel"))
}

// Scenario: E2E-STU-004.
func TestConsentNeedsEveryDetail(t *testing.T) {
	t.Parallel()

	a := center(t)
	student := a.student("An")
	path := "/students/" + student.text("id") + "/consents"
	assert.NotEmpty(t, a.get("/consent-form").text("body"))

	for field, value := range map[string]any{
		"guardian_id": "", "decision": "", "method": "", "decided_on": "", "evidence_note": " ", "form_version": 0,
	} {
		body := consent(student, "GRANTED")
		body[field] = value
		status, answer := a.send(http.MethodPost, path, body)
		assert.Contains(t, []int{http.StatusBadRequest, http.StatusNotFound}, status, "%s: %s", field, answer)
	}

	assert.Equal(t, "PENDING", a.get("/students/"+student.text("id")).text("consent"))
	a.answer(student, "GRANTED")

	stored := a.get("/students/" + student.text("id"))
	assert.Equal(t, "GRANTED", stored.text("consent"))
	assert.Equal(t, []string{"Mẹ An", "Cô Chủ"}, []string{stored.items("consents")[0].text("guardian_name"), stored.items("consents")[0].text("recorded_by")})
}

// Scenario: E2E-STU-005.
func TestRefusedConsentStopsEverythingNew(t *testing.T) {
	t.Parallel()

	a := center(t)
	student := a.student("An")
	class := a.pastClass("6A", 2, a.monthly(500_000))
	a.enroll(class, student, day(lastMonth(1)))
	lessons := a.pastLessons(class)
	a.mark(lessons[0], student, "PRESENT")

	a.answer(student, "GRANTED")
	a.answer(student, "WITHDRAWN")
	assert.Equal(t, false, a.attendance(lessons[1], student)["markable"])
	a.refused(http.StatusConflict, consentNo, http.MethodPost, sheetOf(lessons[1]), marking("", student, "PRESENT", 0))
	assert.Equal(t, "REFUSED", a.month(lastMonth(1)).items("lines")[0].text("state"))

	assert.Equal(t, "PRESENT", a.attendance(lessons[0], student).text("status"), "what was there stays")
	a.answer(student, "GRANTED")
	a.mark(lessons[1], student, "PRESENT")
	a.issue(lastMonth(1))
	assert.Equal(t, 500_000, a.tuition(student).number("owed"))
}

// Scenario: E2E-STU-006.
func TestMissingConsentOnlyWarns(t *testing.T) {
	t.Parallel()

	a := center(t)
	student := a.student("An")
	class := a.pastClass("6A", 1, a.monthly(500_000))
	a.enroll(class, student, day(lastMonth(1)))

	lesson := a.pastLessons(class)[0]
	assert.Equal(t, []string{"PENDING", "true"},
		[]string{a.attendance(lesson, student).text("consent"), a.attendance(lesson, student).text("markable")})
	a.mark(lesson, student, "PRESENT")
	assert.Equal(t, "PENDING", a.month(lastMonth(1)).items("lines")[0].text("consent"))
	a.issue(lastMonth(1))
	assert.Equal(t, 500_000, a.tuition(student).number("owed"))
}

// Scenario: E2E-STU-007.
func TestEraseStudent(t *testing.T) {
	t.Parallel()

	a := center(t)
	student := a.student("Trần Bí Mật")
	path := "/students/" + student.text("id")
	a.patch(path, object{"birth_date": "2014-02-03", "address": "9 Ngõ Khuất"})

	class := a.pastClass("6A", 2, a.monthly(500_000))
	enrollment := a.enroll(class, student, day(lastMonth(1)))
	lessons := a.pastLessons(class)
	a.markAll(lessons, student, "PRESENT")
	a.issue(lastMonth(1))

	exported := a.sheets(path + "/export")
	assert.Contains(t, exported["Học sinh"], "Trần Bí Mật")
	assert.Contains(t, exported["Học sinh"], "03/02/2014")
	a.hire("Quản trị", "ADMIN").refused(http.StatusForbidden, forbidden, http.MethodGet, path+"/export", nil)

	assert.Equal(t, list{"ENROLLED", "OWED"}, a.get(path + "/erasure")["blockers"])

	code := object{"code": student["code"]}
	a.refused(http.StatusConflict, "erasure_blocked", http.MethodPost, path+"/erasure", code)
	a.receive(true, student, 500_000)
	a.change(class, enrollment, "WITHDRAW", days(-1))
	a.refused(http.StatusBadRequest, "wrong_code", http.MethodPost, path+"/erasure", object{"code": "SAI"})

	money := func() []int { return a.month(lastMonth(1)).numbers("issued_count", "issued_amount") }
	before := money()

	assert.Equal(t, "ANONYMIZE", a.post(path+"/erasure", code).text("outcome"))
	assert.Equal(t, before, money(), "the money stays")
	assert.Equal(t, 500_000, a.payments(student).items("payments")[0].number("amount"))

	secrets := []string{"Bí Mật", "2014-02-03", "03/02/2014", "Ngõ Khuất", phoneOf(student)}

	for _, place := range []string{path, path + "/tuition", path + "/payments", "/students?archived=true", "/classes/" + class.text("id"), sheetOf(lessons[0]), "/payments", "/debts"} {
		_, answer := a.send(http.MethodGet, place, nil)
		for _, secret := range secrets {
			assert.NotContains(t, string(answer), secret, place)
		}
	}

	for _, export := range []string{"learning", "finance"} {
		text := fmt.Sprint(a.sheets("/exports/" + export))
		for _, secret := range secrets {
			assert.NotContains(t, text, secret, export)
		}
	}
}

// Scenario: E2E-STU-008.
func TestTeachersSeeTheirOwnStudents(t *testing.T) {
	t.Parallel()

	a := center(t)
	teacher := a.hire("Cô Hoa", "TEACHER")
	mine, other := a.student("An"), a.student("Bình")
	a.enroll(a.pastClass("6A", 2, nil, a.teaches(teacher, "MAIN")), mine, day(lastMonth(1)))
	hidden := a.pastClass("6B", 2, nil)
	a.enroll(hidden, other, day(lastMonth(1)))

	assert.Equal(t, []string{"An"}, column(teacher.get("/students").items("students"), "full_name"))
	assert.Equal(t, []string{"6A"}, column(teacher.get("/classes").items("classes"), "name"))

	for _, path := range []string{"/students/" + other.text("id"), "/classes/" + hidden.text("id")} {
		status, _ := teacher.send(http.MethodGet, path, nil)
		assert.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, status, path)
	}

	for _, path := range []string{"/students/" + mine.text("id") + "/tuition", "/debts", "/payments", "/open-statements"} {
		teacher.refused(http.StatusForbidden, forbidden, http.MethodGet, path, nil)
	}
}

// Scenario: E2E-STU-009.
func TestGuardians(t *testing.T) {
	t.Parallel()

	a := center(t)
	student := a.student("An")
	path := "/students/" + student.text("id") + "/guardians"
	father := object{"full_name": "Bố An", "relation": "FATHER", "phone": "", "email": "bo.an@example.test"}
	changed := a.create(path, father)
	require.Len(t, changed.items("guardians"), 2)

	added := where(changed.items("guardians"), "full_name", "Bố An").text("id")
	assert.Equal(t, "0988888888", where(a.patch(path+"/"+added, object{"phone": "0988 888 888"}).items("guardians"), "id", added).text("phone"))
	a.answer(student, "GRANTED")
	a.refused(http.StatusConflict, "guardian_has_consent", http.MethodDelete, contactOf(student), nil)
	require.Len(t, a.remove(path+"/"+added).items("guardians"), 1)

	other := a.student("Bình")
	a.refused(http.StatusConflict, "last_guardian", http.MethodDelete, contactOf(other), nil)
	assert.NotContains(t, fmt.Sprint(a.get("/students/"+student.text("id"))), "Bố An")
}
