-- HỦY mọi link mời phụ huynh đang chờ. Quyền xem đã có vẫn còn.
DROP FUNCTION learning.find_guardian_invitation(bytea);
DROP POLICY find_by_token ON learning.guardian_links;
DROP INDEX learning.guardian_links_invite;
-- Chủ schema cũng chịu RLS (FORCE), nên phải tạm bỏ FORCE để thấy các dòng đó.
ALTER TABLE learning.guardian_links NO FORCE ROW LEVEL SECURITY;
UPDATE learning.guardian_links SET
  access_status = CASE WHEN access_revoked_at IS NULL THEN 'NONE' ELSE 'REVOKED' END, invite_token_hash = NULL, invite_expires_at = NULL
WHERE access_status = 'INVITED';
ALTER TABLE learning.guardian_links DROP COLUMN access_revoked_at;
ALTER TABLE learning.guardian_links FORCE ROW LEVEL SECURITY;
ALTER TABLE learning.guardian_links ADD CONSTRAINT guardian_links_invite_token_hash_key UNIQUE (invite_token_hash);
