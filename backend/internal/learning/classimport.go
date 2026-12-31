package learning

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/text/unicode/norm"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/platform/textinput"
)

const (
	maxImportClasses = 200

	sheetClasses = "Lớp"

	fieldAssistants = "assistants"
	fieldSchedule   = "schedule"
)

var (
	errInvalidSchedule = &httpapi.Error{Status: http.StatusBadRequest, Code: "invalid_schedule"}
	errRepeatedClass   = &httpapi.Error{Status: http.StatusBadRequest, Code: "repeated_class"}
)

var classList = newImportList(importList{sheet: sheetClasses, key: fieldName, columns: classColumns, maxRows: maxImportClasses})

var classColumns = []importColumn{
	{
		field: fieldName, title: "Tên lớp", required: true, width: 24,
		aliases: []string{"lop", "lop hoc", "ten lop hoc"},
		guide:   "Bắt buộc. Mỗi lớp một dòng, không trùng tên lớp đang mở.", example: "Toán 6A",
	},
	{
		field: fieldSubject, title: "Môn", required: true, width: 18, aliases: []string{"mon hoc", "ten mon"},
		guide: "Bắt buộc. Môn chưa có thì hệ thống tự tạo.", example: "Toán",
	},
	{
		field: fieldCourse, title: "Khóa", width: 22, aliases: []string{"khoa hoc", "ten khoa", "ten khoa hoc"},
		guide: "Không bắt buộc. Tên chương trình học. Để trống thì lấy theo tên môn.", example: "Toán 6 nâng cao",
	},
	{
		field: fieldTeachers, title: "Giáo viên", width: 26,
		aliases: []string{"giao vien chinh", "giao vien day", "gv", "day chinh", "nguoi day", "ten giao vien"},
		guide: "Không bắt buộc. Ghi đúng tên trong danh sách nhân viên. Nhiều người thì cách nhau bằng dấu phẩy. " +
			"Người chưa có trong danh sách thì lớp vẫn được tạo và để trống người dạy.", example: "Nguyễn Thị Lan",
	},
	{
		field: fieldAssistants, title: "Trợ giảng", width: 22, aliases: []string{"giao vien tro giang", "tg"},
		guide: "Không bắt buộc. Cách ghi giống cột Giáo viên.", example: "",
	},
	{
		field: fieldSchedule, title: "Lịch học", width: 36,
		aliases: []string{"lich", "lich hoc hang tuan", "lich hang tuan", "thoi khoa bieu", "tkb"},
		guide: "Không bắt buộc. Ghi thứ rồi giờ bắt đầu và giờ kết thúc, theo giờ 24. " +
			"Các buổi khác giờ thì cách nhau bằng dấu chấm phẩy.", example: "T2, T4 18:00-19:30; T7 8:00-9:30",
	},
	{
		field: fieldFrom, title: "Học từ ngày", width: 16,
		aliases: []string{"ngay bat dau", "bat dau", "tu ngay", "ngay khai giang", "khai giang", "ngay mo lop"},
		guide: "Bắt buộc khi có lịch học. Ghi ngày/tháng/năm. Lớp đã mở từ trước thì ghi ngày cũ, " +
			"để lịch có đủ các buổi của tháng. Lớp mở hơn một năm thì ghi một ngày trong vòng một năm nay.", example: "05/01/2027",
	},
	{
		field: fieldTo, title: "Đến ngày", width: 16, aliases: []string{"ngay ket thuc", "ket thuc", "ngay be giang"},
		guide: "Không bắt buộc. Để trống nếu lớp học liên tục.", example: "",
	},
}

type importedTeacher struct {
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
}

type classRow struct {
	Row      int               `json:"row"`
	Status   string            `json:"status"`
	Name     string            `json:"name"`
	Subject  string            `json:"subject"`
	Course   string            `json:"course"`
	Teachers []importedTeacher `json:"teachers"`
	// UnknownTeachers are names in the file that match nobody, or several people.
	UnknownTeachers []string `json:"unknown_teachers"`
	// Schedule is the text of the cell, and Slots what it means.
	Schedule string      `json:"schedule"`
	Slots    []slot      `json:"slots"`
	From     string      `json:"from"`
	To       string      `json:"to"`
	Errors   []cellError `json:"errors"`

	names map[string][]string // of teachers, by role
	draft classCreation
	plan  schedulePlan
}

func (r *classRow) refuse(column string, err error) {
	if refusal, ok := errors.AsType[*httpapi.Error](err); ok {
		r.Errors = append(r.Errors, cellError{Column: column, Code: refusal.Code})
		r.Status = rowError
	}
}

func (s *Service) handleClassImportTemplate(w http.ResponseWriter, _ *http.Request) error {
	return sendTemplate(w, classList, "mau-nhap-lop.xlsx")
}

