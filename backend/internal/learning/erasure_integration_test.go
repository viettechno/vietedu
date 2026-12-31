//go:build integration

package learning_test

import (
	"bytes"
	"fmt"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"
)

// secretive is a student whose every detail has a word that nobody else has.
func secretive() object {
	return object{
		"full_name": "Kinmot An", "birth_date": "2015-09-30", "address": "12 phố Kinhai",
		"guardian": object{"full_name": "Kinba Hoa", "relation": "MOTHER", "phone": "0987650001", "email": "kinbon@example.test"},
	}
}

// remains lists the tables that still have one of words in some column.
func (a *app) remains(words string) []string {
	a.t.Helper()

	rows, err := a.owner.Query(a.t.Context(), `
		SELECT table_schema || '.' || table_name FROM information_schema.tables
		WHERE table_type = 'BASE TABLE' AND table_schema IN ('identity', 'learning', 'finance', 'bankfeed', 'platform', 'subscription')`)
	require.NoError(a.t, err)

	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	require.NoError(a.t, err)
	require.Greater(a.t, len(tables), 30)

	found := []string{}

	for _, table := range tables {
		var has bool

		a.scan(&has, `SELECT EXISTS (SELECT FROM `+table+` t WHERE t::text ~* $1)`, words)

		if has {
			found = append(found, table)
		}
	}

	return found
}

const secrets = `kin(mot|hai|ba|bon|nam|sau|bay)|2015-09-30|987650001` //nolint:gosec // G101: made up, to search for.

func (p *person) erase(student object) object {
	p.app.t.Helper()

	return p.must(http.StatusOK, http.MethodPost, p.path(student)+"/erasure", object{"code": student["code"]})
}

// CON-05: attendance stays, and nothing tells any more who it was.
func TestAnonymizeStudent(t *testing.T) {
	t.Parallel()

	a, ahead := startWithPlans(t)
	p := a.center("chu")
	an := p.add(secretive())
	sibling := p.add(object{"full_name": "Em Út", "guardian": object{
		"full_name": "Kinba Hoa", "relation": "MOTHER", "phone": "0987650001", "email": "kinbon@example.test",
	}})
	other := p.add(newStudent("Bình", "0922222222"))
	parent := a.register("me")

	token, _ := p.invite(an)
	parent.accept(token, "0987650001")

	granted := consent(an, "GRANTED", date(0))
	granted["evidence_note"] = "Zalo Kinnam"
	p.must(http.StatusCreated, http.MethodPost, p.path(an)+"/consents", granted)
	p.answer(other, "GRANTED")

	class := p.class("6A", daily())
	enrolled := p.enroll(class, date(-1), an, other)
	lesson := p.sessions(-1, 0, "")[0]
	p.must(http.StatusOK, http.MethodPost, p.attendance(lesson), marking("", mark(an, "ABSENT", 0), mark(other, "ABSENT", 0)))
	p.must(http.StatusOK, http.MethodPost, p.attendance(lesson), marking("Kinsau đi trễ", mark(an, "PRESENT", 1), mark(other, "LATE", 1)))
	p.must(http.StatusOK, http.MethodPost, p.attendance(lesson), marking("Ghi nhầm", mark(other, "PRESENT", 2)))
	a.exec(`UPDATE learning.enrollments SET discount_percent = 10, discount_reason = 'Kinbay' WHERE student_id = $1`, an["id"])

	erasure := p.path(an) + "/erasure"
	assert.Equal(t, object{"outcome": "ANONYMIZE", "blockers": list{"ENROLLED"}, "reserved_sessions": 0.0, "uncharged": false},
		p.must(http.StatusOK, http.MethodGet, erasure, nil))
	p.refused(http.StatusConflict, "erasure_blocked", "", http.MethodPost, erasure, object{"code": an["code"]})

	for _, enrollment := range items(enrolled["enrollments"]) {
		if enrollment["student_id"] == an["id"] {
			p.change(class, enrollment, "WITHDRAW", date(0))
			assert.Equal(t, list{"ENROLLED"}, p.must(http.StatusOK, http.MethodGet, erasure, nil)["blockers"], "until today is over")
			a.exec(`UPDATE learning.enrollments SET ends_on = $2 WHERE id = $1`, enrollment["id"], date(-1))
		}
	}

	assert.Contains(t, a.remains(secrets), "learning.attendance_changes", "the test finds what is there")
	p.refused(http.StatusBadRequest, "wrong_code", "code", http.MethodPost, erasure, object{"code": other["code"]})

	// A center whose plan has ended still has to answer parents.
	ahead.Store(120)

	assert.InDelta(t, 3, p.activeStudents(), 0)
	assert.Equal(t, object{"outcome": "ANONYMIZE", "blockers": list{}, "reserved_sessions": 0.0, "uncharged": true}, p.erase(an), "nobody set the tuition")
	assert.InDelta(t, 2, p.activeStudents(), 0)

	// The sibling keeps the contact, and the parent the account.
	assert.Equal(t, []string{"learning.guardians"}, a.remains(secrets))
	assert.Equal(t, []string{"chu: Em Út"}, parent.children())
	assert.Equal(t, "Kinba Hoa", firstGuardian(p.must(http.StatusOK, http.MethodGet, p.path(sibling), nil))["full_name"])

	left := p.must(http.StatusOK, http.MethodGet, p.path(an), nil)
	assert.Equal(t, []any{"Học sinh đã xóa", an["code"], "", "", true, true, "WITHDRAWN", list{}},
		[]any{left["full_name"], left["code"], left["birth_date"], left["address"], left["archived"], left["erased"], left["consent"], left["guardians"]})
	assert.Equal(t, "GRANTED", items(left["consents"])[0]["decision"], "the proof of it stays")
	assert.ElementsMatch(t, []string{"Học sinh đã xóa PRESENT 2", "Bình PRESENT 3"}, marks(p.sheet(lesson)))

	var (
		reasons string
		notes   int
	)

	a.scan(&reasons, `SELECT string_agg(reason, ', ' ORDER BY changed_at) FROM learning.attendance_changes`)
	a.scan(&notes, `SELECT count(*) FROM learning.consent_records WHERE evidence_note = 'Tủ hồ sơ' AND guardian_id IS NOT NULL`)
	assert.Equal(t, "Đã xóa, Đã xóa, Ghi nhầm", reasons, "also where Bình was corrected together with An")
	assert.Equal(t, 1, notes, "that of Bình")

	// It is final.
	p.refused(http.StatusConflict, "student_erased", "", http.MethodPost, p.attendance(lesson), marking("Kinmot", mark(an, "ABSENT", 2)))
	p.refused(http.StatusConflict, "student_erased", "", http.MethodPatch, p.path(an), object{"archived": false})
	p.refused(http.StatusConflict, "student_erased", "", http.MethodPost, p.path(an)+"/guardians", guardian("Hoa", "0987650001"))
	p.refused(http.StatusConflict, "student_erased", "", http.MethodGet, erasure, nil)
	p.refused(http.StatusConflict, "student_erased", "", http.MethodPost, erasure, object{"code": an["code"]})
	p.refused(http.StatusConflict, "student_erased", "", http.MethodGet, p.path(an)+"/export", nil)

	p.erase(sibling)
	assert.Empty(t, a.remains(secrets), "nobody shares the contact now")

	var logged, codes int

	a.scan(&logged, `SELECT count(*) FROM platform.audit_logs WHERE entity_id = $1 AND action = 'student.anonymize'`, an["id"])
	a.scan(&codes, `SELECT count(*) FROM platform.audit_logs WHERE concat(before, after) LIKE '%HS0%'`)
	assert.Equal(t, []int{1, 0}, []int{logged, codes}, "the log cannot be changed, so it never has a code")
}

