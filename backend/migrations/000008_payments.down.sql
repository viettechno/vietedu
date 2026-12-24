-- MẤT ngày nhận tiền, tài khoản nhận, người và lý do bỏ hoặc hủy xác nhận của các thanh toán.
DROP INDEX platform.reminder_logs_organization_id_statement_id_idx;
DROP INDEX finance.student_credit_entries_organization_id_payment_id_idx;
DROP INDEX finance.payment_allocations_organization_id_credit_entry_id_idx;
DROP INDEX finance.payments_organization_id_idx;
DROP INDEX finance.payments_organization_id_created_at_idx;
ALTER TABLE finance.payments DROP COLUMN received_on, DROP COLUMN payment_account_id,
  DROP CONSTRAINT closed_has_reason, DROP COLUMN closed_by, DROP COLUMN closed_at, DROP COLUMN closed_reason;
REVOKE UPDATE (status, refunded_amount, bank_transaction_id, confirmed_by, confirmed_at) ON finance.payments FROM vietedu_app;
GRANT UPDATE ON finance.payments TO vietedu_app;
REVOKE UPDATE (active, account_holder) ON finance.payment_accounts FROM vietedu_app;
GRANT UPDATE ON finance.payment_accounts TO vietedu_app;
ALTER TABLE finance.payment_accounts DROP COLUMN created_at;
DROP INDEX finance.one_payment_account;
