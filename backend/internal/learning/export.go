package learning

import (
	"context"
	"fmt"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/platform/audit"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/platform/spreadsheet"
)

const exportsPerHour = 10

// Which files a sheet is in.
const (
	both     = iota
	allOnly  // about no student in particular
	soleOnly // not in the file of everything
)

var (
	consentAnswers = map[string]string{
		"PENDING": "Chưa có đồng ý", "GRANTED": "Đã đồng ý", "DECLINED": "Không đồng ý", "WITHDRAWN": "Đã rút đồng ý",
	}
	relationTitles = map[string]string{"MOTHER": "Mẹ", "FATHER": "Bố", "GUARDIAN": "Người giám hộ", "OTHER": "Khác"}
)

// handleExport sends everything about students and classes. Only the owner may
// take all of it away at once, also after the plan ended.
func (s *Service) handleExport(w http.ResponseWriter, r *http.Request) error {
	return spreadsheet.Serve(w, "hoc-sinh-va-lop.xlsx", func(book *spreadsheet.Book) error {
		return s.inOrg(r, identity.OrganizationManage, func(tx pgx.Tx, member identity.Member) error {
			if !s.exports.Allow(member.UserID.String()) {
				return httpapi.ErrTooManyAttempts
			}

			if err := export(r.Context(), tx, book, member.OrganizationID, nil); err != nil {
				return err
			}

			return audit.Record(r.Context(), tx, audit.Entry{
				Action: "learning.export", EntityType: "organization", EntityID: member.OrganizationID,
			})
		})
	})
}

// handleExportStudent sends everything about one student, for a parent who asks
// for it. The owner reads it before sending it on: it has notes of the staff.
func (s *Service) handleExportStudent(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "studentId")
	if err != nil {
		return err
	}

	return spreadsheet.Serve(w, "ho-so-hoc-sinh.xlsx", func(book *spreadsheet.Book) error {
		return s.inOrg(r, identity.OrganizationManage, func(tx pgx.Tx, member identity.Member) error {
			found, err := readStudent(r.Context(), tx, member, id)
			if err != nil {
				return err
			}

			if found.Erased {
				return errErased
			}

			if !s.exports.Allow(member.UserID.String()) {
				return httpapi.ErrTooManyAttempts
			}

			if err := export(r.Context(), tx, book, member.OrganizationID, &id); err != nil {
				return err
			}

			if s.Billing != nil {
				if err := s.Billing.ExportStudent(r.Context(), tx, book, member.OrganizationID, id); err != nil {
					return err
				}
			}

			return audit.Record(r.Context(), tx, audit.Entry{Action: "student.export", EntityType: entityStudent, EntityID: id})
		})
	})
}

