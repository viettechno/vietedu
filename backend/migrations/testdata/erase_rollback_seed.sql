-- Hai em: một em đã ẩn danh, một em chưa, để thử lùi rồi chạy lại migration 17.
DO $$ DECLARE i uuid := '00000000-0000-0000-0000-000000000001'; j uuid := '00000000-0000-0000-0000-000000000002'; BEGIN
  INSERT INTO identity.organizations (id, kind, name) VALUES (i, 'CENTER', 'A');
  INSERT INTO identity.branches (organization_id, id, name) VALUES (i, i, 'A');
  INSERT INTO learning.students (organization_id, id, home_branch_id, code, full_name, archived_at, erased_at)
    VALUES (i, i, i, '1', 'Học sinh đã xóa', now(), now()), (i, j, i, '2', 'An', NULL, NULL);
  INSERT INTO learning.guardians (organization_id, id, full_name, phone) VALUES (i, i, 'Hoa', '09');
  INSERT INTO learning.consent_forms (organization_id, id, version, purpose, body) VALUES (i, i, 1, 'X', 'X');
  INSERT INTO learning.consent_records (organization_id, student_id, guardian_id, form_id, decision, method, evidence_note,
      decided_at, guardian_name, relation)
    VALUES (i, i, NULL, i, 'GRANTED', 'PAPER', 'Đã xóa', now(), 'Đã xóa', 'MOTHER'), (i, j, i, i, 'GRANTED', 'PAPER', 'X', now(), 'Hoa', 'MOTHER');
END $$;

-- Trên máy chủ, chủ schema không phải superuser nên cũng chịu RLS.
CREATE ROLE plain_owner;
GRANT CREATE, USAGE ON SCHEMA learning TO plain_owner;
GRANT USAGE ON SCHEMA platform TO plain_owner;
ALTER TABLE learning.students OWNER TO plain_owner;
ALTER TABLE learning.consent_records OWNER TO plain_owner;
ALTER TABLE learning.attendance_records OWNER TO plain_owner;
ALTER TABLE learning.attendance_changes OWNER TO plain_owner;
