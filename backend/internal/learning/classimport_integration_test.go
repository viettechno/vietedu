//go:build integration

package learning_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var classHeader = []any{"Tên lớp", "Môn", "Khóa", "Giáo viên", "Trợ giảng", "Lịch học", "Học từ ngày", "Đến ngày"}

func (p *person) previewClasses(file []byte) []object {
	p.app.t.Helper()

	status, text := p.send(http.MethodPost, p.org+"/class-imports/preview", file)
	require.Equal(p.app.t, http.StatusOK, status, string(text))

	var answer object
	require.NoError(p.app.t, json.Unmarshal(text, &answer))

	return items(answer["rows"])
}

func (p *person) importClasses(file []byte) object {
	p.app.t.Helper()

	return p.must(http.StatusCreated, http.MethodPost, p.org+"/class-imports", file)
}

func (p *person) classNamed(name string) object {
	p.app.t.Helper()

	for _, class := range items(p.must(http.StatusOK, http.MethodGet, p.org+"/classes", nil)["classes"]) {
		if class["name"] == name {
			return class
		}
	}

	p.app.t.Fatalf("no class %s", name)

	return nil
}

func TestImportClasses(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	p.hire("hoa", "TEACHER")
	p.hire("lan", "TEACHER")
	_, gone := p.hire("cu", "TEACHER")
	_, err := a.owner.Exec(t.Context(), `UPDATE identity.memberships SET status = 'REVOKED' WHERE id = $1`, gone)
	require.NoError(t, err)
	p.class("Văn 7", nil)

	day := weekday(-7) + 1 // As in T2 for Monday.
	lesson := fmt.Sprintf("T%d 18h-19h30", day)

	if day == 8 {
		lesson = "CN 18h-19h30"
	}

	file := workbook(
		t, classHeader,
		[]any{" Toán  6A ", "toán", "Toán 6", "cô Lan", "Hoa, Minh", lesson, date(-7), ""}, // 2
		[]any{"Toán 6B", "Toán", "", "", "", "", "", ""},                                   // 3
		[]any{"văn 7", "Văn", "", "", "", "", "", ""},                                      // 4: exists
		[]any{"toán 6b", "Toán", "", "", "", "", "", ""},                                   // 5: repeats row 3
		[]any{"Lý 8", "", "", "Cu", "", "tối thứ hai", "", ""},                             // 6
		[]any{"Hóa 8", "Hóa", "", "", "", lesson, "1/1/2020", ""},                          // 7
		[]any{"Sinh 8", "Sinh", "", "", "", lesson, date(0), date(-1)},                     // 8
	).Bytes()

	rows := p.previewClasses(file)
	require.Len(t, rows, 7)

	statuses, errs := []any{}, map[any]map[any]any{}

	for _, row := range rows {
		statuses = append(statuses, row["status"])

		for _, e := range items(row["errors"]) {
			if errs[row["row"]] == nil {
				errs[row["row"]] = map[any]any{}
			}

			errs[row["row"]][e["column"]] = e["code"]
		}
	}

	assert.Equal(t, []any{"READY", "READY", "DUPLICATE", "ERROR", "ERROR", "ERROR", "ERROR"}, statuses)
	assert.Equal(t, map[any]map[any]any{
		5.0: {"name": "repeated_class"},
		6.0: {"subject": "required", "schedule": "invalid_schedule", "from": "required"},
		7.0: {"from": "invalid_date"},
		8.0: {"to": "invalid_date"},
	}, errs)
	assert.Equal(t, "Toán 6A", rows[0]["name"])
	assert.Equal(t, list{object{"display_name": "lan", "role": "MAIN"}, object{"display_name": "hoa", "role": "ASSISTANT"}}, rows[0]["teachers"])
	assert.Equal(t, list{"Minh"}, rows[0]["unknown_teachers"])
	assert.Equal(t, list{slot(-7, "18:00")}, normalized(rows[0]["slots"]))
	assert.Equal(t, list{"Cu"}, rows[4]["unknown_teachers"], "someone who left cannot be added")

	var stored int

	a.scan(&stored, `SELECT count(*) FROM learning.classes`)
	assert.Equal(t, 1, stored, "a preview stores nothing")

	assert.Equal(t, object{"added": 2.0, "duplicates_skipped": 1.0, "errors_skipped": 4.0}, p.importClasses(file))

	created := p.classNamed("Toán 6A")
	assert.Equal(t, "Toán 6", created["course"])
	assert.Len(t, created["teachers"], 2)
	assert.Equal(t, []string{date(-7) + " 18:00", date(0) + " 18:00"},
		times(p.sessions(-14, 6, fmt.Sprintf("&class_id=%v", created["id"]))), "lessons before today exist too")
	assert.Equal(t, "Toán", p.classNamed("Toán 6B")["course"], "named after the subject")

	// The same file again adds nothing twice.
	p.refused(http.StatusConflict, "nothing_to_import", "", http.MethodPost, p.org+"/class-imports", file)
}

// normalized turns what JSON made of a slot into what slot returns.
func normalized(slots any) list {
	found := list{}

	for _, item := range items(slots) {
		weekday, _ := item["weekday"].(float64)
		minutes, _ := item["duration_minutes"].(float64)
		found = append(found, object{"weekday": int(weekday), "start_time": item["start_time"], "duration_minutes": int(minutes)})
	}

	return found
}