// export adds everything about students and classes to book, or only what is
// about one student.
func export(ctx context.Context, tx pgx.Tx, book *spreadsheet.Book, orgID uuid.UUID, only *uuid.UUID) error {
	const (
		student = `JOIN learning.students v ON v.organization_id = e.organization_id AND v.id = e.student_id`
		date    = `(s.starts_at AT TIME ZONE 'Asia/Ho_Chi_Minh')::date, to_char(s.starts_at AT TIME ZONE 'Asia/Ho_Chi_Minh', 'HH24:MI')`
	)

	code := spreadsheet.Column{Title: "Mã học sinh", Width: 14}
	name := spreadsheet.Column{Title: "Học sinh", Width: 28}
	class := spreadsheet.Column{Title: "Lớp", Width: 24}

	for _, one := range []struct {
		sheet spreadsheet.Sheet
		in    int
		sql   string // $2 is the only student, or NULL
	}{
		{spreadsheet.Sheet{Name: sheetStudents, Columns: []spreadsheet.Column{
			code,
			{Title: "Họ và tên", Width: 28},
			{Title: "Ngày sinh", Width: 12},
			{Title: "Địa chỉ", Width: 36},
			{Title: "Đồng ý của phụ huynh", Width: 22, Names: consentAnswers},
			{Title: "Ngày tạo hồ sơ", Width: 16},
			{Title: "Ngừng học từ", Width: 14},
		}}, both, `SELECT v.code, v.full_name, v.birth_date, v.address, ` + consentOf("v") + `,
				(v.created_at AT TIME ZONE 'Asia/Ho_Chi_Minh')::date, (v.archived_at AT TIME ZONE 'Asia/Ho_Chi_Minh')::date
			FROM learning.students v WHERE v.organization_id = $1 AND ($2::uuid IS NULL OR v.id = $2) ORDER BY v.code, v.id`},
		{spreadsheet.Sheet{Name: "Phụ huynh", Columns: []spreadsheet.Column{
			code, name,
			{Title: "Phụ huynh", Width: 28},
			{Title: "Quan hệ", Width: 16, Names: relationTitles},
			{Title: "Số điện thoại", Width: 16},
			{Title: "Email", Width: 28},
		}}, both, `SELECT v.code, v.full_name, g.full_name, e.relation, g.phone, g.email
			FROM learning.guardian_links e ` + student + `
			JOIN learning.guardians g ON g.organization_id = e.organization_id AND g.id = e.guardian_id
			WHERE e.organization_id = $1 AND ($2::uuid IS NULL OR v.id = $2) ORDER BY v.code, e.id`},
		{spreadsheet.Sheet{Name: "Đồng ý", Columns: []spreadsheet.Column{
			{Title: "Ngày trả lời", Width: 14},
			{Title: "Người trả lời", Width: 28},
			{Title: "Quan hệ", Width: 16, Names: relationTitles},
			{Title: "Câu trả lời", Width: 18, Names: consentAnswers},
			{Title: "Trả lời qua", Width: 20, Names: map[string]string{
				"PAPER": "Bản giấy", "MESSAGE": "Tin nhắn", "ACCOUNT": "Tài khoản phụ huynh",
			}},
			{Title: "Bằng chứng ở đâu", Width: 40},
			{Title: "Mẫu số", Width: 10},
		}}, soleOnly, `SELECT (e.decided_at AT TIME ZONE 'Asia/Ho_Chi_Minh')::date, e.guardian_name, e.relation, e.decision, e.method,
				e.evidence_note, f.version
			FROM learning.consent_records e
			JOIN learning.consent_forms f ON f.organization_id = e.organization_id AND f.id = e.form_id
			WHERE e.organization_id = $1 AND e.student_id = $2 ORDER BY e.decided_at, e.id`},
		{spreadsheet.Sheet{Name: class.Title, Columns: []spreadsheet.Column{
			class,
			{Title: "Môn", Width: 16},
			{Title: "Khóa", Width: 24},
			{Title: "Tình trạng", Width: 16, Names: map[string]string{"ACTIVE": "Đang mở", "ENDED": "Đã kết thúc"}},
		}}, allOnly, `SELECT k.name, b.name, c.name, k.status FROM learning.classes k
			JOIN learning.courses c ON c.organization_id = k.organization_id AND c.id = k.course_id
			JOIN learning.subjects b ON b.organization_id = c.organization_id AND b.id = c.subject_id
			WHERE k.organization_id = $1 ORDER BY lower(k.name), k.id`},
		{spreadsheet.Sheet{Name: "Ghi danh", Columns: []spreadsheet.Column{
			code, name, class,
			{Title: "Tình trạng", Width: 16, Names: map[string]string{
				"PENDING": "Chờ duyệt", "ACTIVE": "Đang học", "REJECTED": "Không duyệt",
				"SUSPENDED": "Tạm nghỉ", "COMPLETED": "Học xong", "WITHDRAWN": "Đã nghỉ",
			}},
			{Title: "Từ ngày", Width: 12},
			{Title: "Đến ngày", Width: 12},
			{Title: "Giảm %", Width: 10},
			{Title: "Giảm tiền (đ)", Width: 14},
			{Title: "Lý do giảm", Width: 28},
		}}, both, `SELECT v.code, v.full_name, k.name, e.status, e.starts_on, e.ends_on, e.discount_percent, e.discount_amount, e.discount_reason
			FROM learning.enrollments e ` + student + `
			JOIN learning.classes k ON k.organization_id = e.organization_id AND k.id = e.class_id
			WHERE e.organization_id = $1 AND ($2::uuid IS NULL OR v.id = $2) ORDER BY v.code, e.starts_on, e.id`},
		{spreadsheet.Sheet{Name: "Buổi học", Columns: []spreadsheet.Column{
			{Title: "Ngày", Width: 12},
			{Title: "Giờ", Width: 8},
			class,
			{Title: "Số phút", Width: 10},
			{Title: "Đã hủy vì", Width: 36},
		}}, allOnly, `SELECT ` + date + `, k.name, (extract(epoch FROM s.ends_at - s.starts_at) / 60)::int,
				CASE WHEN s.status = 'CANCELLED' THEN s.cancel_reason END
			FROM learning.class_sessions s
			JOIN learning.classes k ON k.organization_id = s.organization_id AND k.id = s.class_id
			WHERE s.organization_id = $1 AND NOT s.retired ORDER BY s.starts_at, s.id`},
		{spreadsheet.Sheet{Name: "Điểm danh", Columns: []spreadsheet.Column{
			{Title: "Ngày", Width: 12},
			{Title: "Giờ", Width: 8},
			class,
			code, name,
			{Title: "Điểm danh", Width: 14, Names: map[string]string{
				"PRESENT": "Có mặt", "LATE": "Đi muộn", "ABSENT": "Vắng", "EXCUSED": "Có phép",
			}},
			{Title: "Học bù cho buổi ngày", Width: 20},
		}}, both, `SELECT ` + date + `, k.name, v.code, v.full_name, e.status, (m.starts_at AT TIME ZONE 'Asia/Ho_Chi_Minh')::date
			FROM learning.attendance_records e ` + student + `
			JOIN learning.class_sessions s ON s.organization_id = e.organization_id AND s.id = e.session_id
			JOIN learning.classes k ON k.organization_id = s.organization_id AND k.id = s.class_id
			LEFT JOIN learning.class_sessions m ON m.organization_id = e.organization_id AND m.id = e.makeup_for_session_id
			WHERE e.organization_id = $1 AND ($2::uuid IS NULL OR v.id = $2) AND e.status <> 'NOT_MARKED' ORDER BY s.starts_at, s.id, v.code, e.id`},
	} {
		if (one.in == allOnly && only != nil) || (one.in == soleOnly && only == nil) {
			continue
		}

		args := []any{orgID}
		if one.in != allOnly {
			args = append(args, only)
		}

		if err := book.Add(ctx, tx, one.sheet, one.sql, args...); err != nil {
			return err
		}
	}

	return nil
}

