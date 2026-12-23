-- Schema ban đầu, lấy từ bản nháp v0.1 đi kèm thiết kế kỹ thuật.
-- Quy ước:
--   * Tiền là bigint, đơn vị VND. Thời điểm là timestamptz, hiển thị theo Asia/Ho_Chi_Minh.
--   * Mọi bảng nghiệp vụ có khóa chính (organization_id, id). Khóa ngoại ghép luôn kèm organization_id,
--     nên không thể nối bản ghi của hai tổ chức với nhau.
--   * RLS chặn đọc và ghi chéo tổ chức. Ứng dụng kết nối bằng role vietedu_app (không phải chủ bảng).
--   * Sổ và nhật ký chỉ được thêm dòng: vietedu_app không có quyền UPDATE, DELETE trên các bảng đó.

CREATE SCHEMA identity;   -- tổ chức, tài khoản, quyền
CREATE SCHEMA learning;   -- học sinh, lớp, lịch, điểm danh, đồng ý
CREATE SCHEMA finance;    -- học phí và thu tiền
CREATE SCHEMA bankfeed;   -- giao dịch ngân hàng từ mọi nguồn
CREATE SCHEMA platform;   -- nhật ký, chống gửi trùng, nhập file, nhắc phí

CREATE FUNCTION platform.current_org() RETURNS uuid LANGUAGE sql STABLE
  AS $$ SELECT nullif(current_setting('app.org_id', true), '')::uuid $$;
CREATE FUNCTION platform.current_user_id() RETURNS uuid LANGUAGE sql STABLE
  AS $$ SELECT nullif(current_setting('app.user_id', true), '')::uuid $$;

