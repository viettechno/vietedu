package learning

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
	"golang.org/x/text/unicode/norm"

	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/platform/textinput"
)

const (
	maxImportRows  = 1000
	maxScannedRows = 20_000 // with blank ones
	maxHeaderRow   = 20
	maxColumns     = 200
	maxTitle       = 200 // bytes
	maxSheets      = 50
	maxReading     = 20 * time.Second
	maxCell        = 4 * (maxEvidence + 1) // bytes, more than the longest field can take
	// 1920 in Excel's day count. Smaller numbers are an age, a year or a mistake.
	firstDay = 7306
	// Unpacked size. At this limit excelize also never writes parts of the file,
	// which hold personal data, to a temporary folder.
	maxUnpacked = 16 << 20

	sheetStudents = "Học sinh"
	sheetGuide    = "Hướng dẫn"

	answerYes     = "Có"
	answerNotYet  = "Chưa"
	answerPaper   = "Giấy"
	answerMessage = "Tin nhắn"
)

var (
	errUnreadableFile = &httpapi.Error{Status: http.StatusBadRequest, Code: "unreadable_file"}
	errMissingColumns = &httpapi.Error{Status: http.StatusBadRequest, Code: "missing_columns"}
	errSeveralSheets  = &httpapi.Error{Status: http.StatusBadRequest, Code: "several_sheets"}
	errRepeatedColumn = &httpapi.Error{Status: http.StatusBadRequest, Code: "repeated_column"}
	errTooManyRows    = &httpapi.Error{Status: http.StatusBadRequest, Code: "too_many_rows"}
)

// importList is a kind of list that can be imported.
type importList struct {
	sheet   string // its sheet in the template
	key     string // the column without which a sheet is no such list
	columns []importColumn
	oneOf   []string // the file must have one of these columns
	maxRows int

	names map[string]*importColumn
}

// importColumn is a column of the template. Titles are matched without case and
// accents, wherever the column stands.
type importColumn struct {
	field    string
	title    string
	aliases  []string // as textinput.Key returns them
	required bool     // the file must have the column
	choices  []string
	width    float64
	guide    string
	example  string
}

var studentList = newImportList(importList{
	sheet: sheetStudents, key: fieldFullName, columns: studentColumns, oneOf: []string{fieldPhone, fieldEmail}, maxRows: maxImportRows,
})