func TestImportClassesFindsTeachers(t *testing.T) {
	t.Parallel()

	p := start(t).center("chu")

	rename := func(membership, name string) {
		_, err := p.app.owner.Exec(t.Context(), `UPDATE identity.users u SET display_name = $2
			FROM identity.memberships m WHERE m.user_id = u.id AND m.id = $1`, membership, name)
		require.NoError(t, err)
	}

	for i, name := range []string{"Nguyễn Hạ", "Trần Hùng", "Lê Minh", "lê minh", "Cô Thu", "Lan", "Lân", "Cô Mai"} {
		_, membership := p.hire(fmt.Sprintf("gv%d", i), "TEACHER")
		rename(membership, name)
	}

	rows := p.previewClasses(workbook(
		t, classHeader,
		[]any{"1", "Toán", "", "Nguyễn Hà", ""},             // someone else
		[]any{"2", "Toán", "", "nguyen ha", ""},             // typed without accents
		[]any{"3", "Toán", "", "Lê Minh", ""},               // which one?
		[]any{"4", "Toán", "", "thầy Trần Hùng và Thu", ""}, // with and without a title
		[]any{"5", "Toán", "", "Trần Hùng", "Trần Hùng"},    // twice
		[]any{"6", "Toán", "", "Lan, cô Lân", ""},           // each as written
		[]any{"7", "Toán", "", "thầy Mai", "ms. Mai"},       // only the second one is cô Mai
	).Bytes())

	found := func(row int) []any {
		names := []any{}
		for _, teacher := range items(rows[row]["teachers"]) {
			names = append(names, teacher["display_name"])
		}

		return names
	}

	assert.Empty(t, found(0))
	assert.Equal(t, []any{"Nguyễn Hạ"}, found(1))
	assert.Equal(t, list{"Lê Minh"}, rows[2]["unknown_teachers"])
	assert.Equal(t, []any{"Trần Hùng", "Cô Thu"}, found(3))
	assert.Equal(t, []any{"Trần Hùng"}, found(4))
	assert.Equal(t, []any{"Lan", "Lân"}, found(5))
	assert.Equal(t, []any{"Cô Mai"}, found(6))
	assert.Equal(t, list{"thầy Mai"}, rows[6]["unknown_teachers"])
}

func TestImportClassesOfATeacherAlone(t *testing.T) {
	t.Parallel()

	p := start(t).register("an")
	created := p.must(http.StatusCreated, http.MethodPost, "/v1/organizations", object{"kind": "INDIVIDUAL", "name": "Lớp cô An"})
	p.org = fmt.Sprintf("/v1/organizations/%v", created["organization_id"])

	p.importClasses(workbook(t, classHeader, []any{"Toán 6A", "Toán", "", "Cô An dạy", ""}).Bytes())
	assert.Equal(t, "an", items(p.classNamed("Toán 6A")["teachers"])[0]["display_name"])
}

func TestWhoImportsClasses(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	file := workbook(t, classHeader, []any{"Toán 6A", "Toán"}).Bytes()
	teacher, _ := p.hire("co", "TEACHER")
	accountant, _ := p.hire("ketoan", "ACCOUNTANT")
	stranger := a.center("khac")
	stranger.org = p.org

	for _, path := range []string{"/class-imports/preview", "/class-imports"} {
		teacher.refused(http.StatusForbidden, "forbidden", "", http.MethodPost, p.org+path, file)
		accountant.refused(http.StatusForbidden, "forbidden", "", http.MethodPost, p.org+path, file)
		stranger.refused(http.StatusNotFound, "not_found", "", http.MethodPost, p.org+path, file)
	}

	receptionist, _ := p.hire("letan", "RECEPTIONIST")
	receptionist.importClasses(file)

	// Another organization can have a class of the same name.
	other := a.center("nua")
	assert.Equal(t, "READY", other.previewClasses(file)[0]["status"])

	template, _ := teacher.send(http.MethodGet, "/v1/class-import-template", nil)
	assert.Equal(t, http.StatusOK, template)
}

// PLN: once the plan has ended, no new classes, neither one by one nor from a file.
func TestImportClassesWithoutAPlan(t *testing.T) {
	t.Parallel()

	a, ahead := startWithPlans(t)
	p := a.center("chu")
	file := workbook(t, classHeader, []any{"Toán 6A", "Toán"}).Bytes()

	ahead.Store(200)

	for _, path := range []string{"/class-imports/preview", "/class-imports"} {
		status, text := p.send(http.MethodPost, p.org+path, file)
		assert.Equal(t, http.StatusConflict, status)
		assert.Contains(t, string(text), "subscription_expired")
	}
}

func TestLargestClassImport(t *testing.T) {
	p := start(t).center("chu")
	rows := [][]any{classHeader}

	for i := range 200 {
		rows = append(rows, []any{fmt.Sprintf("Lớp %d", i), "Toán", "", "chu", "", "2-4-6 18h-19h30; T7-CN 8h-9h", date(-360), ""})
	}

	file := workbook(t, rows...).Bytes()
	began := time.Now()

	assert.InDelta(t, 200, p.importClasses(file)["added"], 0)
	assert.Less(t, time.Since(began), 30*time.Second)
	t.Logf("imported in %s", time.Since(began))

	p.refused(http.StatusBadRequest, "too_many_rows", "", http.MethodPost, p.org+"/class-imports",
		workbook(t, append(rows, []any{"Thêm", "Toán"})...).Bytes())
}

func TestConcurrentClassImport(t *testing.T) {
	t.Parallel()

	p := start(t).center("chu")
	file := workbook(t, classHeader, []any{"Toán 6A", "Toán"}).Bytes()

	var wait sync.WaitGroup

	statuses := make([]int, 4)
	for i := range statuses {
		wait.Go(func() { statuses[i], _ = p.send(http.MethodPost, p.org+"/class-imports", file) })
	}

	wait.Wait()

	assert.ElementsMatch(t, []int{201, 409, 409, 409}, statuses)
}