---------------------------------------------------------------- identity
CREATE TABLE identity.organizations (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  kind text NOT NULL CHECK (kind IN ('INDIVIDUAL','CENTER')),
  name text NOT NULL,
  -- Mặc định của tổ chức; từng chính sách học phí có thể đặt khác
  enrollment_needs_approval boolean NOT NULL DEFAULT false,
  package_low_threshold int NOT NULL DEFAULT 2 CHECK (package_low_threshold >= 0),
  auto_confirm_bank boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE identity.branches (
  organization_id uuid NOT NULL REFERENCES identity.organizations(id),
  id uuid NOT NULL DEFAULT uuidv7(),
  name text NOT NULL,
  is_default boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (organization_id, id)
);
CREATE UNIQUE INDEX one_default_branch ON identity.branches (organization_id) WHERE is_default;

-- users và auth_sessions là bảng toàn hệ thống: một người dùng được ở nhiều tổ chức
CREATE TABLE identity.users (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  email text, phone text,
  display_name text NOT NULL,
  password_hash text,                       -- argon2id
  email_verified_at timestamptz,
  disabled_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  CHECK (email IS NOT NULL OR phone IS NOT NULL)
);
CREATE UNIQUE INDEX users_email ON identity.users (lower(email));
CREATE UNIQUE INDEX users_phone ON identity.users (phone);

CREATE TABLE identity.auth_sessions (
  token_hash bytea PRIMARY KEY,             -- chỉ lưu hash của token trong cookie
  user_id uuid NOT NULL REFERENCES identity.users(id),
  created_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL,
  revoked_at timestamptz
);
CREATE INDEX ON identity.auth_sessions (user_id);

CREATE TABLE identity.role_permissions (    -- dữ liệu gốc, chỉ migration được sửa
  role text NOT NULL CHECK (role IN ('OWNER','ADMIN','ACADEMIC','ACCOUNTANT','RECEPTIONIST','TEACHER')),
  permission text NOT NULL,
  PRIMARY KEY (role, permission)
);

CREATE TABLE identity.memberships (
  organization_id uuid NOT NULL REFERENCES identity.organizations(id),
  id uuid NOT NULL DEFAULT uuidv7(),
  user_id uuid NOT NULL REFERENCES identity.users(id),
  role text NOT NULL CHECK (role IN ('OWNER','ADMIN','ACADEMIC','ACCOUNTANT','RECEPTIONIST','TEACHER')),
  extra_permissions text[] NOT NULL DEFAULT '{}',   -- quyền "theo ủy quyền" của quản trị
  status text NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE','REVOKED')),
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (organization_id, id),
  UNIQUE (organization_id, user_id)
);
CREATE INDEX ON identity.memberships (user_id);

CREATE TABLE identity.membership_branch_scopes (    -- không có dòng nào = phạm vi toàn tổ chức
  organization_id uuid NOT NULL,
  membership_id uuid NOT NULL,
  branch_id uuid NOT NULL,
  PRIMARY KEY (organization_id, membership_id, branch_id),
  FOREIGN KEY (organization_id, membership_id) REFERENCES identity.memberships,
  FOREIGN KEY (organization_id, branch_id) REFERENCES identity.branches
);

---------------------------------------------------------------- learning
CREATE TABLE learning.students (
  organization_id uuid NOT NULL REFERENCES identity.organizations(id),
  id uuid NOT NULL DEFAULT uuidv7(),
  home_branch_id uuid NOT NULL,
  code text NOT NULL,                       -- mã học sinh trong tổ chức
  full_name text NOT NULL,
  birth_date date,                          -- tùy chọn
  address text,                             -- tùy chọn
  processing_stopped_at timestamptz,        -- phụ huynh từ chối hoặc rút đồng ý
  archived_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (organization_id, id),
  UNIQUE (organization_id, code),
  FOREIGN KEY (organization_id, home_branch_id) REFERENCES identity.branches
);

CREATE TABLE learning.guardians (           -- người liên hệ, chưa chắc có tài khoản
  organization_id uuid NOT NULL REFERENCES identity.organizations(id),
  id uuid NOT NULL DEFAULT uuidv7(),
  full_name text NOT NULL,
  phone text, email text,
  PRIMARY KEY (organization_id, id),
  CHECK (phone IS NOT NULL OR email IS NOT NULL)
);

-- Quan hệ và quyền xem của tài khoản phụ huynh
CREATE TABLE learning.guardian_links (
  organization_id uuid NOT NULL,
  id uuid NOT NULL DEFAULT uuidv7(),
  student_id uuid NOT NULL,
  guardian_id uuid NOT NULL,
  relation text NOT NULL,
  is_billing_contact boolean NOT NULL DEFAULT false,
  user_id uuid REFERENCES identity.users(id),
  access_status text NOT NULL DEFAULT 'NONE'
    CHECK (access_status IN ('NONE','INVITED','REQUESTED','ACTIVE','REJECTED','EXPIRED','REVOKED')),
  invite_token_hash bytea UNIQUE,
  invite_expires_at timestamptz,
  PRIMARY KEY (organization_id, id),
  UNIQUE (organization_id, student_id, guardian_id),
  FOREIGN KEY (organization_id, student_id) REFERENCES learning.students,
  FOREIGN KEY (organization_id, guardian_id) REFERENCES learning.guardians,
  CHECK (access_status <> 'ACTIVE' OR user_id IS NOT NULL),
  CHECK (access_status <> 'INVITED' OR (invite_token_hash IS NOT NULL AND invite_expires_at IS NOT NULL))
);
CREATE INDEX ON learning.guardian_links (user_id) WHERE access_status = 'ACTIVE';

CREATE TABLE learning.consent_forms (
  organization_id uuid NOT NULL REFERENCES identity.organizations(id),
  id uuid NOT NULL DEFAULT uuidv7(),
  version int NOT NULL,
  purpose text NOT NULL,
  body text NOT NULL,
  PRIMARY KEY (organization_id, id),
  UNIQUE (organization_id, purpose, version)
);
CREATE TABLE learning.consent_records (     -- chỉ thêm; trạng thái hiện tại là dòng mới nhất
  organization_id uuid NOT NULL,
  id uuid NOT NULL DEFAULT uuidv7(),
  student_id uuid NOT NULL,
  guardian_id uuid NOT NULL,
  form_id uuid NOT NULL,
  decision text NOT NULL CHECK (decision IN ('GRANTED','DECLINED','WITHDRAWN')),
  method text NOT NULL CHECK (method IN ('ACCOUNT','PAPER','MESSAGE')),
  evidence_note text,
  decided_at timestamptz NOT NULL,
  recorded_by uuid REFERENCES identity.users(id),
  recorded_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (organization_id, id),
  FOREIGN KEY (organization_id, student_id) REFERENCES learning.students,
  FOREIGN KEY (organization_id, guardian_id) REFERENCES learning.guardians,
  FOREIGN KEY (organization_id, form_id) REFERENCES learning.consent_forms,
  CHECK (method = 'ACCOUNT' OR evidence_note IS NOT NULL)
);

CREATE TABLE learning.subjects (
  organization_id uuid NOT NULL REFERENCES identity.organizations(id),
  id uuid NOT NULL DEFAULT uuidv7(),
  name text NOT NULL,
  PRIMARY KEY (organization_id, id),
  UNIQUE (organization_id, name)
);
CREATE TABLE learning.courses (
  organization_id uuid NOT NULL,
  id uuid NOT NULL DEFAULT uuidv7(),
  subject_id uuid NOT NULL,
  name text NOT NULL,
  planned_sessions int CHECK (planned_sessions > 0),
  PRIMARY KEY (organization_id, id),
  FOREIGN KEY (organization_id, subject_id) REFERENCES learning.subjects
);

---------------------------------------------------------------- finance: chính sách (cần trước lớp học)
CREATE TABLE finance.tuition_policies (
  organization_id uuid NOT NULL REFERENCES identity.organizations(id),
  id uuid NOT NULL DEFAULT uuidv7(),
  name text NOT NULL,
  PRIMARY KEY (organization_id, id)
);
CREATE TABLE finance.tuition_policy_versions (      -- chỉ thêm; đổi giá là tạo phiên bản mới
  organization_id uuid NOT NULL,
  id uuid NOT NULL DEFAULT uuidv7(),
  policy_id uuid NOT NULL,
  version int NOT NULL,
  method text NOT NULL CHECK (method IN ('MONTHLY','PACKAGE','COURSE')),
  effective_from date NOT NULL,
  amount bigint NOT NULL CHECK (amount >= 0),       -- phí tháng, đơn giá buổi, hoặc phí cả khóa
  monthly_due text CHECK (monthly_due IN ('START','END')),
  excused_absence_reduces boolean NOT NULL DEFAULT false,
  package_sessions int CHECK (package_sessions > 0),
  package_valid_days int CHECK (package_valid_days > 0),   -- NULL = không hết hạn
  course_sessions int CHECK (course_sessions > 0),
  installments jsonb,                               -- [{"amount":1500000,"due_on":"2027-02-01"}]
  PRIMARY KEY (organization_id, id),
  UNIQUE (organization_id, policy_id, version),
  FOREIGN KEY (organization_id, policy_id) REFERENCES finance.tuition_policies,
  CHECK (method <> 'MONTHLY' OR monthly_due IS NOT NULL),
  CHECK (method <> 'PACKAGE' OR package_sessions IS NOT NULL),
  CHECK (method <> 'COURSE' OR (course_sessions IS NOT NULL AND installments IS NOT NULL)),
  CHECK (method = 'MONTHLY' OR NOT excused_absence_reduces)
);

---------------------------------------------------------------- learning (tiếp)
CREATE TABLE learning.classes (
  organization_id uuid NOT NULL,
  id uuid NOT NULL DEFAULT uuidv7(),
  branch_id uuid NOT NULL,
  course_id uuid NOT NULL,
  name text NOT NULL,
  default_policy_id uuid,
  enrollment_needs_approval boolean,        -- NULL = theo tổ chức
  status text NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE','ENDED')),
  PRIMARY KEY (organization_id, id),
  FOREIGN KEY (organization_id, branch_id) REFERENCES identity.branches,
  FOREIGN KEY (organization_id, course_id) REFERENCES learning.courses,
  FOREIGN KEY (organization_id, default_policy_id) REFERENCES finance.tuition_policies
);
CREATE TABLE learning.class_schedules (     -- quy tắc lặp hằng tuần, dùng để sinh class_sessions
  organization_id uuid NOT NULL,
  id uuid NOT NULL DEFAULT uuidv7(),
  class_id uuid NOT NULL,
  weekday int NOT NULL CHECK (weekday BETWEEN 1 AND 7),
  start_time time NOT NULL,
  duration_minutes int NOT NULL CHECK (duration_minutes > 0),
  valid_from date NOT NULL,
  valid_to date CHECK (valid_to >= valid_from),
  PRIMARY KEY (organization_id, id),
  FOREIGN KEY (organization_id, class_id) REFERENCES learning.classes
);
CREATE TABLE learning.class_teachers (
  organization_id uuid NOT NULL,
  class_id uuid NOT NULL,
  membership_id uuid NOT NULL,
  role text NOT NULL CHECK (role IN ('MAIN','ASSISTANT')),
  PRIMARY KEY (organization_id, class_id, membership_id),
  FOREIGN KEY (organization_id, class_id) REFERENCES learning.classes,
  FOREIGN KEY (organization_id, membership_id) REFERENCES identity.memberships
);

CREATE TABLE learning.enrollments (
  organization_id uuid NOT NULL,
  id uuid NOT NULL DEFAULT uuidv7(),
  class_id uuid NOT NULL,
  student_id uuid NOT NULL,
  policy_id uuid,                           -- NULL = theo lớp
  status text NOT NULL CHECK (status IN ('PENDING','ACTIVE','REJECTED','SUSPENDED','COMPLETED','WITHDRAWN')),
  starts_on date NOT NULL,
  ends_on date CHECK (ends_on >= starts_on),
  discount_percent int CHECK (discount_percent BETWEEN 1 AND 100),
  discount_amount bigint CHECK (discount_amount > 0),
  discount_reason text,
  discount_until date,
  PRIMARY KEY (organization_id, id),
  UNIQUE (organization_id, id, student_id),   -- để bảng khác buộc được ghi danh đúng học sinh
  FOREIGN KEY (organization_id, class_id) REFERENCES learning.classes,
  FOREIGN KEY (organization_id, student_id) REFERENCES learning.students,
  FOREIGN KEY (organization_id, policy_id) REFERENCES finance.tuition_policies,
  CHECK (num_nonnulls(discount_percent, discount_amount) <= 1),
  CHECK (num_nonnulls(discount_percent, discount_amount) = 0 OR discount_reason IS NOT NULL)
);
CREATE UNIQUE INDEX one_open_enrollment ON learning.enrollments (organization_id, class_id, student_id)
  WHERE status IN ('PENDING','ACTIVE','SUSPENDED');
CREATE INDEX ON learning.enrollments (organization_id, student_id);

CREATE TABLE learning.enrollment_pauses (
  organization_id uuid NOT NULL,
  id uuid NOT NULL DEFAULT uuidv7(),
  enrollment_id uuid NOT NULL,
  from_date date NOT NULL,
  to_date date CHECK (to_date >= from_date),
  PRIMARY KEY (organization_id, id),
  FOREIGN KEY (organization_id, enrollment_id) REFERENCES learning.enrollments
);

CREATE TABLE learning.class_sessions (
  organization_id uuid NOT NULL,
  id uuid NOT NULL DEFAULT uuidv7(),
  branch_id uuid NOT NULL,
  class_id uuid NOT NULL,
  schedule_id uuid,
  planned_date date NOT NULL,               -- ngày gốc theo lịch, không đổi khi dời buổi
  starts_at timestamptz NOT NULL,
  ends_at timestamptz NOT NULL CHECK (ends_at > starts_at),
  status text NOT NULL DEFAULT 'SCHEDULED' CHECK (status IN ('SCHEDULED','COMPLETED','CANCELLED')),
  cancel_reason text,
  PRIMARY KEY (organization_id, id),
  FOREIGN KEY (organization_id, branch_id) REFERENCES identity.branches,
  FOREIGN KEY (organization_id, class_id) REFERENCES learning.classes,
  FOREIGN KEY (organization_id, schedule_id) REFERENCES learning.class_schedules,
  UNIQUE (organization_id, schedule_id, planned_date),   -- sinh lịch lại không tạo buổi trùng
  CHECK (status <> 'CANCELLED' OR cancel_reason IS NOT NULL)
);
CREATE INDEX ON learning.class_sessions (organization_id, starts_at);
CREATE INDEX ON learning.class_sessions (organization_id, class_id, starts_at);

CREATE TABLE learning.session_teachers (    -- nguồn đếm số buổi dạy, sau này tính lương
  organization_id uuid NOT NULL,
  session_id uuid NOT NULL,
  membership_id uuid NOT NULL,
  role text NOT NULL CHECK (role IN ('MAIN','ASSISTANT')),
  taught_minutes int CHECK (taught_minutes >= 0),
  PRIMARY KEY (organization_id, session_id, membership_id),
  FOREIGN KEY (organization_id, session_id) REFERENCES learning.class_sessions,
  FOREIGN KEY (organization_id, membership_id) REFERENCES identity.memberships
);

CREATE TABLE learning.attendance_records (
  organization_id uuid NOT NULL,
  id uuid NOT NULL DEFAULT uuidv7(),
  session_id uuid NOT NULL,
  student_id uuid NOT NULL,
  enrollment_id uuid NOT NULL,              -- buổi này tính vào ghi danh nào
  makeup_for_session_id uuid,               -- khác NULL = học bù cho buổi gốc
  status text NOT NULL DEFAULT 'NOT_MARKED'
    CHECK (status IN ('PRESENT','LATE','ABSENT','EXCUSED','NOT_MARKED')),
  version int NOT NULL DEFAULT 1,           -- tăng mỗi lần sửa, dùng để phát hiện xung đột ngoại tuyến
  marked_by uuid REFERENCES identity.users(id),
  marked_at timestamptz,
  PRIMARY KEY (organization_id, id),
  UNIQUE (organization_id, session_id, student_id),
  FOREIGN KEY (organization_id, session_id) REFERENCES learning.class_sessions,
  FOREIGN KEY (organization_id, student_id) REFERENCES learning.students,
  FOREIGN KEY (organization_id, enrollment_id, student_id) REFERENCES learning.enrollments (organization_id, id, student_id),
  FOREIGN KEY (organization_id, makeup_for_session_id) REFERENCES learning.class_sessions,
  CHECK (makeup_for_session_id <> session_id)
);
-- Mỗi buổi vắng có tối đa một lượt học bù còn hiệu lực. Vắng cả buổi bù, hoặc buổi bù bị hủy (ghi EXCUSED), thì xếp được lượt khác.
-- Đã xếp lượt khác mà sửa buổi bù cũ về có mặt thì báo trùng: phải chuyển lượt mới sang EXCUSED trước, trong cùng transaction.
CREATE UNIQUE INDEX one_makeup_per_missed ON learning.attendance_records
  (organization_id, student_id, makeup_for_session_id)
  WHERE makeup_for_session_id IS NOT NULL AND status NOT IN ('ABSENT','EXCUSED');
CREATE INDEX ON learning.attendance_records (organization_id, enrollment_id);

CREATE TABLE learning.attendance_changes (  -- chỉ thêm
  organization_id uuid NOT NULL,
  id uuid NOT NULL DEFAULT uuidv7(),
  attendance_id uuid NOT NULL,
  version int NOT NULL,
  old_status text, new_status text NOT NULL,
  reason text,
  changed_by uuid REFERENCES identity.users(id),
  changed_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (organization_id, id),
  UNIQUE (organization_id, attendance_id, version),
  FOREIGN KEY (organization_id, attendance_id) REFERENCES learning.attendance_records
);

---------------------------------------------------------------- finance: học phí
CREATE TABLE finance.billing_periods (
  organization_id uuid NOT NULL,
  id uuid NOT NULL DEFAULT uuidv7(),
  branch_id uuid NOT NULL,
  month date NOT NULL CHECK (extract(day FROM month) = 1),
  status text NOT NULL DEFAULT 'DRAFT' CHECK (status IN ('DRAFT','REVIEW','ISSUED','CLOSED')),
  PRIMARY KEY (organization_id, id),
  UNIQUE (organization_id, branch_id, month),
  FOREIGN KEY (organization_id, branch_id) REFERENCES identity.branches
);

CREATE TABLE finance.session_packages (
  organization_id uuid NOT NULL,
  id uuid NOT NULL DEFAULT uuidv7(),
  enrollment_id uuid NOT NULL,
  seq int NOT NULL,                         -- gói thứ mấy của ghi danh; dùng gói cũ trước
  policy_version_id uuid NOT NULL,
  sessions int NOT NULL CHECK (sessions > 0),
  unit_price bigint NOT NULL CHECK (unit_price >= 0),
  expires_on date,
  status text NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE','USED_UP','CLOSED')),
  PRIMARY KEY (organization_id, id),
  UNIQUE (organization_id, enrollment_id, seq),
  FOREIGN KEY (organization_id, enrollment_id) REFERENCES learning.enrollments,
  FOREIGN KEY (organization_id, policy_version_id) REFERENCES finance.tuition_policy_versions
);

-- Sổ buổi. Số buổi còn lại của ghi danh = SUM(delta). package_id NULL = buổi học vượt gói, đang ghi nợ.
CREATE TABLE finance.session_ledger_entries (   -- chỉ thêm
  organization_id uuid NOT NULL,
  id uuid NOT NULL DEFAULT uuidv7(),
  enrollment_id uuid NOT NULL,
  package_id uuid,
  delta int NOT NULL CHECK (delta <> 0),
  kind text NOT NULL CHECK (kind IN ('OPENING','PURCHASE','ATTEND','REVERSE','SETTLE_DEBT','REFUND','TRANSFER')),
  attendance_id uuid,
  source_key text NOT NULL,                 -- ví dụ attend:<attendance_id>:v3
  created_by uuid REFERENCES identity.users(id),
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (organization_id, id),
  UNIQUE (organization_id, source_key),
  FOREIGN KEY (organization_id, enrollment_id) REFERENCES learning.enrollments,
  FOREIGN KEY (organization_id, package_id) REFERENCES finance.session_packages,
  FOREIGN KEY (organization_id, attendance_id) REFERENCES learning.attendance_records,
  CHECK (kind NOT IN ('ATTEND','REVERSE') OR attendance_id IS NOT NULL)
);
CREATE INDEX ON finance.session_ledger_entries (organization_id, enrollment_id);

CREATE TABLE finance.receivables (
  organization_id uuid NOT NULL,
  id uuid NOT NULL DEFAULT uuidv7(),
  branch_id uuid NOT NULL,
  student_id uuid NOT NULL,
  enrollment_id uuid,                       -- NULL = nợ đầu kỳ hoặc khoản khác
  period_id uuid,
  package_id uuid,
  policy_version_id uuid,
  kind text NOT NULL CHECK (kind IN ('MONTHLY','PACKAGE','COURSE','OPENING','OTHER')),
  source_key text NOT NULL,                 -- ví dụ monthly:<enrollment>:2027-01, package:<id>, course:<enrollment>:1
  original_amount bigint NOT NULL CHECK (original_amount >= 0),
  adjusted_amount bigint NOT NULL DEFAULT 0,    -- tổng adjustments, cập nhật cùng transaction
  paid_amount bigint NOT NULL DEFAULT 0 CHECK (paid_amount >= 0),   -- tổng allocations
  balance bigint GENERATED ALWAYS AS (original_amount + adjusted_amount - paid_amount) STORED,
  calculation jsonb NOT NULL,               -- đầu vào và từng bước tính, để giải thích số tiền
  due_on date,
  status text NOT NULL DEFAULT 'DRAFT' CHECK (status IN ('DRAFT','OPEN','PARTIALLY_PAID','PAID','CANCELLED')),
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (organization_id, id),
  UNIQUE (organization_id, source_key),     -- chốt kỳ lại không tạo khoản trùng
  FOREIGN KEY (organization_id, branch_id) REFERENCES identity.branches,
  FOREIGN KEY (organization_id, student_id) REFERENCES learning.students,
  FOREIGN KEY (organization_id, enrollment_id, student_id) REFERENCES learning.enrollments (organization_id, id, student_id),
  FOREIGN KEY (organization_id, period_id) REFERENCES finance.billing_periods,
  FOREIGN KEY (organization_id, package_id) REFERENCES finance.session_packages,
  FOREIGN KEY (organization_id, policy_version_id) REFERENCES finance.tuition_policy_versions,
  CHECK (original_amount + adjusted_amount - paid_amount >= 0),
  CHECK (status <> 'PAID' OR original_amount + adjusted_amount = paid_amount),
  CHECK (status <> 'PARTIALLY_PAID' OR (paid_amount > 0 AND original_amount + adjusted_amount > paid_amount)),
  CHECK (status NOT IN ('DRAFT','OPEN','CANCELLED') OR paid_amount = 0)
);
CREATE INDEX ON finance.receivables (organization_id, student_id);
CREATE INDEX ON finance.receivables (organization_id, due_on) WHERE status IN ('OPEN','PARTIALLY_PAID');

CREATE TABLE finance.adjustments (          -- chỉ thêm
  organization_id uuid NOT NULL,
  id uuid NOT NULL DEFAULT uuidv7(),
  receivable_id uuid NOT NULL,
  amount bigint NOT NULL CHECK (amount <> 0),   -- âm = giảm
  reason text NOT NULL,
  source_key text NOT NULL,                 -- một buổi chỉ được giảm tiền một lần
  approved_by uuid NOT NULL REFERENCES identity.users(id),
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (organization_id, id),
  UNIQUE (organization_id, source_key),
  FOREIGN KEY (organization_id, receivable_id) REFERENCES finance.receivables
);

CREATE TABLE finance.tuition_statements (
  organization_id uuid NOT NULL,
  id uuid NOT NULL DEFAULT uuidv7(),
  branch_id uuid NOT NULL,
  student_id uuid NOT NULL,
  period_id uuid,                           -- NULL = phiếu gói buổi, phát hành ngoài kỳ
  ref_code text NOT NULL CHECK (ref_code ~ '^[A-Z0-9]{6,20}$'),   -- nội dung chuyển khoản
  issue_key text NOT NULL,
  issued_at timestamptz NOT NULL DEFAULT now(),
  issued_by uuid REFERENCES identity.users(id),
  due_on date,
  PRIMARY KEY (organization_id, id),
  UNIQUE (ref_code),                        -- duy nhất toàn hệ thống, sẵn cho webhook ngân hàng
  UNIQUE (organization_id, issue_key),
  FOREIGN KEY (organization_id, branch_id) REFERENCES identity.branches,
  FOREIGN KEY (organization_id, student_id) REFERENCES learning.students,
  FOREIGN KEY (organization_id, period_id) REFERENCES finance.billing_periods
);
CREATE TABLE finance.statement_items (      -- một khoản nợ cũ có thể xuất hiện lại ở phiếu sau
  organization_id uuid NOT NULL,
  statement_id uuid NOT NULL,
  receivable_id uuid NOT NULL,
  amount_at_issue bigint NOT NULL CHECK (amount_at_issue >= 0),
  PRIMARY KEY (organization_id, statement_id, receivable_id),
  FOREIGN KEY (organization_id, statement_id) REFERENCES finance.tuition_statements,
  FOREIGN KEY (organization_id, receivable_id) REFERENCES finance.receivables
);

---------------------------------------------------------------- bankfeed
CREATE TABLE finance.payment_accounts (
  organization_id uuid NOT NULL REFERENCES identity.organizations(id),
  id uuid NOT NULL DEFAULT uuidv7(),
  branch_id uuid,                           -- NULL = dùng cho cả tổ chức
  bank_bin text NOT NULL CHECK (bank_bin ~ '^[0-9]{6}$'),
  account_number text NOT NULL,
  account_holder text NOT NULL,
  active boolean NOT NULL DEFAULT true,
  PRIMARY KEY (organization_id, id),
  UNIQUE (organization_id, bank_bin, account_number),
  FOREIGN KEY (organization_id, branch_id) REFERENCES identity.branches
);

CREATE TABLE bankfeed.bank_transactions (
  organization_id uuid NOT NULL,
  id uuid NOT NULL DEFAULT uuidv7(),
  payment_account_id uuid NOT NULL,
  source text NOT NULL CHECK (source IN ('MANUAL','STATEMENT','API')),
  provider text,                            -- ngân hàng hoặc cổng, ví dụ payOS, SePay
  bank_txn_id text,                         -- mã giao dịch của ngân hàng
  fingerprint text NOT NULL,                -- dấu vết nội dung khi thiếu mã
  amount bigint NOT NULL CHECK (amount > 0),
  occurred_at timestamptz NOT NULL,
  description text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'UNMATCHED' CHECK (status IN ('UNMATCHED','SUGGESTED','MATCHED','IGNORED')),
  ignore_reason text,
  received_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (organization_id, id),
  FOREIGN KEY (organization_id, payment_account_id) REFERENCES finance.payment_accounts,
  CHECK (status <> 'IGNORED' OR ignore_reason IS NOT NULL)
);
CREATE UNIQUE INDEX bank_txn_once ON bankfeed.bank_transactions
  (organization_id, payment_account_id, bank_txn_id) WHERE bank_txn_id IS NOT NULL;
CREATE INDEX ON bankfeed.bank_transactions (organization_id, payment_account_id, fingerprint);

---------------------------------------------------------------- finance: thu tiền
CREATE TABLE finance.payments (
  organization_id uuid NOT NULL,
  id uuid NOT NULL DEFAULT uuidv7(),
  branch_id uuid NOT NULL,
  student_id uuid NOT NULL,
  statement_id uuid,
  method text NOT NULL CHECK (method IN ('CASH','BANK_TRANSFER')),
  amount bigint NOT NULL CHECK (amount > 0),
  refunded_amount bigint NOT NULL DEFAULT 0 CHECK (refunded_amount BETWEEN 0 AND amount),
  bank_transaction_id uuid,                 -- bằng chứng, gắn sau cũng được; một giao dịch có thể trả cho hai con
  status text NOT NULL CHECK (status IN ('PENDING','CONFIRMED','REJECTED','PARTIALLY_REFUNDED','REFUNDED','REVERSED')),
  recorded_by uuid NOT NULL REFERENCES identity.users(id),
  confirmed_by uuid REFERENCES identity.users(id),
  confirmed_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (organization_id, id),
  FOREIGN KEY (organization_id, branch_id) REFERENCES identity.branches,
  FOREIGN KEY (organization_id, student_id) REFERENCES learning.students,
  FOREIGN KEY (organization_id, statement_id) REFERENCES finance.tuition_statements,
  FOREIGN KEY (organization_id, bank_transaction_id) REFERENCES bankfeed.bank_transactions,
  CHECK (status IN ('PENDING','REJECTED') OR (confirmed_by IS NOT NULL AND confirmed_at IS NOT NULL)),
  CHECK (CASE status WHEN 'REFUNDED' THEN refunded_amount = amount
                     WHEN 'PARTIALLY_REFUNDED' THEN refunded_amount > 0 AND refunded_amount < amount
                     ELSE refunded_amount = 0 END)
);
CREATE INDEX ON finance.payments (organization_id, student_id);

CREATE TABLE finance.refunds (              -- chỉ thêm; ghi nhầm thì thêm một dòng âm đảo trọn dòng gốc
  organization_id uuid NOT NULL,
  id uuid NOT NULL DEFAULT uuidv7(),
  student_id uuid NOT NULL,
  payment_id uuid,                          -- NULL = hoàn từ số dư
  amount bigint NOT NULL CHECK (amount <> 0),
  method text NOT NULL CHECK (method IN ('CASH','BANK_TRANSFER')),
  reason text NOT NULL,
  reverses_id uuid,
  reversed_amount bigint GENERATED ALWAYS AS (CASE WHEN reverses_id IS NOT NULL THEN -amount END) STORED,
  source_id uuid NOT NULL GENERATED ALWAYS AS (coalesce(payment_id, student_id)) STORED,   -- hoàn từ thanh toán hay từ số dư
  approved_by uuid NOT NULL REFERENCES identity.users(id),
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (organization_id, id),
  UNIQUE (organization_id, reverses_id),
  UNIQUE (organization_id, id, student_id, source_id, amount),
  FOREIGN KEY (organization_id, reverses_id, student_id, source_id, reversed_amount)
    REFERENCES finance.refunds (organization_id, id, student_id, source_id, amount),
  CHECK ((amount < 0) = (reverses_id IS NOT NULL)),
  FOREIGN KEY (organization_id, student_id) REFERENCES learning.students,
  FOREIGN KEY (organization_id, payment_id) REFERENCES finance.payments
);

-- Sổ số dư của học sinh. Số dư = SUM(delta), không được âm (kiểm tra trong transaction có khóa học sinh).
CREATE TABLE finance.student_credit_entries (   -- chỉ thêm
  organization_id uuid NOT NULL,
  id uuid NOT NULL DEFAULT uuidv7(),
  student_id uuid NOT NULL,
  delta bigint NOT NULL CHECK (delta <> 0),
  kind text NOT NULL CHECK (kind IN ('OPENING','OVERPAYMENT','PACKAGE_LEFTOVER','ADJUSTMENT','APPLIED','REFUND','REVERSE')),
  payment_id uuid, refund_id uuid,
  source_key text NOT NULL,
  created_by uuid REFERENCES identity.users(id),
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (organization_id, id),
  UNIQUE (organization_id, source_key),
  FOREIGN KEY (organization_id, student_id) REFERENCES learning.students,
  FOREIGN KEY (organization_id, payment_id) REFERENCES finance.payments,
  FOREIGN KEY (organization_id, refund_id) REFERENCES finance.refunds
);
CREATE INDEX ON finance.student_credit_entries (organization_id, student_id);

-- Chỉ thêm. Hủy bằng một dòng âm đảo trọn dòng gốc. Hoàn một phần: đảo dòng gốc rồi phân bổ lại phần còn giữ,
-- nên hoàn bao nhiêu lần cũng được.
CREATE TABLE finance.payment_allocations (
  organization_id uuid NOT NULL,
  id uuid NOT NULL DEFAULT uuidv7(),
  receivable_id uuid NOT NULL,
  payment_id uuid,                          -- tiền từ một thanh toán
  credit_entry_id uuid,                     -- hoặc từ số dư
  amount bigint NOT NULL CHECK (amount <> 0),
  reverses_id uuid,
  reversed_amount bigint GENERATED ALWAYS AS (CASE WHEN reverses_id IS NOT NULL THEN -amount END) STORED,
  created_by uuid NOT NULL REFERENCES identity.users(id),
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (organization_id, id),
  FOREIGN KEY (organization_id, receivable_id) REFERENCES finance.receivables,
  FOREIGN KEY (organization_id, payment_id) REFERENCES finance.payments,
  FOREIGN KEY (organization_id, credit_entry_id) REFERENCES finance.student_credit_entries,
  UNIQUE (organization_id, reverses_id),    -- một phân bổ chỉ đảo được một lần
  -- Dòng đảo phải cùng khoản phải thu, cùng nguồn tiền và đúng số tiền của dòng gốc. Vì reversed_amount luôn dương,
  -- không đảo được một dòng đảo. Đúng một trong hai nguồn khác NULL, nên luôn có một khóa ngoại được kiểm tra.
  UNIQUE (organization_id, id, receivable_id, amount, payment_id),
  UNIQUE (organization_id, id, receivable_id, amount, credit_entry_id),
  FOREIGN KEY (organization_id, reverses_id, receivable_id, reversed_amount, payment_id)
    REFERENCES finance.payment_allocations (organization_id, id, receivable_id, amount, payment_id),
  FOREIGN KEY (organization_id, reverses_id, receivable_id, reversed_amount, credit_entry_id)
    REFERENCES finance.payment_allocations (organization_id, id, receivable_id, amount, credit_entry_id),
  CHECK (num_nonnulls(payment_id, credit_entry_id) = 1),
  CHECK ((amount < 0) = (reverses_id IS NOT NULL))
);
CREATE INDEX ON finance.payment_allocations (organization_id, receivable_id);
CREATE INDEX ON finance.payment_allocations (organization_id, payment_id);

---------------------------------------------------------------- platform
CREATE TABLE platform.audit_logs (          -- chỉ thêm
  organization_id uuid NOT NULL REFERENCES identity.organizations(id),
  id uuid NOT NULL DEFAULT uuidv7(),
  actor_user_id uuid REFERENCES identity.users(id),
  action text NOT NULL,
  entity_type text NOT NULL, entity_id uuid,
  before jsonb, after jsonb, reason text, request_id text,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (organization_id, id)
);
CREATE INDEX ON platform.audit_logs (organization_id, entity_type, entity_id);

CREATE TABLE platform.idempotency_keys (    -- bấm hai lần hoặc gửi lại chỉ có một kết quả
  organization_id uuid NOT NULL REFERENCES identity.organizations(id),
  key text NOT NULL,
  user_id uuid NOT NULL REFERENCES identity.users(id),
  request_hash bytea NOT NULL,
  response_status int, response_body jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (organization_id, key)
);

CREATE TABLE platform.import_batches (
  organization_id uuid NOT NULL REFERENCES identity.organizations(id),
  id uuid NOT NULL DEFAULT uuidv7(),
  file_sha256 bytea NOT NULL,
  status text NOT NULL CHECK (status IN ('PREVIEW','COMMITTED','DISCARDED')),
  created_by uuid NOT NULL REFERENCES identity.users(id),
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (organization_id, id)
);
CREATE UNIQUE INDEX import_file_once ON platform.import_batches (organization_id, file_sha256) WHERE status = 'COMMITTED';
CREATE TABLE platform.import_rows (
  organization_id uuid NOT NULL,
  batch_id uuid NOT NULL,
  row_number int NOT NULL,
  data jsonb NOT NULL,
  errors jsonb NOT NULL DEFAULT '[]',
  student_id uuid,
  PRIMARY KEY (organization_id, batch_id, row_number),
  FOREIGN KEY (organization_id, batch_id) REFERENCES platform.import_batches,
  FOREIGN KEY (organization_id, student_id) REFERENCES learning.students
);

CREATE TABLE platform.reminder_logs (       -- "đã mở để gửi", không phải "đã gửi"
  organization_id uuid NOT NULL,
  id uuid NOT NULL DEFAULT uuidv7(),
  statement_id uuid NOT NULL,
  opened_by uuid NOT NULL REFERENCES identity.users(id),
  amount_shown bigint NOT NULL,
  opened_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (organization_id, id),
  FOREIGN KEY (organization_id, statement_id) REFERENCES finance.tuition_statements
);

---------------------------------------------------------------- quyền và RLS
DO $$ BEGIN
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'vietedu_app') THEN
    CREATE ROLE vietedu_app NOLOGIN NOSUPERUSER NOBYPASSRLS;
  END IF;
