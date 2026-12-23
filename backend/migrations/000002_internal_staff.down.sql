-- XÓA mọi tài khoản, phân quyền và nhật ký nội bộ. Role vietedu_ops thuộc cả cụm PostgreSQL nên không xóa ở đây.
DO $$ DECLARE p record; BEGIN
  FOR p IN SELECT schemaname s, tablename t, policyname n FROM pg_policies
           WHERE schemaname IN ('identity','learning','finance','bankfeed','platform')
  LOOP
    IF p.n LIKE 'ops\_%' THEN
      EXECUTE format('DROP POLICY %I ON %I.%I', p.n, p.s, p.t);
    ELSE
      EXECUTE format('ALTER POLICY %I ON %I.%I TO PUBLIC', p.n, p.s, p.t);
    END IF;
  END LOOP;
END $$;
REVOKE SELECT (organization_id, id, home_branch_id, code, full_name, processing_stopped_at, archived_at)
  ON learning.students FROM vietedu_ops;
REVOKE UPDATE (suspended_at) ON identity.organizations FROM vietedu_ops;
REVOKE ALL ON ALL TABLES IN SCHEMA identity, learning, finance FROM vietedu_ops;
REVOKE USAGE ON SCHEMA identity, learning, finance FROM vietedu_ops;

DROP SCHEMA ops CASCADE;
ALTER TABLE identity.organizations DROP COLUMN suspended_at;
REVOKE INSERT (id, kind, name, enrollment_needs_approval, package_low_threshold, auto_confirm_bank),
  UPDATE (kind, name, enrollment_needs_approval, package_low_threshold, auto_confirm_bank) ON identity.organizations FROM vietedu_app;
GRANT INSERT, UPDATE ON identity.organizations TO vietedu_app;