func (s *Service) readClassRows(w http.ResponseWriter, r *http.Request) ([]classRow, error) {
	_, sheet, err := s.readList(w, r, identity.ClassManage, classList)
	if err != nil {
		return nil, err
	}

	rows, seen := make([]classRow, 0, len(sheet)), map[string]bool{}

	for _, row := range sheet {
		checked := s.checkClassRow(row)

		// Often one row per lesson. Which of them is the class is not ours to guess.
		if name := strings.ToLower(checked.Name); name != "" {
			if seen[name] {
				checked.refuse(fieldName, errRepeatedClass)
			}

			seen[name] = true
		}

		rows = append(rows, checked)
	}

	return rows, nil
}

// checkClassRow checks what a row says by itself, and collects every error in it.
func (s *Service) checkClassRow(row sheetRow) classRow {
	cells := row.cells
	checked := classRow{
		Row: row.number, Status: rowReady, Name: cells[fieldName], Subject: cells[fieldSubject], Course: cells[fieldCourse],
		Teachers: []importedTeacher{}, UnknownTeachers: []string{}, Schedule: cells[fieldSchedule], Slots: []slot{},
		From: cells[fieldFrom], To: cells[fieldTo], Errors: []cellError{},
		names: map[string][]string{mainTeacher: splitNames(cells[fieldTeachers]), assistantTeacher: splitNames(cells[fieldAssistants])},
	}

	clean := func(field string, text *string) {
		if cleaned, err := textinput.Name(field, *text); err != nil {
			checked.refuse(field, err)
		} else {
			*text = cleaned
		}
	}

	clean(fieldName, &checked.Name)
	clean(fieldSubject, &checked.Subject)

	if checked.Course == "" {
		checked.Course = checked.Subject
	} else {
		clean(fieldCourse, &checked.Course)
	}

	if len(checked.names[mainTeacher])+len(checked.names[assistantTeacher]) > maxTeachers {
		checked.refuse(fieldTeachers, httpapi.ErrInvalidRequest)
	}

	if checked.Schedule != "" {
		s.checkRowSchedule(&checked)
	}

	checked.draft = classCreation{Name: checked.Name, Subject: checked.Subject, Course: checked.Course}

	return checked
}

func (s *Service) checkRowSchedule(row *classRow) {
	slots, err := readSchedule(row.Schedule)
	if err != nil {
		row.refuse(fieldSchedule, err)
	} else {
		row.Slots = slots
	}

	if row.From == "" {
		row.refuse(fieldFrom, httpapi.ErrRequired)

		return
	}

	plan, err := s.cleanSchedule(scheduleInput{From: row.From, To: row.To, Slots: row.Slots})
	if refusal, ok := errors.AsType[*httpapi.Error](err); ok {
		row.refuse(refusal.Field, refusal)
	}

	row.plan = plan
}

var nameBreaks = regexp.MustCompile(`[,;/&+\r\n]|\s[vV]à\s`)

func splitNames(cell string) []string {
	names := []string{}

	for _, name := range nameBreaks.Split(norm.NFC.String(cell), -1) {
		if name = strings.Join(strings.Fields(name), " "); name != "" {
			names = append(names, name)
		}
	}

	return names
}

// titles are how people address a teacher. Cô Minh is not thầy Minh.
var titles = map[string]string{"cô": "f", "co": "f", "ms": "f", "mrs": "f", "thầy": "m", "thay": "m", "mr": "m", "gv": ""}

// splitTitle returns whom a title is for, if name has one, and the rest of name.
func splitTitle(name string) (title, rest string) {
	first, rest, found := strings.Cut(name, " ")
	if title, known := titles[strings.TrimSuffix(first, ".")]; found && known {
		return title, rest
	}

	return "", name
}

// The ways in which two names, in lower case, can be the same person, from the
// surest on.
var sameTeacher = []func(a, b string) bool{
	func(a, b string) bool { return a == b },
	sameUnaccented,
	besidesTitle(func(a, b string) bool { return a == b }),
	besidesTitle(sameUnaccented),
}

// besidesTitle compares names without their titles, which must not disagree.
func besidesTitle(same func(a, b string) bool) func(a, b string) bool {
	return func(a, b string) bool {
		titleA, restA := splitTitle(a)
		titleB, restB := splitTitle(b)

		return (titleA == titleB || titleA == "" || titleB == "") && same(restA, restB)
	}
}

// sameUnaccented reports whether the names differ only because one of them was
// typed without accents: Hà is not Hạ.
func sameUnaccented(a, b string) bool {
	plainA, plainB := textinput.Key(a), textinput.Key(b)

	return plainA == plainB && (a == plainA || b == plainB)
}

// findColleague returns whom name means, or nil if that is nobody or not clear.
func findColleague(colleagues []identity.Colleague, name string) *identity.Colleague {
	name = strings.ToLower(name)

	for _, same := range sameTeacher {
		var found []*identity.Colleague

		for i := range colleagues {
			if colleagues[i].Active && same(strings.ToLower(norm.NFC.String(colleagues[i].DisplayName)), name) {
				found = append(found, &colleagues[i])
			}
		}

		if len(found) > 1 {
			return nil
		}

		if len(found) == 1 {
			return found[0]
		}
	}

	return nil
}

