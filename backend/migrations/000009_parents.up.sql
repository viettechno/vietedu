-- Tài khoản phụ huynh: trung tâm gửi link mời, phụ huynh nhận bằng tài khoản của mình.

-- Một link dùng cho mọi con của cùng một liên hệ, nên nhiều dòng có chung token.
-- Nhận hoặc hủy link thì token bị xóa khỏi các dòng đó.
ALTER TABLE learning.guardian_links DROP CONSTRAINT guardian_links_invite_token_hash_key;
CREATE INDEX guardian_links_invite ON learning.guardian_links (invite_token_hash) WHERE invite_token_hash IS NOT NULL;

-- Lần gần nhất bị thu hồi quyền xem. Còn giá trị khi mời lại mà chưa ai nhận: hủy link mời thì trở về REVOKED,
-- để link mời của anh chị em không lặng lẽ trả lại quyền xem em này.
ALTER TABLE learning.guardian_links ADD COLUMN access_revoked_at timestamptz;
-- Lùi migration rồi chạy lại thì cột này mất, còn trạng thái REVOKED vẫn giữ. Bỏ FORCE để chủ schema thấy các dòng đó.
ALTER TABLE learning.guardian_links NO FORCE ROW LEVEL SECURITY;
UPDATE learning.guardian_links SET access_revoked_at = now() WHERE access_status = 'REVOKED';
ALTER TABLE learning.guardian_links FORCE ROW LEVEL SECURITY;

-- Người mở link chưa thuộc tổ chức nào, nên chỉ hàm này được tìm link mời bằng token, như identity.find_invitation.
-- Hàm chỉ cho biết tên trung tâm: chưa biết ai đang mở link thì không trả về gì về học sinh.
DO $$ BEGIN
  EXECUTE format('CREATE POLICY find_by_token ON learning.guardian_links FOR SELECT TO %I USING (true)', current_user);
END $$;
CREATE FUNCTION learning.find_guardian_invitation(token bytea)
  RETURNS TABLE (organization_id uuid, organization_name text)
  LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
  SELECT DISTINCT o.id, o.name
  FROM learning.guardian_links l JOIN identity.organizations o ON o.id = l.organization_id
  WHERE l.invite_token_hash = token AND l.access_status = 'INVITED' AND l.invite_expires_at > now()
    AND o.suspended_at IS NULL
$$;
REVOKE ALL ON FUNCTION learning.find_guardian_invitation(bytea) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION learning.find_guardian_invitation(bytea) TO vietedu_app;
