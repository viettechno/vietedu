-- Học phí và công nợ: phần còn thiếu so với các bảng finance của 000001.

---------------------------------------------------------------- cách tính học phí
CREATE UNIQUE INDEX one_policy_name ON finance.tuition_policies (organization_id, lower(name));

---------------------------------------------------------------- kỳ học phí của lớp
-- Kỳ theo tháng của lớp bắt đầu từ ngày này. Lớp mở giữa tháng thì tính từ ngày mở đến cùng ngày của tháng sau.
-- Tháng không có ngày đó thì lấy ngày cuối tháng.
ALTER TABLE learning.classes ADD COLUMN tuition_day int NOT NULL DEFAULT 1 CHECK (tuition_day BETWEEN 1 AND 31);

---------------------------------------------------------------- nghỉ giữa khóa
-- Chuyển lớp không phải là nghỉ: phần chưa học ở khóa cũ luôn được trả lại, vì lớp mới đã thu phần còn lại.
ALTER TABLE learning.enrollments ADD COLUMN transferred boolean NOT NULL DEFAULT false;
-- Mặc định không trả lại phần chưa học; trung tâm chọn được cách kia.
ALTER TABLE finance.tuition_policy_versions ADD COLUMN refunds_unused boolean NOT NULL DEFAULT false;

---------------------------------------------------------------- tính lại khoản đã phát hành
-- Giá của khoản hiện nay = original_amount + recalculated_by. Theo tháng: số tiền theo công thức đã áp dụng gần nhất,
-- tính lại ra số khác thì là ca lệch. Gói và khóa: giá sau khi điều chỉnh tay, để tính phần chưa học trả lại.
-- Tách khỏi adjusted_amount, vì giảm giá tay một tháng không phải là ca lệch, và trả lại buổi chưa học không đổi đơn giá.
ALTER TABLE finance.receivables ADD COLUMN recalculated_by bigint NOT NULL DEFAULT 0
  CHECK (original_amount + recalculated_by >= 0);
-- Số tiền tính lại mà người dùng đã xem và chọn giữ nguyên khoản cũ, để không báo lại đúng chênh lệch đó.
ALTER TABLE finance.receivables ADD COLUMN declined_amount bigint;
-- Khóa đã trả lại phần chưa học thì không tính trả lại lần nữa.
ALTER TABLE finance.receivables ADD COLUMN settled_at timestamptz;
-- Khoản đã đóng rồi mới giảm thì phần giảm vào số dư của học sinh; dòng số dư trỏ về khoản đó và có lý do như điều chỉnh.
ALTER TABLE finance.student_credit_entries ADD COLUMN receivable_id uuid, ADD COLUMN reason text,
  ADD CHECK (receivable_id IS NULL OR reason IS NOT NULL),
  ADD FOREIGN KEY (organization_id, receivable_id) REFERENCES finance.receivables;

---------------------------------------------------------------- tìm theo ghi danh và khoản phải thu
CREATE INDEX ON finance.receivables (organization_id, enrollment_id);
CREATE INDEX ON finance.student_credit_entries (organization_id, receivable_id) WHERE receivable_id IS NOT NULL;
CREATE INDEX ON finance.adjustments (organization_id, receivable_id);
CREATE INDEX ON finance.statement_items (organization_id, receivable_id);
CREATE INDEX ON finance.tuition_statements (organization_id, student_id);
