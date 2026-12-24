-- MẤT các link thiết lập đang chờ. Tài khoản chưa đặt mật khẩu thì vẫn không đăng nhập được: '!' không khớp mật khẩu nào.
DROP TABLE ops.staff_links;
ALTER TABLE ops.staff_users DROP COLUMN totp_last_step;
UPDATE ops.staff_users SET password_hash = '!' WHERE password_hash IS NULL;
ALTER TABLE ops.staff_users ALTER COLUMN password_hash SET NOT NULL;
