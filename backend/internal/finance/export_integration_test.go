//go:build integration

package finance_test

import (
	"bytes"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"
)

func TestExport(t *testing.T) {
	t.Parallel()

	a := start(t)
	p := a.center("chu")
	an, _ := p.oweMonth("An")
	statement := p.open()[0]["id"]
	p.record(true, p.line(an["id"], statement, 200_000))

	// The 5 sessions that Bình brought along have no charge.
	class, binh := p.class("6B", p.packages(100_000, 12)), p.student("Bình")
	p.enroll(class, day(lastMonth(1)), binh)
	p.carry(class, p.carried(class, "Bình", 5, 90_000))

	const path = "/exports/finance"
	p.hire("ketoan", "ACCOUNTANT").refused(http.StatusForbidden, "forbidden", http.MethodGet, path, nil)

	status, file := p.send(http.MethodGet, p.org+path, nil)
	require.Equal(t, http.StatusOK, status, "%s", file)

	book, err := excelize.OpenReader(bytes.NewReader(file), excelize.Options{RawCellValue: true})
	require.NoError(t, err)
	assert.Equal(t, []string{"Công nợ", "Học phí", "Điều chỉnh", "Gói buổi", "Tiền đã nhận", "Hoàn tiền"}, book.GetSheetList())

	lines := func(sheet string) [][]string {
		rows, err := book.GetRows(sheet)
		require.NoError(t, err)

		return rows[1:]
	}

	assert.Equal(t, [][]string{{text(an["code"]), "An", "300000", "0"}}, lines("Công nợ"))
	assert.Equal(t, []string{"An", "Lớp An", "Theo tháng"}, lines("Học phí")[0][1:4])
	assert.Equal(t, []string{"500000", "0", "200000", "300000"}, lines("Học phí")[0][5:9])
	assert.Equal(t, []string{"An", "200000", "Chuyển khoản", "Đã xác nhận"}, lines("Tiền đã nhận")[0][2:6])
	assert.Empty(t, lines("Hoàn tiền"))

	brought := false
	for _, line := range lines("Gói buổi") {
		brought = brought || assert.ObjectsAreEqual([]string{text(binh["code"]), "Bình", "6B", "5", "90000", "5"}, append(line[:3:3], line[4:7]...))
	}

	assert.True(t, brought, "%v", lines("Gói buổi"))
	assert.Equal(t, 0, a.count("refunds"))
}