END $$;
GRANT USAGE ON SCHEMA identity, learning, finance, bankfeed, platform TO vietedu_app;
GRANT SELECT, INSERT, UPDATE ON ALL TABLES IN SCHEMA identity, learning, finance, bankfeed, platform TO vietedu_app;
GRANT DELETE ON learning.class_teachers, learning.session_teachers, learning.class_schedules,
  identity.membership_branch_scopes, platform.import_rows TO vietedu_app;
REVOKE INSERT, UPDATE ON identity.role_permissions FROM vietedu_app;
REVOKE UPDATE ON learning.consent_records, learning.attendance_changes, finance.tuition_policy_versions,
  finance.session_ledger_entries, finance.adjustments, finance.statement_items, finance.refunds,
  finance.student_credit_entries, finance.payment_allocations, platform.audit_logs, platform.reminder_logs
  FROM vietedu_app;

DO $$ DECLARE t record; BEGIN
  FOR t IN SELECT c.table_schema s, c.table_name n FROM information_schema.columns c
           WHERE c.column_name = 'organization_id' AND c.table_schema IN ('identity','learning','finance','bankfeed','platform')
  LOOP
    EXECUTE format('ALTER TABLE %I.%I ENABLE ROW LEVEL SECURITY', t.s, t.n);
    EXECUTE format('ALTER TABLE %I.%I FORCE ROW LEVEL SECURITY', t.s, t.n);
    EXECUTE format('CREATE POLICY org_isolation ON %I.%I USING (organization_id = platform.current_org())
                    WITH CHECK (organization_id = platform.current_org())', t.s, t.n);
  END LOOP;
END $$;
-- Người dùng thấy được tư cách thành viên và liên kết con của chính mình ở mọi tổ chức (để chọn nơi làm việc).
-- Chỉ khi chưa khai báo tổ chức: PostgreSQL cộng các policy lại, nên thiếu điều kiện này thì transaction của
-- tổ chức A sẽ thấy cả dòng của tổ chức B.
CREATE POLICY own_memberships ON identity.memberships FOR SELECT
  USING (platform.current_org() IS NULL AND user_id = platform.current_user_id());
CREATE POLICY own_links ON learning.guardian_links FOR SELECT
  USING (platform.current_org() IS NULL AND user_id = platform.current_user_id());
ALTER TABLE identity.organizations ENABLE ROW LEVEL SECURITY;
ALTER TABLE identity.organizations FORCE ROW LEVEL SECURITY;
CREATE POLICY org_self ON identity.organizations USING (id = platform.current_org()) WITH CHECK (id = platform.current_org());
CREATE POLICY org_of_user ON identity.organizations FOR SELECT USING (platform.current_org() IS NULL AND (
  EXISTS (SELECT FROM identity.memberships m WHERE m.organization_id = organizations.id AND m.user_id = platform.current_user_id() AND m.status = 'ACTIVE')
  OR EXISTS (SELECT FROM learning.guardian_links g WHERE g.organization_id = organizations.id AND g.user_id = platform.current_user_id() AND g.access_status = 'ACTIVE')));
-- identity.users, auth_sessions, role_permissions là bảng toàn hệ thống, không có RLS:
-- chỉ module identity được truy vấn, và tra cứu link mời sẽ đi qua một hàm SECURITY DEFINER riêng.

---------------------------------------------------------------- đối chiếu: view phải luôn rỗng
CREATE VIEW finance.receivable_mismatches WITH (security_invoker = true) AS
SELECT r.organization_id, r.id, r.adjusted_amount, a.total AS adjustments, r.paid_amount, p.total AS allocations
FROM finance.receivables r
CROSS JOIN LATERAL (SELECT coalesce(sum(amount),0) total FROM finance.adjustments x
  WHERE x.organization_id = r.organization_id AND x.receivable_id = r.id) a
CROSS JOIN LATERAL (SELECT coalesce(sum(amount),0) total FROM finance.payment_allocations x
  WHERE x.organization_id = r.organization_id AND x.receivable_id = r.id) p
WHERE r.adjusted_amount <> a.total OR r.paid_amount <> p.total;
CREATE VIEW finance.payment_mismatches WITH (security_invoker = true) AS
SELECT p.organization_id, p.id, p.refunded_amount, r.total AS refunds
FROM finance.payments p
CROSS JOIN LATERAL (SELECT coalesce(sum(amount),0) total FROM finance.refunds x
  WHERE x.organization_id = p.organization_id AND x.payment_id = p.id) r
WHERE p.refunded_amount <> r.total;
GRANT SELECT ON finance.receivable_mismatches, finance.payment_mismatches TO vietedu_app;
