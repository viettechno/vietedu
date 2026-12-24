-- Học phí và công nợ: phần còn thiếu so với các bảng finance của 000001.

---------------------------------------------------------------- cách tính học phí
CREATE UNIQUE INDEX one_policy_name ON finance.tuition_policies (organization_id, lower(name));

---------------------------------------------------------------- kỳ học phí của lớp
-- Kỳ theo tháng của lớp bắt đầu từ ngày này. Lớp mở giữa tháng thì tính từ ngày mở đến cùng ngày của tháng sau.
-- Tháng không có ngày đó thì lấy ngày cuối tháng.
ALTER TABLE learning.classes ADD COLUMN tuition_day int NOT NULL DEFAULT 1 CHECK (tuition_day BETWEEN 1 AND 31);

---------------------------------------------------------------- nghỉ giữa khóa
-- Chuyển lớp không phải là nghỉ: phần chưa học ở khóa cũ luôn được trả lại, vì lớp mới đã thu phần còn lại.
ALTER TABLE learning.enrollments ADD COLUMN transferred_to uuid,
  ADD FOREIGN KEY (organization_id, transferred_to, student_id) REFERENCES learning.enrollments (organization_id, id, student_id);
-- Phần chưa học của khóa: mặc định không trả lại, hoặc trả lại tiền, hoặc bảo lưu buổi để học tiếp sau này.
ALTER TABLE finance.tuition_policy_versions ADD COLUMN on_leaving text NOT NULL DEFAULT 'NONE'
  CHECK (on_leaving IN ('NONE','REFUND','RESERVE'));

-- Sổ buổi bảo lưu, chỉ thêm dòng. Số buổi còn bảo lưu của một ghi danh cũ = SUM(delta). Dùng cho lớp cùng khóa với lớp đã nghỉ.
CREATE TABLE finance.course_reserve_entries (
  organization_id uuid NOT NULL,
  id uuid NOT NULL DEFAULT uuidv7(),
  student_id uuid NOT NULL,
  enrollment_id uuid NOT NULL,              -- ghi danh đã nghỉ, nơi buổi được bảo lưu
  used_by uuid,                             -- ghi danh mới dùng các buổi này, NULL là dòng bảo lưu
  delta int NOT NULL CHECK (delta <> 0),
  created_by uuid NOT NULL REFERENCES identity.users(id),
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (organization_id, id),
  FOREIGN KEY (organization_id, enrollment_id, student_id) REFERENCES learning.enrollments (organization_id, id, student_id),
  FOREIGN KEY (organization_id, used_by, student_id) REFERENCES learning.enrollments (organization_id, id, student_id),
  CHECK ((used_by IS NULL) = (delta > 0))
);
CREATE UNIQUE INDEX one_reserve ON finance.course_reserve_entries (organization_id, enrollment_id) WHERE delta > 0;
CREATE INDEX ON finance.course_reserve_entries (organization_id, student_id);
ALTER TABLE finance.course_reserve_entries ENABLE ROW LEVEL SECURITY;
ALTER TABLE finance.course_reserve_entries FORCE ROW LEVEL SECURITY;
CREATE POLICY org_isolation ON finance.course_reserve_entries TO vietedu_app
  USING (organization_id = platform.current_org()) WITH CHECK (organization_id = platform.current_org());
GRANT SELECT, INSERT ON finance.course_reserve_entries TO vietedu_app;

---------------------------------------------------------------- tính lại khoản đã phát hành
-- Giá của khoản hiện nay = original_amount + recalculated_by. Theo tháng: số tiền theo công thức đã áp dụng gần nhất,
-- tính lại ra số khác thì là ca lệch. Gói và khóa: giá sau khi điều chỉnh tay, để tính phần chưa học trả lại.
-- Tách khỏi adjusted_amount, vì giảm giá tay một tháng không phải là ca lệch, và trả lại buổi chưa học không đổi đơn giá.
ALTER TABLE finance.receivables ADD COLUMN recalculated_by bigint NOT NULL DEFAULT 0
  CHECK (original_amount + recalculated_by >= 0);
-- Số tiền tính lại mà người dùng đã xem và chọn giữ nguyên khoản cũ, để không báo lại đúng chênh lệch đó.
ALTER TABLE finance.receivables ADD COLUMN declined_amount bigint;
-- Phần kế toán chỉnh tay so với giá (cost trừ giá sau lần chỉnh gần nhất), để tính lại theo buổi mà vẫn giữ thỏa thuận.
ALTER TABLE finance.receivables ADD COLUMN agreed_amount bigint NOT NULL DEFAULT 0;
-- Khóa đã trả lại hoặc bảo lưu phần chưa học thì không làm lại lần nữa.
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