var studentColumns = []importColumn{
	{
		field: fieldFullName, title: "Họ và tên học sinh", required: true, width: 28,
		aliases: []string{"ho ten hoc sinh", "ten hoc sinh", "hoc sinh", "ho va ten", "ho ten"},
		guide:   "Bắt buộc.", example: "Nguyễn Minh An",
	},
	{
		field: fieldGuardianName, title: "Tên phụ huynh", required: true, width: 28,
		aliases: []string{"ho ten phu huynh", "ho va ten phu huynh", "phu huynh", "nguoi lien he"},
		guide:   "Bắt buộc.", example: "Trần Thị Hoa",
	},
	{
		field: fieldPhone, title: "Số điện thoại phụ huynh", width: 24,
		aliases: []string{"so dien thoai", "dien thoai", "dien thoai phu huynh", "sdt", "sdt phu huynh"},
		guide:   "Cần số điện thoại hoặc email.", example: "0912345678",
	},
	{
		field: fieldEmail, title: "Email phụ huynh", width: 28, aliases: []string{"email"},
		guide: "Cần số điện thoại hoặc email.", example: "hoa@example.com",
	},
	{
		field: fieldRelation, title: "Quan hệ với học sinh", width: 22, aliases: []string{"quan he"},
		choices: []string{"Mẹ", "Bố", "Người giám hộ", "Khác"},
		guide:   "Chọn Mẹ, Bố, Người giám hộ hoặc Khác. Để trống được tính là Khác. Bắt buộc khi đã có đồng ý.", example: "Mẹ",
	},
	{
		field: fieldConsent, title: "Phụ huynh đã đồng ý", required: true, width: 22,
		aliases: []string{"dong y", "da dong y", "phu huynh dong y"}, choices: []string{answerYes, answerNotYet},
		guide: "Bắt buộc. Chỉ ghi Có khi phụ huynh đã trả lời đồng ý theo mẫu xin đồng ý trong Viettechno Edu. " +
			"Ghi Chưa thì học sinh vẫn được nhập và có nhắc xin đồng ý.", example: answerYes,
	},
	{
		field: fieldConsentMethod, title: "Hình thức đồng ý", width: 20, choices: []string{answerPaper, answerMessage},
		guide: "Bắt buộc khi đã có đồng ý. Chọn Giấy hoặc Tin nhắn.", example: answerMessage,
	},
	{
		field: fieldConsentDate, title: "Ngày đồng ý", width: 16,
		guide: "Bắt buộc khi đã có đồng ý. Ghi ngày/tháng/năm.", example: "20/12/2026",
	},
	{
		field: fieldEvidence, title: "Bằng chứng đồng ý", width: 30,
		guide: "Bắt buộc khi đã có đồng ý. Ghi nơi giữ bản giấy hoặc tin nhắn.", example: "Zalo của cô Lan",
	},
	{
		field: fieldBirthDate, title: "Ngày sinh", width: 16, aliases: []string{"ngay sinh hoc sinh"},
		guide: "Không bắt buộc. Ghi ngày/tháng/năm. Giúp phân biệt học sinh trùng tên.", example: "30/09/2015",
	},
	{
		field: fieldAddress, title: "Địa chỉ", width: 36,
		guide: "Không bắt buộc. Chỉ ghi khi cần để liên hệ.", example: "",
	},
	{
		field: fieldCode, title: "Mã học sinh", width: 16, aliases: []string{"ma hs", "ma so hoc sinh"},
		guide: "Không bắt buộc. Để trống thì hệ thống tự đặt mã.", example: "",
	},
}

var (
	headerMarks = regexp.MustCompile(`[*:()]`)
	headerNote  = regexp.MustCompile(`\([^)]*\)`)
	// "SĐT (học sinh)" is not the parent's number.
	headerPerson = regexp.MustCompile(`\([^)]*\b(hoc sinh|hs|con|em|be|phu huynh|ph|me|bo|ba|cha)\b[^)]*\)`)
)

func (l *importList) columnOf(header string) *importColumn {
	key := textinput.Key(header)
	if column := l.columnNamed(key); column != nil || headerPerson.MatchString(key) {
		return column
	}

	return l.columnNamed(headerNote.ReplaceAllString(key, " "))
}

func (l *importList) columnNamed(key string) *importColumn {
	return l.names[strings.Join(strings.Fields(headerMarks.ReplaceAllString(key, " ")), " ")]
}

func newImportList(list importList) *importList {
	list.names = map[string]*importColumn{}

	for i, column := range list.columns {
		list.names[textinput.Key(column.title)] = &list.columns[i]
		for _, alias := range column.aliases {
			list.names[alias] = &list.columns[i]
		}
	}

	return &list
}

// sheetRow is one filled row: its number in Excel and its text by field.
type sheetRow struct {
	number int
	cells  map[string]string
}

// read returns the rows of the sheet that has the template's columns.
func (l *importList) read(ctx context.Context, file io.Reader) (rows []sheetRow, err error) {
	// The file comes from outside, and a parser of this size may have gaps.
	defer func() {
		if recover() != nil {
			rows, err = nil, errUnreadableFile
		}
	}()

	ctx, cancel := context.WithTimeout(ctx, maxReading)
	defer cancel()

	book, err := excelize.OpenReader(file, excelize.Options{
		RawCellValue: true, UnzipSizeLimit: maxUnpacked, UnzipXMLSizeLimit: maxUnpacked,
	})
	if err != nil {
		return nil, errUnreadableFile
	}

	defer func() { _ = book.Close() }()

	dates1904 := false
	if props, err := book.GetWorkbookProps(); err == nil && props.Date1904 != nil {
		dates1904 = *props.Date1904
	}

	return l.find(ctx, book, dates1904)
}