func (r *classRow) assign(colleague identity.Colleague, role string) {
	if slices.ContainsFunc(r.draft.Teachers, func(t teacherInput) bool { return t.MembershipID == colleague.MembershipID }) {
		return
	}

	r.draft.Teachers = append(r.draft.Teachers, teacherInput{MembershipID: colleague.MembershipID, Role: role})
	r.Teachers = append(r.Teachers, importedTeacher{DisplayName: colleague.DisplayName, Role: role})
}

// compareClasses finds the teachers of each row, and marks the rows whose class
// is already there.
func compareClasses(ctx context.Context, tx pgx.Tx, member identity.Member, rows []classRow) error {
	colleagues, err := identity.Colleagues(ctx, tx, member.OrganizationID)
	if err != nil {
		return err
	}

	alone, err := identity.WorksAlone(ctx, tx, member.OrganizationID)
	if err != nil {
		return err
	}

	taken, err := takenNames(ctx, tx, member.OrganizationID, rows)
	if err != nil {
		return err
	}

	self := slices.IndexFunc(colleagues, func(c identity.Colleague) bool { return c.MembershipID == member.ID })

	for i := range rows {
		row := &rows[i]
		if row.Status == rowReady && taken[row.Name] {
			row.Status = rowDuplicate
		}

		// As in the form for a new class, which does not ask them who teaches.
		if alone && self >= 0 {
			row.assign(colleagues[self], mainTeacher)

			continue
		}

		for _, role := range []string{mainTeacher, assistantTeacher} {
			for _, name := range row.names[role] {
				if found := findColleague(colleagues, name); found != nil {
					row.assign(*found, role)
				} else {
					row.UnknownTeachers = append(row.UnknownTeachers, name)
				}
			}
		}
	}

	return nil
}

// takenNames returns which names of rows an active class has.
func takenNames(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, rows []classRow) (map[string]bool, error) {
	names := make([]string, 0, len(rows))

	for _, row := range rows {
		if row.Status == rowReady {
			names = append(names, row.Name)
		}
	}

	found, err := tx.Query(ctx, `
		SELECT n FROM unnest($2::text[]) n WHERE EXISTS (SELECT FROM learning.classes
			WHERE organization_id = $1 AND status = 'ACTIVE' AND lower(name) = lower(n))`, orgID, names)
	if err != nil {
		return nil, fmt.Errorf("find class names: %w", err)
	}

	existing, err := pgx.CollectRows(found, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("find class names: %w", err)
	}

	taken := make(map[string]bool, len(existing))
	for _, name := range existing {
		taken[name] = true
	}

	return taken, nil
}

func (s *Service) handlePreviewClassImport(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.readClassRows(w, r)
	if err != nil {
		return err
	}

	if err := s.inOrg(r, identity.ClassManage, func(tx pgx.Tx, member identity.Member) error {
		if err := s.Plans.CheckGrowth(r.Context(), tx, member.OrganizationID); err != nil {
			return err
		}

		return compareClasses(r.Context(), tx, member, rows)
	}); err != nil {
		return err
	}

	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"rows": rows})

	return nil
}

func (s *Service) handleImportClasses(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.readClassRows(w, r)
	if err != nil {
		return err
	}

	var result importResult

	if err := s.inOrg(r, identity.ClassManage, func(tx pgx.Tx, member identity.Member) error {
		if err := s.Plans.CheckGrowth(r.Context(), tx, member.OrganizationID); err != nil {
			return err
		}

		result, err = s.importClasses(r.Context(), tx, member, rows)

		return err
	}); err != nil {
		return err
	}

	httpapi.WriteJSON(w, http.StatusCreated, result)

	return nil
}

// importClasses adds the classes that are ready. Unlike with students, the same
// file can come again, say once its teachers have joined: the names of the
// classes keep them from being added twice.
func (s *Service) importClasses(ctx context.Context, tx pgx.Tx, member identity.Member, rows []classRow) (importResult, error) {
	var result importResult

	if err := lockTeaching(ctx, tx, member.OrganizationID); err != nil {
		return result, err
	}

	if err := compareClasses(ctx, tx, member, rows); err != nil {
		return result, err
	}

	for _, row := range rows {
		switch row.Status {
		case rowError:
			result.ErrorsSkipped++
		case rowDuplicate:
			result.DuplicatesSkipped++
		default:
			if _, err := createClass(ctx, tx, member, row.draft, row.plan, s.today()); err != nil {
				return result, err
			}

			result.Added++
		}
	}

	if result.Added == 0 {
		return result, errNothingToImport
	}

	return result, nil
}
