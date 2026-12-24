-- Một link mời chung cho hai anh em (một em từng bị thu hồi quyền xem) và một quyền xem đang có, để thử lùi rồi chạy lại migration 9.
DO $$ DECLARE i uuid := '00000000-0000-0000-0000-000000000001'; s uuid; BEGIN
  INSERT INTO identity.organizations (id, kind, name) VALUES (i, 'CENTER', 'A');
  INSERT INTO identity.branches (organization_id, id, name) VALUES (i, i, 'A');
  INSERT INTO identity.users (id, email, display_name) VALUES (i, 'hoa@example.test', 'Hoa');
  INSERT INTO learning.guardians (organization_id, id, full_name, phone) VALUES (i, i, 'Hoa', '09');
  FOR n IN 1..3 LOOP
    INSERT INTO learning.students (organization_id, home_branch_id, code, full_name) VALUES (i, i, n::text, 'An') RETURNING id INTO s;
    INSERT INTO learning.guardian_links (organization_id, student_id, guardian_id, relation, access_status, invite_token_hash, invite_expires_at)
    VALUES (i, s, i, 'MOTHER', 'INVITED', '\x01', now() + interval '1 day');
  END LOOP;
  UPDATE learning.guardian_links SET access_status = 'ACTIVE', user_id = i, invite_token_hash = NULL, invite_expires_at = NULL
  WHERE student_id = s;
  UPDATE learning.guardian_links SET access_revoked_at = now()
  WHERE student_id = (SELECT id FROM learning.students WHERE code = '2');
END $$;

-- Trên máy chủ, chủ schema không phải superuser nên cũng chịu RLS.
CREATE ROLE plain_owner;
GRANT CREATE, USAGE ON SCHEMA learning, identity TO plain_owner;
GRANT USAGE ON SCHEMA platform TO plain_owner;
ALTER TABLE learning.guardian_links OWNER TO plain_owner;
ALTER FUNCTION learning.find_guardian_invitation(bytea) OWNER TO plain_owner;