// find returns the rows of the only sheet with such a list. Several such
// sheets, one per class for example, are refused: reading only the first would
// drop the others without anyone noticing.
func (l *importList) find(ctx context.Context, book *excelize.File, dates1904 bool) ([]sheetRow, error) {
	var (
		list    []sheetRow
		failure error = errMissingColumns.On(l.key)
		found   bool
	)

	sheets := book.GetSheetList()
	if len(sheets) > maxSheets {
		return nil, errSeveralSheets
	}

	for _, sheet := range sheets {
		rows, err := l.readRows(ctx, book, sheet, dates1904)

		refusal, refused := errors.AsType[*httpapi.Error](err)
		if refused && refusal.Code != errMissingColumns.Code {
			return nil, err
		}

		if refused && refusal.Field == l.key {
			continue // Not such a list.
		}

		if len(list) > 0 && len(rows) > 0 {
			return nil, errSeveralSheets
		}

		if len(rows) > 0 || !found {
			list, failure, found = rows, err, true
		}
	}

	return list, failure
}

// readRows returns the rows under the header, also if a column is missing.
func (l *importList) readRows(ctx context.Context, book *excelize.File, sheet string, dates1904 bool) ([]sheetRow, error) {
	cursor, err := book.Rows(sheet)
	if err != nil {
		return nil, errMissingColumns.On(l.key) // A chart sheet, for example.
	}

	defer func() { _ = cursor.Close() }()

	var (
		columns []*importColumn
		rows    []sheetRow
	)

	for number := 1; cursor.Next(); number++ {
		if number > maxScannedRows || ctx.Err() != nil {
			return nil, errTooManyRows
		}

		cells, err := cursor.Columns(excelize.Options{RawCellValue: true})
		if err != nil {
			return nil, errUnreadableFile
		}

		if columns == nil {
			if columns, err = l.findHeader(cells); err != nil {
				return nil, err
			}

			if columns == nil && number >= maxHeaderRow {
				break
			}

			continue
		}

		row := sheetRow{number: number, cells: readCells(cells, columns, dates1904)}
		if len(row.cells) == 0 {
			continue
		}

		if len(rows) == l.maxRows {
			return nil, errTooManyRows
		}

		restoreCode(book, sheet, row, columns)
		rows = append(rows, row)
	}

	if err := cursor.Error(); err != nil {
		return nil, errUnreadableFile
	}

	return rows, l.missingColumn(columns)
}

// restoreCode turns a code that is stored as a number into what Excel shows: 1
// with the format 000 is the code 001.
func restoreCode(book *excelize.File, sheet string, row sheetRow, columns []*importColumn) {
	if !digits.MatchString(row.cells[fieldCode]) {
		return
	}

	at := slices.IndexFunc(columns, func(c *importColumn) bool { return c != nil && c.field == fieldCode })

	cell, err := excelize.CoordinatesToCellName(at+1, row.number)
	if err != nil {
		return
	}

	shown, err := book.GetCellValue(sheet, cell, excelize.Options{RawCellValue: false})
	if err != nil || strings.TrimSpace(shown) == "" || strings.ContainsAny(shown, ",.+") {
		return // Shown as 1,000 or 1.2E+11, which nobody means as a code.
	}

	row.cells[fieldCode] = strings.TrimSpace(shown)
}

// readCells returns the filled cells that stand under a known column.
func readCells(cells []string, columns []*importColumn, dates1904 bool) map[string]string {
	filled := map[string]string{}

	for i, text := range cells {
		if text = strings.TrimSpace(text); text != "" && i < len(columns) && columns[i] != nil {
			filled[columns[i].field] = cellText(columns[i].field, cut(text), dates1904)
		}
	}

	return filled
}

