//go:build integration

package learning_test

import (
	"bytes"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"
)

// PLN-01: the owner takes the data away, also after the plan ended.
func TestExport(t *testing.T) {
	t.Parallel()

	a, ahead := startWithPlans(t)
	p, other := a.center("chu"), a.center("khac")
	other.add(newStudent("Người Khác", "0912345699"))

	an := p.add(newStudent("=1+1", "0912345601"))
	class := p.class("Toán 6", object{"schedule": schedule(date(0), date(30), slot(0, "00:00"))})
	p.enroll(class, date(0), an)
	p.must(http.StatusOK, http.MethodPost, p.attendance(p.sessions(0, 0, "")[0]), marking("", mark(an, "LATE", 0)))
	ahead.Store(120)

	path := p.org + "/exports/learning"
	admin, _ := p.hire("quantri", "ADMIN")

	admin.refused(http.StatusForbidden, "forbidden", "", http.MethodGet, path, nil)
	other.refused(http.StatusNotFound, "not_found", "", http.MethodGet, path, nil)

	status, file := p.send(http.MethodGet, path, nil)
	require.Equal(t, http.StatusOK, status, "%s", file)

	book, err := excelize.OpenReader(bytes.NewReader(file))
	require.NoError(t, err)
	assert.Equal(t, []string{"Học sinh", "Phụ huynh", "Lớp", "Ghi danh", "Buổi học", "Điểm danh"}, book.GetSheetList())

	line := func(sheet string) []string {
		rows, err := book.GetRows(sheet)
		require.NoError(t, err)
		require.GreaterOrEqual(t, len(rows), 2, sheet)

		return rows[1]
	}

	students, err := book.GetRows("Học sinh")
	require.NoError(t, err)
	assert.Len(t, students, 2, "nobody of another center")
	assert.Equal(t, "=1+1", line("Học sinh")[1])

	formula, err := book.GetCellFormula("Học sinh", "B2")
	require.NoError(t, err)
	assert.Empty(t, formula)

	assert.Equal(t, []string{"Mẹ", "0912345601"}, line("Phụ huynh")[3:5])
	assert.Equal(t, "Toán 6", line("Lớp")[0])
	assert.Equal(t, "Đang học", line("Ghi danh")[3])

	marked := line("Điểm danh")
	assert.Equal(t, []string{"00:00", "Toán 6", fmt.Sprint(an["code"]), "=1+1", "Đi muộn"}, marked[1:6])
	assert.Regexp(t, `^\d\d/\d\d/\d{4}$`, marked[0])

	var logged int

	a.scan(&logged, `SELECT count(*) FROM platform.audit_logs WHERE action = 'learning.export'`)
	assert.Equal(t, 1, logged)

	for range 9 {
		status, _ := p.send(http.MethodGet, path, nil)
		assert.Equal(t, http.StatusOK, status)
	}

	p.refused(http.StatusTooManyRequests, "too_many_attempts", "", http.MethodGet, path, nil)
}
