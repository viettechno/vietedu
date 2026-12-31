package finance

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/viettechno/vietedu/backend/internal/identity"
	"github.com/viettechno/vietedu/backend/internal/learning"
	"github.com/viettechno/vietedu/backend/internal/platform/audit"
	"github.com/viettechno/vietedu/backend/internal/platform/httpapi"
	"github.com/viettechno/vietedu/backend/internal/platform/spreadsheet"
)

const exportsPerHour = 10

var methodTitles = map[string]string{"BANK_TRANSFER": "Chuyển khoản", "CASH": "Tiền mặt"}

// handleExport sends everything about tuition and money. Only the owner may
// take all of it away at once, also after the plan ended.
func (s *Service) handleExport(w http.ResponseWriter, r *http.Request) error {
	orgID, err := pathID(r, "organizationId")
	if err != nil {
		return err
	}

	ctx, userID := r.Context(), identity.CurrentUser(r.Context()).ID

	return spreadsheet.Serve(w, "hoc-phi.xlsx", func(book *spreadsheet.Book) error {
		return s.DB.InOrg(ctx, orgID, userID, func(tx pgx.Tx) error {
			if _, err := identity.Authorize(ctx, tx, orgID, userID, identity.OrganizationManage); err != nil {
				return err
			}

			if !s.exports.Allow(userID.String()) {
				return httpapi.ErrTooManyAttempts
			}

			if err := export(ctx, tx, book, orgID, nil); err != nil {
				return err
			}

			return audit.Record(ctx, tx, audit.Entry{Action: "finance.export", EntityType: "organization", EntityID: orgID})
		})
	})
}

// ExportStudent is part of learning.Billing.
func (s *Service) ExportStudent(ctx context.Context, tx pgx.Tx, book *spreadsheet.Book, orgID, studentID uuid.UUID) error {
	return export(ctx, tx, book, orgID, &studentID)
}

