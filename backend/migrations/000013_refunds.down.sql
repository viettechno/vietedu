-- MẤT ngày trả tiền của các lần hoàn tiền.
DROP INDEX finance.refunds_organization_id_student_id_idx;
ALTER TABLE finance.refunds DROP COLUMN refunded_on;