// Someone who never joined a class leaves nothing behind.
func TestDeleteStudent(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an := p.add(secretive())
	p.answer(an, "DECLINED")
	a.exec(`WITH b AS (INSERT INTO platform.import_batches (organization_id, file_sha256, status, created_by)
			SELECT $1, 'x', 'COMMITTED', user_id FROM identity.memberships WHERE organization_id = $1 RETURNING id)
		INSERT INTO platform.import_rows (organization_id, batch_id, row_number, data, student_id) SELECT $1, id, 1, '{}', $2 FROM b`, p.orgID, an["id"])

	path := p.path(an)
	admin, _ := p.hire("quantri", "ADMIN")
	other := a.center("khac")

	for _, one := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, path + "/erasure", nil},
		{http.MethodPost, path + "/erasure", object{"code": an["code"]}},
		{http.MethodGet, path + "/export", nil},
	} {
		admin.refused(http.StatusForbidden, "forbidden", "", one.method, one.path, one.body)
		other.refused(http.StatusNotFound, "not_found", "", one.method, one.path, one.body)
		other.refused(http.StatusNotFound, "not_found", "", one.method, other.path(an)+one.path[len(path):], one.body)
	}

	assert.Equal(t, "DELETE", p.erase(an)["outcome"])
	p.refused(http.StatusNotFound, "not_found", "", http.MethodGet, path, nil)
	assert.Empty(t, a.remains(secrets))

	var tables int

	a.scan(&tables, `SELECT (SELECT count(*) FROM learning.students) + (SELECT count(*) FROM learning.consent_records)
		+ (SELECT count(*) FROM learning.guardians) + (SELECT count(*) FROM platform.import_rows WHERE student_id IS NOT NULL)`)
	assert.Zero(t, tables)
}

func TestExportStudent(t *testing.T) {
	t.Parallel()

	a, _ := startWithPlans(t)
	p := a.center("chu")
	an, binh := p.add(secretive()), p.add(newStudent("Bình", "0922222222"))
	p.answer(an, "GRANTED")
	p.answer(binh, "GRANTED")

	class := p.class("6A", daily())
	p.enroll(class, date(-1), an, binh)
	p.must(http.StatusOK, http.MethodPost, p.attendance(p.sessions(-1, 0, "")[0]), marking("", mark(an, "LATE", 0), mark(binh, "LATE", 0)))

	status, file := p.send(http.MethodGet, p.path(an)+"/export", nil)
	require.Equal(t, http.StatusOK, status, "%s", file)

	book, err := excelize.OpenReader(bytes.NewReader(file))
	require.NoError(t, err)
	assert.Equal(t, []string{
		"Học sinh", "Phụ huynh", "Đồng ý", "Ghi danh", "Điểm danh",
		"Công nợ", "Học phí", "Điều chỉnh", "Gói buổi", "Buổi nợ và bảo lưu", "Số dư", "Tiền đã nhận", "Hoàn tiền",
	}, book.GetSheetList())

	for _, sheet := range book.GetSheetList() {
		rows, err := book.GetRows(sheet)
		require.NoError(t, err)
		assert.NotContains(t, fmt.Sprint(rows), "Bình", sheet)

		if sheet == "Học sinh" || sheet == "Phụ huynh" || sheet == "Đồng ý" || sheet == "Ghi danh" || sheet == "Điểm danh" {
			assert.Len(t, rows, 2, sheet)
		}
	}

	var logged int

	a.scan(&logged, `SELECT count(*) FROM platform.audit_logs WHERE entity_id = $1 AND action = 'student.export'`, an["id"])
	assert.Equal(t, 1, logged)
}