// export adds everything about tuition and money to book, or only what is about
// one student.
func export(ctx context.Context, tx pgx.Tx, book *spreadsheet.Book, orgID uuid.UUID, only *uuid.UUID) error {
	codes, names, err := exportedStudents(ctx, tx, orgID)
	if err != nil {
		return err
	}

	enrollments, err := learning.EnrollmentNames(ctx, tx, orgID, only)
	if err != nil {
		return err
	}

	classes := make(map[string]string, len(enrollments))
	for id, one := range enrollments {
		codes[id.String()], names[id.String()], classes[id.String()] = one.StudentCode, one.StudentName, one.ClassName
	}

	students, enrolled := whom(only, enrollments)

	// Names belong to another module, so the queries return the ID of the student
	// or of the enrollment in place of each.
	code := spreadsheet.Column{Title: "Mã học sinh", Width: 14, Names: codes}
	name := spreadsheet.Column{Title: "Học sinh", Width: 28, Names: names}
	class := spreadsheet.Column{Title: "Lớp", Width: 24, Names: classes}
	method := spreadsheet.Column{Title: "Hình thức", Width: 14, Names: methodTitles}

	for _, one := range []struct {
		sheet spreadsheet.Sheet
		whom  []uuid.UUID // $2
		sql   string
	}{
		{spreadsheet.Sheet{Name: "Công nợ", Columns: []spreadsheet.Column{
			code, name, {Title: "Còn nợ (đ)", Width: 14}, {Title: "Số dư của em (đ)", Width: 18},
		}}, students, `SELECT student_id::text AS code, student_id::text AS name, sum(owed)::bigint, sum(credit)::bigint
			FROM (
				SELECT student_id, balance AS owed, 0 AS credit FROM finance.receivables
				WHERE organization_id = $1 AND status IN ('OPEN', 'PARTIALLY_PAID') AND ($2::uuid[] IS NULL OR student_id = ANY ($2))
				UNION ALL
				SELECT student_id, 0, delta FROM finance.student_credit_entries
				WHERE organization_id = $1 AND ($2::uuid[] IS NULL OR student_id = ANY ($2))) b
			GROUP BY student_id HAVING sum(owed) <> 0 OR sum(credit) <> 0 ORDER BY 3 DESC, student_id`},
		{spreadsheet.Sheet{Name: "Học phí", Columns: []spreadsheet.Column{
			code, name, class,
			{Title: "Loại", Width: 20, Names: map[string]string{
				"MONTHLY": "Theo tháng", "PACKAGE": "Gói buổi trả trước", "COURSE": "Theo khóa", "OPENING": "Nợ cũ", "OTHER": "Khác",
			}},
			{Title: "Tháng", Width: 10},
			{Title: "Ban đầu (đ)", Width: 14},
			{Title: "Điều chỉnh (đ)", Width: 14},
			{Title: "Đã đóng (đ)", Width: 14},
			{Title: "Còn nợ (đ)", Width: 14},
			{Title: "Hạn đóng", Width: 12},
			{Title: "Tình trạng", Width: 16, Names: map[string]string{
				"OPEN": "Chưa đóng", "PARTIALLY_PAID": "Đóng một phần", "PAID": "Đã đóng đủ", "CANCELLED": "Đã hủy",
			}},
		}}, students, `SELECT c.student_id::text AS code, c.student_id::text AS name, c.enrollment_id::text, c.kind, to_char(p.month, 'MM/YYYY'),
				c.original_amount, c.adjusted_amount, c.paid_amount, CASE c.status WHEN 'CANCELLED' THEN 0 ELSE c.balance END, c.due_on, c.status
			FROM finance.receivables c
			LEFT JOIN finance.billing_periods p ON p.organization_id = c.organization_id AND p.id = c.period_id
			WHERE c.organization_id = $1 AND c.status <> 'DRAFT' AND ($2::uuid[] IS NULL OR c.student_id = ANY ($2)) ORDER BY c.created_at, c.id`},
		{spreadsheet.Sheet{Name: "Điều chỉnh", Columns: []spreadsheet.Column{
			{Title: "Ngày", Width: 12}, code, name, class, {Title: "Tăng hoặc giảm (đ)", Width: 18}, {Title: "Lý do", Width: 40},
		}}, students, `SELECT (a.created_at AT TIME ZONE 'Asia/Ho_Chi_Minh')::date, c.student_id::text AS code, c.student_id::text AS name, c.enrollment_id::text,
				a.amount, a.reason
			FROM finance.adjustments a
			JOIN finance.receivables c ON c.organization_id = a.organization_id AND c.id = a.receivable_id
			WHERE a.organization_id = $1 AND ($2::uuid[] IS NULL OR c.student_id = ANY ($2)) ORDER BY a.created_at, a.id`},
		{spreadsheet.Sheet{Name: "Gói buổi", Columns: []spreadsheet.Column{
			code, name, class,
			{Title: "Gói thứ", Width: 10},
			{Title: "Số buổi", Width: 10},
			{Title: "Đơn giá (đ)", Width: 14},
			{Title: "Còn lại", Width: 10},
			{Title: "Hết hạn", Width: 12},
		}}, enrolled, `SELECT g.enrollment_id::text AS code, g.enrollment_id::text AS name, g.enrollment_id::text AS class, g.seq, g.sessions, g.unit_price,
				(SELECT coalesce(sum(l.delta), 0)::bigint FROM finance.session_ledger_entries l
					WHERE l.organization_id = g.organization_id AND l.package_id = g.id), g.expires_on
			FROM finance.session_packages g WHERE g.organization_id = $1 AND ($2::uuid[] IS NULL OR g.enrollment_id = ANY ($2)) ORDER BY g.enrollment_id, g.seq`},
		// Sessions had beyond every package, and those kept for a student who left a course.
		{spreadsheet.Sheet{Name: "Buổi nợ và bảo lưu", Columns: []spreadsheet.Column{
			code, name, class, {Title: "Học vượt gói (buổi)", Width: 20}, {Title: "Đang bảo lưu (buổi)", Width: 20},
		}}, enrolled, `SELECT enrollment_id::text AS code, enrollment_id::text AS name, enrollment_id::text AS class, sum(over)::bigint, sum(reserved)::bigint
			FROM (
				SELECT enrollment_id, -delta AS over, 0 AS reserved FROM finance.session_ledger_entries
				WHERE organization_id = $1 AND package_id IS NULL AND ($2::uuid[] IS NULL OR enrollment_id = ANY ($2))
				UNION ALL
				SELECT enrollment_id, 0, delta FROM finance.course_reserve_entries
				WHERE organization_id = $1 AND ($2::uuid[] IS NULL OR enrollment_id = ANY ($2))) b
			GROUP BY enrollment_id HAVING sum(over) <> 0 OR sum(reserved) <> 0 ORDER BY enrollment_id`},
		{spreadsheet.Sheet{Name: "Số dư", Columns: []spreadsheet.Column{
			{Title: "Ngày", Width: 12},
			code, name,
			{Title: "Tăng hoặc giảm (đ)", Width: 18},
			{Title: "Nội dung", Width: 26, Names: map[string]string{
				"OPENING": "Số dư cũ", "OVERPAYMENT": "Đóng dư", "PACKAGE_LEFTOVER": "Buổi chưa học", "ADJUSTMENT": "Giảm khoản đã đóng",
				"APPLIED": "Trừ vào học phí", "REFUND": "Hoàn tiền", "REVERSE": "Hủy dòng trước",
			}},
			{Title: "Lý do", Width: 40},
		}}, students, `SELECT (created_at AT TIME ZONE 'Asia/Ho_Chi_Minh')::date, student_id::text AS code, student_id::text AS name, delta, kind, reason
			FROM finance.student_credit_entries WHERE organization_id = $1 AND ($2::uuid[] IS NULL OR student_id = ANY ($2))
			ORDER BY created_at, id`},
		{spreadsheet.Sheet{Name: "Tiền đã nhận", Columns: []spreadsheet.Column{
			{Title: "Ngày nhận", Width: 12},
			code, name,
			{Title: "Số tiền (đ)", Width: 14},
			method,
			{Title: "Tình trạng", Width: 18, Names: map[string]string{
				"PENDING": "Chờ xác nhận", "CONFIRMED": "Đã xác nhận", "REJECTED": "Đã bỏ", "REVERSED": "Đã hủy xác nhận",
			}},
			{Title: "Mã phiếu", Width: 14},
			{Title: "Lý do bỏ hoặc hủy", Width: 36},
		}}, students, `SELECT m.received_on, m.student_id::text AS code, m.student_id::text AS name, m.amount, m.method, m.status, t.ref_code, m.closed_reason
			FROM finance.payments m
			LEFT JOIN finance.tuition_statements t ON t.organization_id = m.organization_id AND t.id = m.statement_id
			WHERE m.organization_id = $1 AND ($2::uuid[] IS NULL OR m.student_id = ANY ($2)) ORDER BY m.received_on, m.id`},
		{spreadsheet.Sheet{Name: "Hoàn tiền", Columns: []spreadsheet.Column{
			{Title: "Ngày hoàn", Width: 12}, code, name, {Title: "Số tiền (đ), âm là hủy", Width: 22}, method, {Title: "Lý do", Width: 40},
		}}, students, `SELECT refunded_on, student_id::text AS code, student_id::text AS name, amount, method, reason
			FROM finance.refunds WHERE organization_id = $1 AND ($2::uuid[] IS NULL OR student_id = ANY ($2)) ORDER BY created_at, id`},
	} {
		if err := book.Add(ctx, tx, one.sheet, one.sql, orgID, one.whom); err != nil {
			return err
		}
	}

	return nil
}

