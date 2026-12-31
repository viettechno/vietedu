package learning_test

import (
	"bytes"
	"strconv"
	"strings"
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

func TestReadSheetKeepsWhatIsNotADateOrPhone(t *testing.T) {
	t.Parallel()

	header := []any{"Họ tên", "Phụ huynh", "Đồng ý", "SĐT", "Ngày sinh", "Mã học sinh"}
	rows, err := learning.ReadCells(workbook(
		t, header,
		[]any{"An", "Hoa", "Chưa", "9.12345678E+8", 8, "6E12"},
		[]any{"An", "Hoa", "Chưa", 2812345678, 30.09, ""},
		[]any{"An", "Hoa", "Chưa", "1e40000000", 30.09, "1e40000000"}, // Must not be written out in digits.
	))
	require.NoError(t, err)
	assert.Equal(t, "0912345678", rows[2]["phone"])
	assert.Equal(t, "8", rows[2]["birth_date"], "an age")
	assert.Equal(t, "6E12", rows[2]["code"], "class 6E, student 12")
	assert.Equal(t, "1e40000000", rows[4]["phone"])
	assert.Equal(t, "02812345678", rows[3]["phone"], "a landline")
	assert.Equal(t, "30.09", rows[3]["birth_date"])
}

func TestReadSheetFindsTheHeaderBelowALetterhead(t *testing.T) {
	t.Parallel()

	rows, err := learning.ReadCells(workbook(t,
		[]any{"Địa chỉ:", "12 Lê Lợi", "Điện thoại:", "02812345678"},
		[]any{"Họ tên", "Phụ huynh", "SĐT", "Đồng ý"},
		[]any{"An", "Hoa", "0912345678", "Chưa"},
	))
	require.NoError(t, err)
	assert.Equal(t, "An", rows[3]["full_name"])
}

func TestReadSheetKeepsCodesAsShown(t *testing.T) {
	t.Parallel()

	book := excelize.NewFile()
	defer func() { _ = book.Close() }()

	format := "000"
	style, err := book.NewStyle(&excelize.Style{CustomNumFmt: &format})
	require.NoError(t, err)
	require.NoError(t, book.SetSheetRow("Sheet1", "A1", &[]any{"Mã học sinh", "Họ tên", "Phụ huynh", "SĐT", "Đồng ý"}))
	require.NoError(t, book.SetSheetRow("Sheet1", "A2", &[]any{1, "An", "Hoa", "0912345678", "Chưa"}))
	require.NoError(t, book.SetSheetRow("Sheet1", "A3", &[]any{202600000012, "Bình", "Hoa", "0912345678", "Chưa"}))
	require.NoError(t, book.SetCellStyle("Sheet1", "A2", "A2", style))

	file, err := book.WriteToBuffer()
	require.NoError(t, err)

	rows, err := learning.ReadCells(file)
	require.NoError(t, err)
	assert.Equal(t, "001", rows[2]["code"])
	assert.Equal(t, "202600000012", rows[3]["code"])
}

// Many wide rows of long text must not keep the server busy. Not parallel: the
// package's other tests would compete for the CPU and count as reading time.
func TestReadSheetIsQuickToRefuse(t *testing.T) {
	wide := make([]any, 16_384)
	for i := range wide {
		wide[i] = strings.Repeat("ế", 1000)
	}

	file := workbook(t, wide, wide, wide)
	began := time.Now()
	_, err := learning.ReadCells(file)
	require.ErrorContains(t, err, "missing_columns")
	assert.Less(t, time.Since(began), 5*time.Second)
}

func TestReadSheetNeverDropsASheet(t *testing.T) {
	t.Parallel()

	header := []any{"Họ tên", "Phụ huynh", "Đồng ý", "SĐT"}
	sheets := func(first, second [][]any) *bytes.Buffer {
		book := excelize.NewFile()
		defer func() { _ = book.Close() }()

		_, err := book.NewSheet("6B")
		require.NoError(t, err)

		for sheet, rows := range map[string][][]any{"Sheet1": first, "6B": second} {
			for i, row := range rows {
				require.NoError(t, book.SetSheetRow(sheet, "A"+strconv.Itoa(i+1), &row))
			}
		}

		file, err := book.WriteToBuffer()
		require.NoError(t, err)

		return file
	}

	student := []any{"An", "Hoa", "Chưa", "0912345678"}

	rows, err := learning.ReadCells(sheets([][]any{header}, [][]any{header, student}))
	require.NoError(t, err)
	assert.Len(t, rows, 1, "the first sheet is empty")

	rows, err = learning.ReadCells(sheets([][]any{header, student}, [][]any{{"Ghi chú", "Khác"}}))
	require.NoError(t, err)
	assert.Len(t, rows, 1)

	for _, second := range [][][]any{{header, student}, {header[:2], student[:2]}} {
		_, err = learning.ReadCells(sheets([][]any{header, student}, second))
		require.ErrorContains(t, err, "several_sheets")
	}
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
		"two parents": {
			workbook(t, []any{"Họ tên", "Phụ huynh", "SĐT phụ huynh", "Điện thoại", "Đồng ý"}), "repeated_column", "phone",
		},
		"the student's phone": {
			workbook(t, []any{"Họ tên", "SĐT (học sinh)", "Phụ huynh", "Đồng ý"}), "missing_columns", "phone",
		},
		"too many rows": {workbook(t, tooMany...), "too_many_rows", ""},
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