// cut shortens text that no column accepts anyway, but leaves it too long to
// pass. Thousands of cells can point to one huge text, which would otherwise be
// repeated for each of them in the answer.
func cut(text string) string {
	if len(text) <= maxCell {
		return text
	}

	return strings.ToValidUTF8(text[:maxCell], "")
}

// findHeader returns the column of each cell, or nil if this is not the header.
// Two columns with one meaning are refused, because one of them would be lost.
func (l *importList) findHeader(cells []string) ([]*importColumn, error) {
	columns, seen, repeated := make([]*importColumn, len(cells)), map[string]bool{}, ""

	for i, cell := range cells[:min(len(cells), maxColumns)] {
		if len(cell) > maxTitle {
			continue
		}

		if column := l.columnOf(cell); column != nil {
			if seen[column.field] {
				repeated = column.field
			}

			columns[i], seen[column.field] = column, true
		}
	}

	// Lines above the table can hold some of the names: "Địa chỉ", "Điện thoại".
	if len(seen) < 2 || !seen[l.key] {
		return nil, nil
	}

	if repeated != "" {
		return nil, errRepeatedColumn.On(repeated)
	}

	return columns, nil
}

func (l *importList) missingColumn(columns []*importColumn) error {
	has := func(field string) bool {
		for _, column := range columns {
			if column != nil && column.field == field {
				return true
			}
		}

		return false
	}

	for _, column := range l.columns {
		if column.required && !has(column.field) {
			return errMissingColumns.On(column.field)
		}
	}

	if len(l.oneOf) > 0 && !slices.ContainsFunc(l.oneOf, has) {
		return errMissingColumns.On(l.oneOf[0])
	}

	return nil
}

var (
	digits      = regexp.MustCompile(`^[0-9]+$`)
	lostZero    = regexp.MustCompile(`^([1-9][0-9]{8}|2[0-9]{9})$`) // 10 digits for a landline
	longDecimal = regexp.MustCompile(`^[0-9]{1,4}\.[0-9]{12,20}$`)
	// How some programs write a number as long as a phone number.
	exponent = regexp.MustCompile(`^[1-9](\.[0-9]{1,12})?[Ee]\+?(8|9|1[0-2])$`)
	textDate = regexp.MustCompile(`^([0-9]{1,2})[/.-]([0-9]{1,2})[/.-]([0-9]{4})$`)
)

func isDate(field string) bool {
	return slices.Contains([]string{fieldBirthDate, fieldConsentDate, fieldFrom, fieldTo}, field)
}

// shownDecimal returns a number as Excel shows it, with 15 digits: the class 8.1
// can be stored as 8.0999999999999996.
func shownDecimal(text string) string {
	if longDecimal.MatchString(text) {
		if number, err := strconv.ParseFloat(text, 64); err == nil {
			return strconv.FormatFloat(number, 'g', 15, 64)
		}
	}

	return text
}

// cellText undoes what Excel does to what people type: dates become day
// counts, and phone numbers lose their first zero.
func cellText(field, text string, dates1904 bool) string {
	switch {
	case field == fieldPhone:
		if exponent.MatchString(text) {
			if number, err := strconv.ParseFloat(text, 64); err == nil {
				text = strconv.FormatFloat(number, 'f', 0, 64)
			}
		}

		if lostZero.MatchString(text) {
			text = "0" + text
		}
	case field == fieldName || field == fieldCourse:
		return shownDecimal(text)
	case isDate(field):
		if days, err := strconv.ParseFloat(text, 64); err == nil && days >= firstDay {
			if date, err := excelize.ExcelDateToTime(days, dates1904); err == nil {
				return date.Format(time.DateOnly)
			}
		}

		if parts := textDate.FindStringSubmatch(text); parts != nil {
			return fmt.Sprintf("%s-%02s-%02s", parts[3], parts[2], parts[1])
		}
	}

	return text
}

// choice compares without case. Accents count: "ba" is a father in the South,
// "bà" is a grandmother.
func choice(text string, options map[string]string) (string, bool) {
	value, ok := options[strings.ToLower(norm.NFC.String(strings.Join(strings.Fields(text), " ")))]

	return value, ok
}

