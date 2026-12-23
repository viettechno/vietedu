package learning_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"

	"github.com/viettechno/vietedu/backend/internal/learning"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
)

// workbook makes a file whose first sheet holds rows; a nil row stays blank.
func workbook(tb testing.TB, rows ...[]any) *bytes.Buffer {
	tb.Helper()

	book := excelize.NewFile()
	defer func() { _ = book.Close() }()

	for i, row := range rows {
		if row != nil {
			cell, err := excelize.CoordinatesToCellName(1, i+1)
			require.NoError(tb, err)
			require.NoError(tb, book.SetSheetRow("Sheet1", cell, &row))
		}
	}

	file, err := book.WriteToBuffer()
	require.NoError(tb, err)

	return file
}

func TestReadSheet(t *testing.T) {
	t.Parallel()

	rows, err := learning.ReadCells(workbook(t,
		[]any{"DANH SÁCH LỚP TOÁN 6A"},
		nil,
		[]any{"STT", "HỌ TÊN (học sinh)", "Ngày sinh", "SĐT", "Phụ huynh:", "Đồng ý *", "Ngày đồng ý"},
		[]any{1, " An ", time.Date(2015, 9, 30, 0, 0, 0, 0, time.UTC), 912345678, "Hoa", "Chưa", 2015},
		nil,
		[]any{2, "Bình", "5/3/2014", "0987 654 321", "Lan", "có", "2026-12-20"},
	))
	require.NoError(t, err)
	assert.Equal(t, map[int]map[string]string{
		4: {
			"full_name": "An", "birth_date": "2015-09-30", "phone": "0912345678", "guardian_name": "Hoa",
			"consent": "Chưa", "consent_date": "2015",
		},
		6: {
			"full_name": "Bình", "birth_date": "2014-03-05", "phone": "0987 654 321", "guardian_name": "Lan",
			"consent": "có", "consent_date": "2026-12-20",
		},
	}, rows)
}

func TestReadSheetRefuses(t *testing.T) {
	t.Parallel()

	header := []any{"Họ và tên học sinh", "Tên phụ huynh", "Số điện thoại", "Phụ huynh đã đồng ý"}
	tooMany := [][]any{header}

	for range 1001 {
		tooMany = append(tooMany, []any{"An"})
	}

	for name, test := range map[string]struct {
		file        *bytes.Buffer
		code, field string
	}{
		"not a workbook": {bytes.NewBufferString("ho ten,sdt"), "unreadable_file", ""},
		"empty":          {workbook(t), "missing_columns", "full_name"},
		"no consent":     {workbook(t, header[:3]), "missing_columns", "consent"},
		"no contact":     {workbook(t, []any{"Họ tên", "Phụ huynh", "Đồng ý"}), "missing_columns", "phone"},
		"too many rows":  {workbook(t, tooMany...), "too_many_rows", ""},
	} {
		_, err := learning.ReadCells(test.file)

		var refusal *httpapi.Error

		require.ErrorAs(t, err, &refusal, name)
		assert.Equal(t, test.code, refusal.Code, name)
		assert.Equal(t, test.field, refusal.Field, name)
	}
}

func TestTemplateIsUnderstood(t *testing.T) {
	t.Parallel()

	var file bytes.Buffer
	require.NoError(t, learning.WriteTemplate(&file))

	rows, err := learning.ReadCells(bytes.NewReader(file.Bytes()))
	require.NoError(t, err, "every required column is there")
	assert.Empty(t, rows, "the example is not on the sheet that is read")
}