// EnrollmentName tells who an enrollment is of and in which class.
type EnrollmentName struct{ StudentCode, StudentName, ClassName string }

// EnrollmentNames returns the names of every enrollment there ever was, by ID,
// or only those of one student.
func EnrollmentNames(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, only *uuid.UUID) (map[uuid.UUID]EnrollmentName, error) {
	rows, err := tx.Query(ctx, `
		SELECT e.id, v.code, v.full_name, k.name FROM learning.enrollments e
		JOIN learning.students v ON v.organization_id = e.organization_id AND v.id = e.student_id
		JOIN learning.classes k ON k.organization_id = e.organization_id AND k.id = e.class_id
		WHERE e.organization_id = $1 AND ($2::uuid IS NULL OR e.student_id = $2)`, orgID, only)
	if err != nil {
		return nil, fmt.Errorf("read enrollment names: %w", err)
	}

	names := map[uuid.UUID]EnrollmentName{}

	var (
		id  uuid.UUID
		one EnrollmentName
	)

	if _, err := pgx.ForEachRow(rows, []any{&id, &one.StudentCode, &one.StudentName, &one.ClassName}, func() error {
		names[id] = one

		return nil
	}); err != nil {
		return nil, fmt.Errorf("read enrollment names: %w", err)
	}

	return names, nil
}
