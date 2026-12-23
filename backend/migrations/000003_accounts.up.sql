-- Đăng nhập, link gửi qua email, lời mời nhân viên và quyền của từng vai trò trong trung tâm.

---------------------------------------------------------------- quyền của vai trò (PRD mục 4)
-- Code chỉ kiểm tra quyền, không kiểm tra tên vai trò. Quyền có đuôi "_own" chỉ áp dụng cho lớp mình dạy;
-- ai có quyền rộng thì có luôn quyền "_own" tương ứng, để so "không cấp quyền cao hơn quyền của mình" bằng phép tập con.
INSERT INTO identity.role_permissions (role, permission)
SELECT r.role, p.permission
FROM (VALUES
  ('organization.manage',   ARRAY['OWNER']),
  ('staff.manage',          ARRAY['OWNER','ADMIN']),
  ('student.view_own',      ARRAY['OWNER','ADMIN','ACADEMIC','ACCOUNTANT','RECEPTIONIST','TEACHER']),
  ('student.view',          ARRAY['OWNER','ADMIN','ACADEMIC','ACCOUNTANT','RECEPTIONIST']),
  ('student.manage',        ARRAY['OWNER','ADMIN','ACADEMIC','RECEPTIONIST']),
  ('class.view_own',        ARRAY['OWNER','ADMIN','ACADEMIC','ACCOUNTANT','RECEPTIONIST','TEACHER']),
  ('class.view',            ARRAY['OWNER','ADMIN','ACADEMIC','ACCOUNTANT','RECEPTIONIST']),
  ('class.manage',          ARRAY['OWNER','ADMIN','ACADEMIC','RECEPTIONIST']),
  ('attendance.mark_own',   ARRAY['OWNER','ADMIN','ACADEMIC','RECEPTIONIST','TEACHER']),
  ('attendance.view',       ARRAY['OWNER','ADMIN','ACADEMIC','ACCOUNTANT','RECEPTIONIST']),
  ('attendance.mark',       ARRAY['OWNER','ADMIN','ACADEMIC','RECEPTIONIST']),
  ('tuition.manage',        ARRAY['OWNER','ADMIN','ACCOUNTANT']),
  ('payment.record',        ARRAY['OWNER','ADMIN','ACCOUNTANT','RECEPTIONIST']),
  -- Bốn quyền dưới, quản trị chỉ có khi chủ ủy quyền (memberships.extra_permissions)
  ('payment.confirm',       ARRAY['OWNER','ACCOUNTANT']),
  ('payment.refund',        ARRAY['OWNER','ACCOUNTANT']),
  ('expense.manage',        ARRAY['OWNER','ACCOUNTANT']),
  ('finance.report',        ARRAY['OWNER','ACCOUNTANT'])
) p(permission, roles) CROSS JOIN LATERAL unnest(p.roles) r(role);

---------------------------------------------------------------- link gửi qua email
-- Bảng toàn hệ thống như auth_sessions: chỉ module identity truy vấn. Chỉ lưu hash của token.
CREATE TABLE identity.email_tokens (
  token_hash bytea PRIMARY KEY,
  user_id uuid NOT NULL REFERENCES identity.users(id),
  purpose text NOT NULL CHECK (purpose IN ('VERIFY_EMAIL','RESET_PASSWORD')),
  created_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL CHECK (expires_at > created_at),
  used_at timestamptz
);
CREATE INDEX ON identity.email_tokens (user_id, purpose);
GRANT SELECT, INSERT, UPDATE (used_at) ON identity.email_tokens TO vietedu_app;

---------------------------------------------------------------- lời mời nhân viên
CREATE TABLE identity.invitations (
  organization_id uuid NOT NULL REFERENCES identity.organizations(id),
  id uuid NOT NULL DEFAULT uuidv7(),
  email text NOT NULL CHECK (email = lower(email)),
  role text NOT NULL CHECK (role IN ('ADMIN','ACADEMIC','ACCOUNTANT','RECEPTIONIST','TEACHER')),  -- không mời thêm chủ
  token_hash bytea NOT NULL UNIQUE,
  invited_by uuid NOT NULL REFERENCES identity.users(id),
  created_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL CHECK (expires_at > created_at),
  accepted_at timestamptz,
  accepted_by uuid REFERENCES identity.users(id),
  revoked_at timestamptz,
  PRIMARY KEY (organization_id, id),
  CHECK ((accepted_at IS NULL) = (accepted_by IS NULL)),
  CHECK (accepted_at IS NULL OR revoked_at IS NULL)
);
-- Mời lại cùng một email thì link cũ hết tác dụng
CREATE UNIQUE INDEX one_open_invitation ON identity.invitations (organization_id, email)
  WHERE accepted_at IS NULL AND revoked_at IS NULL;
ALTER TABLE identity.invitations ENABLE ROW LEVEL SECURITY;
ALTER TABLE identity.invitations FORCE ROW LEVEL SECURITY;
CREATE POLICY org_isolation ON identity.invitations TO vietedu_app
  USING (organization_id = platform.current_org()) WITH CHECK (organization_id = platform.current_org());
GRANT SELECT, INSERT, UPDATE (accepted_at, accepted_by, revoked_at) ON identity.invitations TO vietedu_app;

-- Người mở link chưa thuộc tổ chức nào, nên chỉ hàm này được tìm lời mời bằng token.
-- Chủ schema cũng chịu RLS (FORCE), nên cần policy đọc riêng cho chủ schema; vietedu_app không nhận policy này.
DO $$ BEGIN
  EXECUTE format('CREATE POLICY find_by_token ON identity.invitations FOR SELECT TO %I USING (true)', current_user);
  EXECUTE format('CREATE POLICY find_by_token ON identity.organizations FOR SELECT TO %I USING (true)', current_user);
END $$;
CREATE FUNCTION identity.find_invitation(token bytea)
  RETURNS TABLE (organization_id uuid, id uuid, organization_name text, email text, role text)
  LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  SELECT i.organization_id, i.id, o.name, i.email, i.role
  FROM identity.invitations i JOIN identity.organizations o ON o.id = i.organization_id
  WHERE i.token_hash = token AND i.accepted_at IS NULL AND i.revoked_at IS NULL
    AND i.expires_at > now() AND o.suspended_at IS NULL
$$;
REVOKE ALL ON FUNCTION identity.find_invitation(bytea) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION identity.find_invitation(bytea) TO vietedu_app;
