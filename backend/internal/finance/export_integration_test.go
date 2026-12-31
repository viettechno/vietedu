//go:build integration

package finance_test

import (
	"bytes"
	"fmt"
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

	// Chi went to 3 lessons after the only session of the package, and gets 50.000đ back of a month already paid.
	short, chi := p.class("6C", p.packages(100_000, 1)), p.student("Chi")
	sessions := p.lessons(short, firstDays(4)...)
	p.enroll(short, day(lastMonth(1)), chi)

	for _, session := range sessions {
		p.mark(session, chi, "PRESENT")
	}

	paid, _ := p.oweMonth("Dũng")
	p.pay(items(p.tuition(paid)["charges"])[0]["id"], 500_000)
	p.post(fmt.Sprintf("/charges/%v/adjustments", items(p.tuition(paid)["charges"])[0]["id"]),
		object{"amount": -50_000, "cost": 500_000, "reason": "Bớt cho em"})

	const path = "/exports/finance"
	p.hire("ketoan", "ACCOUNTANT").refused(http.StatusForbidden, "forbidden", http.MethodGet, path, nil)

	status, file := p.send(http.MethodGet, p.org+path, nil)
	require.Equal(t, http.StatusOK, status, "%s", file)

	book, err := excelize.OpenReader(bytes.NewReader(file), excelize.Options{RawCellValue: true})
	require.NoError(t, err)
	assert.Equal(t, []string{"Công nợ", "Học phí", "Điều chỉnh", "Gói buổi", "Buổi nợ và bảo lưu", "Số dư", "Tiền đã nhận", "Hoàn tiền"}, book.GetSheetList())

	lines := func(sheet string) [][]string {
		rows, err := book.GetRows(sheet)
		require.NoError(t, err)

		return rows[1:]
	}

	assert.Contains(t, lines("Công nợ"), []string{text(an["code"]), "An", "300000", "0"})
	assert.Contains(t, lines("Công nợ"), []string{text(paid["code"]), "Dũng", "0", "50000"})
	assert.Equal(t, [][]string{{text(chi["code"]), "Chi", "6C", "3", "0"}}, lines("Buổi nợ và bảo lưu"))
	assert.Equal(t, []string{"Dũng", "50000", "Giảm khoản đã đóng", "Bớt cho em"}, lines("Số dư")[0][2:])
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
