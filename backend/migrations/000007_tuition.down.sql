-- MẤT ngày bắt đầu kỳ của từng lớp, lựa chọn khi nghỉ giữa khóa, buổi bảo lưu, liên kết và lý do từ số dư về khoản phải thu.
DROP INDEX finance.tuition_statements_organization_id_student_id_idx;
DROP INDEX finance.statement_items_organization_id_receivable_id_idx;
DROP INDEX finance.adjustments_organization_id_receivable_id_idx;
DROP INDEX finance.receivables_organization_id_enrollment_id_idx;
ALTER TABLE finance.student_credit_entries DROP COLUMN receivable_id, DROP COLUMN reason;   -- kèm index và ràng buộc của cột
ALTER TABLE finance.receivables DROP COLUMN recalculated_by, DROP COLUMN declined_amount, DROP COLUMN agreed_amount, DROP COLUMN settled_at;
ALTER TABLE learning.enrollments DROP COLUMN transferred_to;
ALTER TABLE finance.tuition_policy_versions DROP COLUMN on_leaving;
DROP TABLE finance.course_reserve_entries;
ALTER TABLE learning.classes DROP COLUMN tuition_day;
DROP INDEX finance.one_policy_name;
