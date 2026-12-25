-- MẤT các link thiết lập đang chờ. Tài khoản chưa đặt mật khẩu thì vẫn không đăng nhập được: '!' không khớp mật khẩu nào.
DROP TABLE ops.staff_links;
ALTER TABLE ops.staff_users DROP COLUMN totp_last_step;
UPDATE ops.staff_users SET password_hash = '!' WHERE password_hash IS NULL;
ALTER TABLE ops.staff_users ALTER COLUMN password_hash SET NOT NULL;
CREATE OR REPLACE FUNCTION ops.keep_one_superuser() RETURNS trigger
  LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
  PERFORM pg_advisory_xact_lock(hashtext('ops.keep_one_superuser'));
  IF NOT EXISTS (SELECT FROM ops.staff_users u WHERE ops.is_superuser(u.id)) THEN
    RAISE EXCEPTION 'phải còn ít nhất một quản trị hệ thống đang hoạt động' USING ERRCODE = '23514';
  END IF;
  RETURN NULL;
END $$;