var (
	relationChoices = map[string]string{
		"": relationOther, "mẹ": relationMother, "me": relationMother, "má": relationMother,
		"bố": relationFather, "bo": relationFather, "ba": relationFather, "cha": relationFather,
		"người giám hộ": relationGuardian, "giám hộ": relationGuardian, "nguoi giam ho": relationGuardian,
		"khác": relationOther, "khac": relationOther, "ông": relationOther, "bà": relationOther,
		"cô": relationOther, "dì": relationOther, "chú": relationOther, "bác": relationOther,
		"cậu": relationOther, "anh": relationOther, "chị": relationOther,
	}
	consentChoices = map[string]string{"có": answerYes, "co": answerYes, "chưa": answerNotYet, "chua": answerNotYet}
	methodChoices  = map[string]string{
		"giấy": methodPaper, "giay": methodPaper, "tin nhắn": methodMessage, "tin nhan": methodMessage, "zalo": methodMessage,
	}
)

// writeTemplate makes the file people fill in. It comes from the same columns as
// read, so what it offers is what read understands.
func (l *importList) writeTemplate(w io.Writer) error {
	book := excelize.NewFile()
	defer func() { _ = book.Close() }()

	if err := book.SetSheetName("Sheet1", l.sheet); err != nil {
		return fmt.Errorf("make template: %w", err)
	}

	if _, err := book.NewSheet(sheetGuide); err != nil {
		return fmt.Errorf("make template: %w", err)
	}

	header, headerErr := book.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"0F766E"}},
		Alignment: &excelize.Alignment{Vertical: "center", WrapText: true},
	})
	// Text, so that Excel keeps the zero of a phone number.
	plain, plainErr := book.NewStyle(&excelize.Style{NumFmt: 49})
	dateFormat := "dd/mm/yyyy"
	date, dateErr := book.NewStyle(&excelize.Style{CustomNumFmt: &dateFormat})
	wrapped, wrappedErr := book.NewStyle(&excelize.Style{Alignment: &excelize.Alignment{Vertical: "top", WrapText: true}})

	if err := errors.Join(headerErr, plainErr, dateErr, wrappedErr); err != nil {
		return fmt.Errorf("make template: %w", err)
	}

	errs := []error{
		book.SetSheetRow(sheetGuide, "A1", &[]string{"Cột", "Cách điền", "Ví dụ"}),
		book.SetCellStyle(sheetGuide, "A1", "C1", header),
		book.SetColWidth(sheetGuide, "A", "A", 26),
		book.SetColWidth(sheetGuide, "B", "B", 70),
		book.SetColWidth(sheetGuide, "C", "C", 24),
		book.SetPanes(l.sheet, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"}),
	}

	for i, column := range l.columns {
		letter, err := excelize.ColumnNumberToName(i + 1)
		errs = append(errs, err)

		title, style := column.title, plain
		if column.required {
			title += " *"
		}

		if isDate(column.field) {
			style = date
		}

		guideRow := strconv.Itoa(i + 2)
		errs = append(errs,
			book.SetCellStr(l.sheet, letter+"1", title),
			book.SetColStyle(l.sheet, letter, style),
			book.SetCellStyle(l.sheet, letter+"1", letter+"1", header),
			book.SetColWidth(l.sheet, letter, letter, column.width),
			book.SetSheetRow(sheetGuide, "A"+guideRow, &[]string{column.title, column.guide, column.example}),
			book.SetCellStyle(sheetGuide, "A"+guideRow, "C"+guideRow, wrapped))

		if column.choices != nil {
			list := excelize.NewDataValidation(true)
			list.SetSqref(fmt.Sprintf("%s2:%s%d", letter, letter, l.maxRows+1))
			errs = append(errs, list.SetDropList(column.choices), book.AddDataValidation(l.sheet, list))
		}
	}

	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("make template: %w", err)
	}

	return book.Write(w)
}
