-- Hai tổ chức của một chủ và một tổ chức chưa có chủ, tạo trước khi có gói dịch vụ.
INSERT INTO identity.users (id, email, display_name) VALUES ('00000000-0000-0000-0000-0000000000a1', 'chu@example.test', 'Chu');
INSERT INTO identity.organizations (id, kind, name, created_at) VALUES
  ('00000000-0000-0000-0000-000000000001', 'CENTER', 'Dau', '2026-01-01'),
  ('00000000-0000-0000-0000-000000000002', 'CENTER', 'Sau', '2026-02-01'),
  ('00000000-0000-0000-0000-000000000003', 'CENTER', 'Khong chu', '2026-03-01');
INSERT INTO identity.memberships (organization_id, user_id, role)
  SELECT id, '00000000-0000-0000-0000-0000000000a1', 'OWNER' FROM identity.organizations WHERE name <> 'Khong chu';

-- Trên máy chủ, chủ schema không phải superuser.
CREATE ROLE plain_owner;
GRANT USAGE ON SCHEMA identity, platform TO plain_owner;
DO $$ BEGIN EXECUTE format('GRANT CREATE ON DATABASE %I TO plain_owner', current_database()); END $$;
ALTER TABLE identity.organizations OWNER TO plain_owner;
ALTER TABLE identity.memberships OWNER TO plain_owner;
ALTER TABLE identity.role_permissions OWNER TO plain_owner;
ALTER TABLE identity.users OWNER TO plain_owner;
ALTER SCHEMA subscription OWNER TO plain_owner;
