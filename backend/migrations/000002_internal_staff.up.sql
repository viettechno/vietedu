-- Phân quyền cho nhân viên nội bộ VietClass, theo thiết kế kỹ thuật mục 3.
-- "Nhân viên nội bộ" là người của công ty VietClass, tách hẳn khỏi nhân viên trung tâm (identity.memberships).
-- Hai role database tách nhau: vietedu_app phục vụ trung tâm và phụ huynh, vietedu_ops phục vụ trang quản trị nội bộ.
-- Role đăng nhập của trang quản trị nội bộ KHÔNG được là thành viên của vietedu_app.

CREATE SCHEMA ops;

DO $$ BEGIN
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'vietedu_ops') THEN
    CREATE ROLE vietedu_ops NOLOGIN NOSUPERUSER NOBYPASSRLS;
  END IF;
END $$;

---------------------------------------------------------------- tài khoản, vai trò, quyền
CREATE TABLE ops.staff_users (              -- không dùng chung với identity.users
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  email text NOT NULL,
  display_name text NOT NULL,
  password_hash text NOT NULL,
  totp_secret_encrypted bytea,              -- xác thực hai lớp
  totp_confirmed_at timestamptz,
  disabled_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX staff_users_email ON ops.staff_users (lower(email));

CREATE TABLE ops.staff_sessions (
  token_hash bytea PRIMARY KEY,
  staff_id uuid NOT NULL REFERENCES ops.staff_users(id),
  created_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL,
  revoked_at timestamptz
);

CREATE TABLE ops.permissions (              -- danh mục quyền, chỉ migration được sửa vì code phải hiểu từng mã
  code text PRIMARY KEY,
  description text NOT NULL
);
CREATE TABLE ops.roles (                    -- vai trò: quản trị hệ thống tự tạo và chỉnh được
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  code text NOT NULL UNIQUE,
  name text NOT NULL,
  is_superuser boolean NOT NULL DEFAULT false   -- có mọi quyền, kể cả quyền thêm sau này
);
CREATE UNIQUE INDEX one_superuser_role ON ops.roles (is_superuser) WHERE is_superuser;
CREATE TABLE ops.role_permissions (
  role_id uuid NOT NULL REFERENCES ops.roles(id),
  permission text NOT NULL REFERENCES ops.permissions(code),
  PRIMARY KEY (role_id, permission)
);
-- Chuỗi phân quyền: quyền -> vai trò -> nhóm -> nhân viên. Nhân viên chỉ có vai trò thông qua nhóm.
-- Quyền của một người là tổng các quyền từ mọi nhóm; không có quyền "cấm".
CREATE TABLE ops.groups (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  name text NOT NULL UNIQUE,
  description text
);
CREATE TABLE ops.group_roles (
  group_id uuid NOT NULL REFERENCES ops.groups(id),
  role_id uuid NOT NULL REFERENCES ops.roles(id),
  granted_by uuid REFERENCES ops.staff_users(id),   -- NULL = tạo bằng migration hoặc lệnh trên server
  granted_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (group_id, role_id)
);
CREATE TABLE ops.group_members (
  group_id uuid NOT NULL REFERENCES ops.groups(id),
  staff_id uuid NOT NULL REFERENCES ops.staff_users(id),
  granted_by uuid REFERENCES ops.staff_users(id),
  granted_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (group_id, staff_id)
);
CREATE INDEX ON ops.group_members (staff_id);

INSERT INTO ops.permissions VALUES
  ('staff.manage','Tạo, sửa và khóa nhân viên nội bộ'),
  ('role.manage','Tạo vai trò và chỉnh quyền của vai trò'),
  ('group.manage','Tạo nhóm, gán nhân viên và vai trò vào nhóm'),
  ('organization.view','Xem danh sách tổ chức, không gồm dữ liệu học sinh'),
  ('organization.suspend','Tạm khóa và mở lại tổ chức'),
  ('support.view_learning','Mở phiên xem lớp, lịch, điểm danh của một tổ chức'),
  ('support.view_finance','Mở phiên xem học phí, thanh toán của một tổ chức'),
  ('subscription.manage','Bật gói dịch vụ và ghi nhận khách trả tiền cho VietClass'),
  ('lead.manage','Quản lý khách tiềm năng'),
  ('system.monitor','Xem tình trạng hệ thống và tác vụ nền'),
  ('audit.view','Xem nhật ký nội bộ');
INSERT INTO ops.roles (code, name, is_superuser) VALUES
  ('SYSTEM_ADMIN','Quản trị hệ thống', true),
  ('SUPPORT','Hỗ trợ khách hàng', false),
  ('ACCOUNTANT','Kế toán nội bộ', false),
  ('SALES','Kinh doanh và marketing', false),
  ('ENGINEER','Kỹ thuật', false);
INSERT INTO ops.role_permissions
  SELECT r.id, p.permission FROM ops.roles r JOIN (VALUES
    ('SUPPORT','organization.view'), ('SUPPORT','support.view_learning'), ('SUPPORT','support.view_finance'),
    ('ACCOUNTANT','organization.view'), ('ACCOUNTANT','subscription.manage'),
    ('SALES','organization.view'), ('SALES','lead.manage'),
    ('ENGINEER','organization.view'), ('ENGINEER','system.monitor')
  ) p(role, permission) ON p.role = r.code;
-- Bản dùng thử có hai nhóm. Người quản trị đầu tiên được thêm bằng lệnh trên server.
INSERT INTO ops.groups (name) VALUES ('Quản trị hệ thống'), ('Hỗ trợ khách hàng');
INSERT INTO ops.group_roles (group_id, role_id)
  SELECT g.id, r.id FROM ops.groups g JOIN ops.roles r ON r.name = g.name;

---------------------------------------------------------------- phiên truy cập dữ liệu trung tâm
CREATE TABLE ops.support_access (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  staff_id uuid NOT NULL REFERENCES ops.staff_users(id),
  organization_id uuid NOT NULL REFERENCES identity.organizations(id),
  scope text NOT NULL CHECK (scope IN ('LEARNING','FINANCE')),   -- cần cả hai thì mở hai phiên
  reason text NOT NULL CHECK (length(btrim(reason)) >= 10),
  opened_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL,
  closed_at timestamptz,
  UNIQUE (id, staff_id, organization_id),   -- để nhật ký buộc được đúng phiên
  CHECK (expires_at > opened_at AND expires_at <= opened_at + interval '60 minutes')
);
-- Giờ đóng phiên lấy theo đồng hồ của server, người đóng không tự khai được
CREATE FUNCTION ops.stamp_closed_at() RETURNS trigger LANGUAGE plpgsql
  AS $$ BEGIN NEW.closed_at := clock_timestamp(); RETURN NEW; END $$;
CREATE TRIGGER stamp_closed_at BEFORE UPDATE OF closed_at ON ops.support_access
  FOR EACH ROW WHEN (NEW.closed_at IS NOT NULL) EXECUTE FUNCTION ops.stamp_closed_at();
CREATE INDEX ON ops.support_access (organization_id, opened_at);
CREATE INDEX ON ops.support_access (staff_id, expires_at);

CREATE TABLE ops.audit_logs (               -- chỉ thêm, quản trị hệ thống cũng không sửa hay xóa được
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  staff_id uuid REFERENCES ops.staff_users(id),
  support_access_id uuid,                   -- phiên của chính nhân viên đó, đúng trung tâm đó
  organization_id uuid REFERENCES identity.organizations(id),
  action text NOT NULL,
  entity_type text, entity_id uuid,
  details jsonb,
  request_id text,
  created_at timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (support_access_id, staff_id, organization_id) REFERENCES ops.support_access (id, staff_id, organization_id),
  CHECK (support_access_id IS NULL OR (staff_id IS NOT NULL AND organization_id IS NOT NULL))
);
CREATE INDEX ON ops.audit_logs (organization_id, created_at);
CREATE INDEX ON ops.audit_logs (staff_id, created_at);

ALTER TABLE identity.organizations ADD COLUMN suspended_at timestamptz;

---------------------------------------------------------------- kiểm tra quyền trong database
CREATE FUNCTION ops.current_staff() RETURNS uuid LANGUAGE sql STABLE
  AS $$ SELECT nullif(current_setting('app.staff_id', true), '')::uuid $$;

CREATE FUNCTION ops.has_permission(staff uuid, perm text) RETURNS boolean
  LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  SELECT EXISTS (
    SELECT FROM ops.staff_users u
    JOIN ops.group_members gm ON gm.staff_id = u.id
    JOIN ops.group_roles gr ON gr.group_id = gm.group_id
    JOIN ops.roles r ON r.id = gr.role_id
    WHERE u.id = staff AND u.disabled_at IS NULL
      AND (r.is_superuser OR EXISTS (SELECT FROM ops.role_permissions rp WHERE rp.role_id = r.id AND rp.permission = perm)))
$$;

-- Người thao tác có đủ mọi quyền của vai trò này không. Vai trò toàn quyền chỉ người toàn quyền mới gán được.
CREATE FUNCTION ops.is_superuser(staff uuid) RETURNS boolean
  LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  SELECT EXISTS (SELECT FROM ops.staff_users u
    JOIN ops.group_members gm ON gm.staff_id = u.id
    JOIN ops.group_roles gr ON gr.group_id = gm.group_id
    JOIN ops.roles r ON r.id = gr.role_id
    WHERE u.id = staff AND u.disabled_at IS NULL AND r.is_superuser)
$$;
CREATE FUNCTION ops.covers_role(actor uuid, role uuid) RETURNS boolean
  LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  SELECT ops.is_superuser(actor) OR (
    NOT EXISTS (SELECT FROM ops.roles r WHERE r.id = role AND r.is_superuser)
    AND NOT EXISTS (SELECT FROM ops.role_permissions rp WHERE rp.role_id = role AND NOT ops.has_permission(actor, rp.permission)))
$$;
CREATE FUNCTION ops.covers_group(actor uuid, grp uuid) RETURNS boolean
  LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  SELECT NOT EXISTS (SELECT FROM ops.group_roles gr WHERE gr.group_id = grp AND NOT ops.covers_role(actor, gr.role_id))
$$;
CREATE FUNCTION ops.covers_staff(actor uuid, target uuid) RETURNS boolean
  LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  SELECT NOT EXISTS (SELECT FROM ops.group_members gm WHERE gm.staff_id = target AND NOT ops.covers_group(actor, gm.group_id))
$$;

-- Luôn còn ít nhất một quản trị hệ thống đang hoạt động. Khóa để hai người không cùng gỡ nhau một lúc.
CREATE FUNCTION ops.keep_one_superuser() RETURNS trigger
  LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
  PERFORM pg_advisory_xact_lock(hashtext('ops.keep_one_superuser'));
  IF NOT EXISTS (SELECT FROM ops.staff_users u WHERE ops.is_superuser(u.id)) THEN
    RAISE EXCEPTION 'phải còn ít nhất một quản trị hệ thống đang hoạt động' USING ERRCODE = '23514';
  END IF;
  RETURN NULL;
END $$;
CREATE TRIGGER keep_one_superuser AFTER DELETE ON ops.group_members FOR EACH STATEMENT EXECUTE FUNCTION ops.keep_one_superuser();
CREATE TRIGGER keep_one_superuser AFTER DELETE ON ops.group_roles FOR EACH STATEMENT EXECUTE FUNCTION ops.keep_one_superuser();
CREATE TRIGGER keep_one_superuser AFTER UPDATE OF disabled_at ON ops.staff_users FOR EACH STATEMENT EXECUTE FUNCTION ops.keep_one_superuser();

-- Khóa nhân viên thì kết thúc luôn các phiên, để mở khóa lại không làm phiên cũ (có thể đã lộ) sống lại
CREATE FUNCTION ops.end_sessions() RETURNS trigger
  LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
  UPDATE ops.staff_sessions SET revoked_at = clock_timestamp() WHERE staff_id = NEW.id AND revoked_at IS NULL;
  UPDATE ops.support_access SET closed_at = clock_timestamp()
    WHERE staff_id = NEW.id AND closed_at IS NULL AND expires_at > clock_timestamp();
  RETURN NULL;
END $$;
CREATE TRIGGER end_sessions AFTER UPDATE OF disabled_at ON ops.staff_users
  FOR EACH ROW WHEN (NEW.disabled_at IS NOT NULL) EXECUTE FUNCTION ops.end_sessions();

-- Tổ chức mà nhân viên hiện tại đang được xem theo phạm vi. Hết hạn, đóng phiên, khóa nhân viên
-- hoặc gỡ quyền đều có hiệu lực ngay ở câu truy vấn kế tiếp.
CREATE FUNCTION ops.open_orgs(want text) RETURNS SETOF uuid
  LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  SELECT a.organization_id FROM ops.support_access a
  WHERE a.staff_id = ops.current_staff() AND a.scope = want
    AND a.closed_at IS NULL AND clock_timestamp() < a.expires_at
    AND ops.has_permission(a.staff_id, CASE want WHEN 'LEARNING' THEN 'support.view_learning' ELSE 'support.view_finance' END)
$$;
-- Chủ trung tâm xem được ai của VietClass đã mở dữ liệu của mình, khi nào và vì sao
CREATE FUNCTION ops.support_history() RETURNS TABLE (
    id uuid, staff_name text, scope text, reason text, opened_at timestamptz, expires_at timestamptz, closed_at timestamptz)
  LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  SELECT a.id, u.display_name, a.scope, a.reason, a.opened_at, a.expires_at, a.closed_at
  FROM ops.support_access a JOIN ops.staff_users u ON u.id = a.staff_id
  WHERE a.organization_id = platform.current_org()
$$;
REVOKE ALL ON ALL FUNCTIONS IN SCHEMA ops FROM PUBLIC;
GRANT EXECUTE ON FUNCTION ops.support_history() TO vietedu_app;
GRANT EXECUTE ON FUNCTION ops.current_staff(), ops.has_permission(uuid, text), ops.open_orgs(text), ops.is_superuser(uuid),
  ops.covers_role(uuid, uuid), ops.covers_group(uuid, uuid), ops.covers_staff(uuid, uuid) TO vietedu_ops;

---------------------------------------------------------------- quyền trên bảng nội bộ
GRANT USAGE ON SCHEMA ops TO vietedu_ops, vietedu_app;
GRANT SELECT ON ops.staff_users, ops.staff_sessions TO vietedu_ops;
GRANT INSERT (id, email, display_name, password_hash) ON ops.staff_users TO vietedu_ops;
GRANT INSERT (token_hash, staff_id, expires_at) ON ops.staff_sessions TO vietedu_ops;
GRANT UPDATE (email, display_name, password_hash, totp_secret_encrypted, totp_confirmed_at, disabled_at) ON ops.staff_users TO vietedu_ops;
GRANT UPDATE (revoked_at) ON ops.staff_sessions TO vietedu_ops;
GRANT SELECT ON ops.permissions TO vietedu_ops;
GRANT SELECT, INSERT, DELETE ON ops.role_permissions TO vietedu_ops;
GRANT SELECT, DELETE ON ops.group_roles, ops.group_members TO vietedu_ops;
GRANT INSERT (group_id, role_id, granted_by) ON ops.group_roles TO vietedu_ops;      -- giờ gán lấy theo server
GRANT INSERT (group_id, staff_id, granted_by) ON ops.group_members TO vietedu_ops;
GRANT SELECT, INSERT, UPDATE (name, description) ON ops.groups TO vietedu_ops;
GRANT SELECT ON ops.roles TO vietedu_ops;
GRANT INSERT (id, code, name), UPDATE (name) ON ops.roles TO vietedu_ops;   -- không tự tạo được vai trò toàn quyền
GRANT SELECT ON ops.support_access, ops.audit_logs TO vietedu_ops;
GRANT INSERT (id, staff_id, organization_id, scope, reason, expires_at) ON ops.support_access TO vietedu_ops;  -- không lùi được opened_at
GRANT UPDATE (closed_at) ON ops.support_access TO vietedu_ops;
GRANT INSERT (id, staff_id, support_access_id, organization_id, action, entity_type, entity_id, details, request_id)
  ON ops.audit_logs TO vietedu_ops;        -- không lùi được created_at

-- Chặn leo quyền ngay trong database: không cấp, gỡ hoặc sửa thứ cao hơn quyền của chính mình
DO $$ DECLARE t text; BEGIN
  FOREACH t IN ARRAY ARRAY['staff_users','staff_sessions','roles','role_permissions','groups','group_roles','group_members'] LOOP
    EXECUTE format('ALTER TABLE ops.%I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('CREATE POLICY read_all ON ops.%I FOR SELECT TO vietedu_ops USING (true)', t);
  END LOOP;
END $$;
CREATE POLICY add ON ops.staff_users FOR INSERT TO vietedu_ops WITH CHECK (ops.has_permission(ops.current_staff(), 'staff.manage'));
CREATE POLICY edit ON ops.staff_users FOR UPDATE TO vietedu_ops USING (   -- gồm cả đặt lại mật khẩu
  (id = ops.current_staff() AND disabled_at IS NULL)
  OR (ops.has_permission(ops.current_staff(), 'staff.manage') AND ops.covers_staff(ops.current_staff(), id)))
  WITH CHECK (true);
-- Lúc đăng nhập chưa có app.staff_id. Đã đăng nhập thì không tạo được phiên cho người khác, và phiên đã thu hồi không mở lại được.
CREATE POLICY add ON ops.staff_sessions FOR INSERT TO vietedu_ops WITH CHECK (
  ops.current_staff() IS NULL OR staff_id = ops.current_staff());
CREATE POLICY revoke ON ops.staff_sessions FOR UPDATE TO vietedu_ops USING (
  revoked_at IS NULL AND (staff_id = ops.current_staff()
    OR (ops.has_permission(ops.current_staff(), 'staff.manage') AND ops.covers_staff(ops.current_staff(), staff_id))))
  WITH CHECK (revoked_at IS NOT NULL);
CREATE POLICY add ON ops.roles FOR INSERT TO vietedu_ops WITH CHECK (ops.has_permission(ops.current_staff(), 'role.manage'));
CREATE POLICY edit ON ops.roles FOR UPDATE TO vietedu_ops USING (
  ops.has_permission(ops.current_staff(), 'role.manage') AND ops.covers_role(ops.current_staff(), id));
CREATE POLICY add ON ops.role_permissions FOR INSERT TO vietedu_ops WITH CHECK (
  ops.has_permission(ops.current_staff(), 'role.manage') AND ops.has_permission(ops.current_staff(), permission)
  AND ops.covers_role(ops.current_staff(), role_id));
CREATE POLICY remove ON ops.role_permissions FOR DELETE TO vietedu_ops USING (
  ops.has_permission(ops.current_staff(), 'role.manage') AND ops.has_permission(ops.current_staff(), permission)
  AND ops.covers_role(ops.current_staff(), role_id));
CREATE POLICY add ON ops.groups FOR INSERT TO vietedu_ops WITH CHECK (ops.has_permission(ops.current_staff(), 'group.manage'));
CREATE POLICY edit ON ops.groups FOR UPDATE TO vietedu_ops USING (
  ops.has_permission(ops.current_staff(), 'group.manage') AND ops.covers_group(ops.current_staff(), id));
CREATE POLICY add ON ops.group_roles FOR INSERT TO vietedu_ops WITH CHECK (
  granted_by = ops.current_staff() AND ops.has_permission(ops.current_staff(), 'group.manage')
  AND ops.covers_role(ops.current_staff(), role_id) AND ops.covers_group(ops.current_staff(), group_id));
CREATE POLICY remove ON ops.group_roles FOR DELETE TO vietedu_ops USING (
  ops.has_permission(ops.current_staff(), 'group.manage')
  AND ops.covers_role(ops.current_staff(), role_id) AND ops.covers_group(ops.current_staff(), group_id));
CREATE POLICY add ON ops.group_members FOR INSERT TO vietedu_ops WITH CHECK (
  granted_by = ops.current_staff() AND ops.has_permission(ops.current_staff(), 'group.manage') AND ops.covers_group(ops.current_staff(), group_id));
CREATE POLICY remove ON ops.group_members FOR DELETE TO vietedu_ops USING (
  ops.has_permission(ops.current_staff(), 'group.manage') AND ops.covers_group(ops.current_staff(), group_id));

ALTER TABLE ops.support_access ENABLE ROW LEVEL SECURITY;
CREATE POLICY staff_read ON ops.support_access FOR SELECT TO vietedu_ops USING (staff_id = ops.current_staff()
  OR ops.has_permission(ops.current_staff(), 'audit.view') OR ops.has_permission(ops.current_staff(), 'staff.manage'));
CREATE POLICY staff_open ON ops.support_access FOR INSERT TO vietedu_ops WITH CHECK (
  staff_id = ops.current_staff()
  AND ops.has_permission(staff_id, CASE scope WHEN 'LEARNING' THEN 'support.view_learning' ELSE 'support.view_finance' END));
CREATE POLICY staff_close ON ops.support_access FOR UPDATE TO vietedu_ops
  USING (closed_at IS NULL AND (staff_id = ops.current_staff()
    OR (ops.has_permission(ops.current_staff(), 'staff.manage') AND ops.covers_staff(ops.current_staff(), staff_id))))
  WITH CHECK (closed_at IS NOT NULL);      -- đã đóng thì không mở lại được

-- Không ghi nhật ký thay người khác được. NULL dành cho lúc chưa đăng nhập, ví dụ nhập sai mật khẩu.
ALTER TABLE ops.audit_logs ENABLE ROW LEVEL SECURITY;
CREATE POLICY staff_read ON ops.audit_logs FOR SELECT TO vietedu_ops USING (ops.has_permission(ops.current_staff(), 'audit.view'));
CREATE POLICY staff_write ON ops.audit_logs FOR INSERT TO vietedu_ops WITH CHECK (staff_id IS NOT DISTINCT FROM ops.current_staff());

---------------------------------------------------------------- lớp cô lập dữ liệu hiện có
-- Các policy cũ áp dụng cho mọi role. Giới hạn lại cho vietedu_app (và chủ bảng, để chạy migration),
-- nếu không vietedu_ops chỉ cần đặt app.org_id là vượt qua được phiên truy cập.
DO $$ DECLARE p record; BEGIN
  FOR p IN SELECT schemaname s, tablename t, policyname n FROM pg_policies
           WHERE schemaname IN ('identity','learning','finance','bankfeed','platform')
  LOOP
    EXECUTE format('ALTER POLICY %I ON %I.%I TO vietedu_app, %I', p.n, p.s, p.t, current_user);
  END LOOP;
END $$;

GRANT USAGE ON SCHEMA identity, learning, finance TO vietedu_ops;
GRANT SELECT ON identity.organizations TO vietedu_ops;
GRANT UPDATE (suspended_at) ON identity.organizations TO vietedu_ops;
-- Trung tâm bị tạm khóa không tự mở lại được
REVOKE INSERT, UPDATE ON identity.organizations FROM vietedu_app;
GRANT INSERT (id, kind, name, enrollment_needs_approval, package_low_threshold, auto_confirm_bank),
  UPDATE (kind, name, enrollment_needs_approval, package_low_threshold, auto_confirm_bank) ON identity.organizations TO vietedu_app;
CREATE POLICY ops_list ON identity.organizations FOR SELECT TO vietedu_ops
  USING (ops.has_permission(ops.current_staff(), 'organization.view')
    OR ops.has_permission(ops.current_staff(), 'organization.suspend'));   -- muốn khóa thì phải thấy được
CREATE POLICY ops_suspend ON identity.organizations FOR UPDATE TO vietedu_ops
  USING (ops.has_permission(ops.current_staff(), 'organization.suspend'));

-- Chỉ đọc, chỉ khi có phiên đang mở. Danh sách bảng liệt kê rõ: bảng thêm sau này mặc định bị chặn.
DO $$ DECLARE t text; BEGIN
  FOREACH t IN ARRAY ARRAY['subjects','courses','classes','class_schedules','class_teachers','enrollments',
      'enrollment_pauses','class_sessions','session_teachers','attendance_records','attendance_changes'] LOOP
    IF t <> 'enrollments' THEN
      EXECUTE format('GRANT SELECT ON learning.%I TO vietedu_ops', t);
    END IF;
    EXECUTE format('CREATE POLICY ops_support ON learning.%I FOR SELECT TO vietedu_ops
      USING (organization_id IN (SELECT ops.open_orgs(''LEARNING'')))', t);
  END LOOP;
  FOREACH t IN ARRAY ARRAY['tuition_policies','tuition_policy_versions','billing_periods','session_packages',
      'session_ledger_entries','receivables','adjustments','tuition_statements','statement_items','payments',
      'refunds','student_credit_entries','payment_allocations'] LOOP
    EXECUTE format('GRANT SELECT ON finance.%I TO vietedu_ops', t);
    EXECUTE format('CREATE POLICY ops_support ON finance.%I FOR SELECT TO vietedu_ops
      USING (organization_id IN (SELECT ops.open_orgs(''FINANCE'')))', t);
  END LOOP;
END $$;
-- Ghi danh: mức giảm học phí và lý do không thuộc phạm vi lớp học
GRANT SELECT (organization_id, id, class_id, student_id, status, starts_on, ends_on) ON learning.enrollments TO vietedu_ops;
-- Học sinh: chỉ mã và tên, không có ngày sinh, địa chỉ. Hỗ trợ học phí cũng cần tên để tìm đúng em.
GRANT SELECT (organization_id, id, home_branch_id, code, full_name, processing_stopped_at, archived_at)
  ON learning.students TO vietedu_ops;
CREATE POLICY ops_support ON learning.students FOR SELECT TO vietedu_ops USING (
  organization_id IN (SELECT ops.open_orgs('LEARNING')) OR organization_id IN (SELECT ops.open_orgs('FINANCE')));
-- Không cấp cho vietedu_ops: identity.users, auth_sessions, guardians, guardian_links, payment_accounts,
-- bank_transactions, import_rows và platform.audit_logs.
