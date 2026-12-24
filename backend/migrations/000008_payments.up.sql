-- Thu tiền: phần còn thiếu so với các bảng finance của 000001.

---------------------------------------------------------------- tài khoản nhận tiền
-- Mỗi chi nhánh, hoặc cả tổ chức, dùng một tài khoản một lúc. Đổi tài khoản thì dòng cũ còn lại với active = false.
CREATE UNIQUE INDEX one_payment_account ON finance.payment_accounts
  (organization_id, coalesce(branch_id, '00000000-0000-0000-0000-000000000000')) WHERE active;
ALTER TABLE finance.payment_accounts ADD COLUMN created_at timestamptz NOT NULL DEFAULT now();
REVOKE UPDATE ON finance.payment_accounts FROM vietedu_app;
GRANT UPDATE (active, account_holder) ON finance.payment_accounts TO vietedu_app;

---------------------------------------------------------------- thanh toán
ALTER TABLE finance.payments
  ADD COLUMN received_on date NOT NULL DEFAULT (now() AT TIME ZONE 'Asia/Ho_Chi_Minh')::date,   -- ngày nhận tiền, có thể trước ngày ghi
  ADD COLUMN payment_account_id uuid,       -- tài khoản nhận khoản chuyển tiền; trống khi không biết chắc: tổ chức từng đổi tài khoản, hoặc nhận tiền trước khi khai báo tài khoản
  ADD COLUMN closed_by uuid REFERENCES identity.users(id),   -- người bỏ khoản chờ, hoặc hủy xác nhận
  ADD COLUMN closed_at timestamptz,
  ADD COLUMN closed_reason text,
  ADD FOREIGN KEY (organization_id, payment_account_id) REFERENCES finance.payment_accounts,
  ADD CONSTRAINT closed_has_reason CHECK (
    num_nonnulls(closed_by, closed_at, closed_reason) = CASE WHEN status IN ('REJECTED','REVERSED') THEN 3 ELSE 0 END) NOT VALID;   -- NOT VALID: lùi rồi chạy lại thì khoản cũ đã mất người và lý do hủy
CREATE INDEX ON finance.payments (organization_id, created_at);
CREATE INDEX ON finance.payments (organization_id) WHERE status = 'PENDING';
-- Số tiền, học sinh và người ghi không sửa được; ghi nhầm thì hủy rồi ghi khoản khác.
REVOKE UPDATE ON finance.payments FROM vietedu_app;
GRANT UPDATE (status, refunded_amount, bank_transaction_id, confirmed_by, confirmed_at, closed_by, closed_at, closed_reason)
  ON finance.payments TO vietedu_app;

CREATE INDEX ON finance.payment_allocations (organization_id, credit_entry_id) WHERE credit_entry_id IS NOT NULL;
CREATE INDEX ON finance.student_credit_entries (organization_id, payment_id) WHERE payment_id IS NOT NULL;
CREATE INDEX ON platform.reminder_logs (organization_id, statement_id);
