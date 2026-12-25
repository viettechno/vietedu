-- Đăng nhập của nhân viên nội bộ VietClass: link thiết lập tài khoản và chống dùng lại mã hai lớp.

-- Tài khoản mới chưa có mật khẩu cho tới khi chủ tài khoản mở link thiết lập.
ALTER TABLE ops.staff_users ALTER COLUMN password_hash DROP NOT NULL;
-- Khoảng 30 giây của mã hai lớp dùng gần nhất. Mã của khoảng đó trở về trước không dùng lại được.
ALTER TABLE ops.staff_users ADD COLUMN totp_last_step bigint;
GRANT UPDATE (totp_last_step) ON ops.staff_users TO vietedu_ops;

-- Link dùng một lần để đặt mật khẩu và mã hai lớp, cho người mới hoặc người mất mật khẩu, mất điện thoại.
CREATE TABLE ops.staff_links (
  token_hash bytea PRIMARY KEY,
  staff_id uuid NOT NULL REFERENCES ops.staff_users(id),
  created_by uuid REFERENCES ops.staff_users(id),   -- NULL = tạo bằng lệnh trên server
  -- Mã hai lớp đang hiện ở trang thiết lập. Đổi mỗi lần mở link, nên người tạo link có mở trước cũng không giữ được mã.
  totp_secret_encrypted bytea,
  created_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL,
  ended_at timestamptz                              -- đã dùng, hoặc đã bị link mới thay
);
CREATE INDEX ON ops.staff_links (staff_id) WHERE ended_at IS NULL;

GRANT SELECT ON ops.staff_links TO vietedu_ops;
GRANT INSERT (token_hash, staff_id, created_by, expires_at) ON ops.staff_links TO vietedu_ops;
GRANT UPDATE (totp_secret_encrypted, ended_at) ON ops.staff_links TO vietedu_ops;
ALTER TABLE ops.staff_links ENABLE ROW LEVEL SECURITY;
CREATE POLICY read_all ON ops.staff_links FOR SELECT TO vietedu_ops USING (true);
-- Link đặt lại được mật khẩu, nên chỉ tạo được cho người không có quyền cao hơn mình
CREATE POLICY add ON ops.staff_links FOR INSERT TO vietedu_ops WITH CHECK (
  created_by = ops.current_staff() AND ops.has_permission(ops.current_staff(), 'staff.manage')
  AND ops.covers_staff(ops.current_staff(), staff_id));
CREATE POLICY edit ON ops.staff_links FOR UPDATE TO vietedu_ops USING (ended_at IS NULL AND (
  staff_id = ops.current_staff()
  OR (ops.has_permission(ops.current_staff(), 'staff.manage') AND ops.covers_staff(ops.current_staff(), staff_id))))
  WITH CHECK (true);

-- Người còn chờ link thiết lập chưa vào được, nên không tính là quản trị hệ thống cuối cùng.
CREATE OR REPLACE FUNCTION ops.keep_one_superuser() RETURNS trigger
  LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
  PERFORM pg_advisory_xact_lock(hashtext('ops.keep_one_superuser'));
  IF NOT EXISTS (SELECT FROM ops.staff_users u WHERE ops.is_superuser(u.id) AND u.password_hash IS NOT NULL AND u.totp_confirmed_at IS NOT NULL) THEN
    RAISE EXCEPTION 'phải còn ít nhất một quản trị hệ thống đang hoạt động' USING ERRCODE = '23514';
  END IF;
  RETURN NULL;
END $$;
