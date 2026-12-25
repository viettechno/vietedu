-- Một nhân viên đã có mật khẩu và một người còn chờ link thiết lập, để thử lùi rồi chạy lại migration 11.
INSERT INTO ops.staff_users (email, display_name, password_hash) VALUES
  ('da@example.test', 'Da', 'x'), ('cho@example.test', 'Cho', NULL);
INSERT INTO ops.staff_links (token_hash, staff_id, expires_at)
  SELECT '\x01', id, now() + interval '1 day' FROM ops.staff_users WHERE password_hash IS NULL;

-- Trên máy chủ, chủ schema không phải superuser.
CREATE ROLE plain_owner;
GRANT CREATE, USAGE ON SCHEMA ops TO plain_owner;
ALTER TABLE ops.staff_users OWNER TO plain_owner;
ALTER TABLE ops.staff_links OWNER TO plain_owner;
ALTER FUNCTION ops.keep_one_superuser() OWNER TO plain_owner;