// whom returns the IDs that the lines are about, or nil for all of them.
func whom(only *uuid.UUID, enrollments map[uuid.UUID]learning.EnrollmentName) (students, enrolled []uuid.UUID) {
	if only == nil {
		return nil, nil
	}

	return []uuid.UUID{*only}, slices.AppendSeq([]uuid.UUID{}, maps.Keys(enrollments))
}

// exportedStudents returns the codes and the names of everyone with any money line, by ID.
func exportedStudents(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) (codes, names map[string]string, err error) {
	ids, err := readIDs(ctx, tx, `
		SELECT student_id FROM finance.receivables WHERE organization_id = $1
		UNION SELECT student_id FROM finance.payments WHERE organization_id = $1
		UNION SELECT student_id FROM finance.student_credit_entries WHERE organization_id = $1
		UNION SELECT student_id FROM finance.refunds WHERE organization_id = $1`, orgID)
	if err != nil {
		return nil, nil, err
	}

	students, err := learning.StudentNames(ctx, tx, orgID, ids)
	if err != nil {
		return nil, nil, err
	}

	codes, names = make(map[string]string, len(students)), make(map[string]string, len(students))
	for _, one := range students {
		codes[one.ID.String()], names[one.ID.String()] = one.Code, one.FullName
	}

	return codes, names, nil
}

func readIDs(ctx context.Context, tx pgx.Tx, sql string, orgID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := tx.Query(ctx, sql, orgID)
	if err != nil {
		return nil, fmt.Errorf("list what to export: %w", err)
	}

	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, fmt.Errorf("list what to export: %w", err)
	}

	return ids, nil
}
