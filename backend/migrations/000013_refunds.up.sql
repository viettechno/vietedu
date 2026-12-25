-- Hoàn tiền từ số dư: ngày trả tiền có thể trước ngày ghi.
ALTER TABLE finance.refunds ADD COLUMN refunded_on date NOT NULL DEFAULT (now() AT TIME ZONE 'Asia/Ho_Chi_Minh')::date;
CREATE INDEX ON finance.refunds (organization_id, student_id);
