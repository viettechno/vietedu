-- Hồ sơ đã ẩn danh KHÔNG lấy lại được tên và liên hệ, và trở thành hồ sơ "đã ngừng" bình thường.
-- MẤT các bản ghi đồng ý của những em đó, vì bản cũ cần biết ai đã trả lời.
DROP POLICY erased_delete ON learning.students;
REVOKE DELETE ON learning.students FROM vietedu_app;
DROP POLICY erased_update ON learning.attendance_changes;
REVOKE UPDATE (reason) ON learning.attendance_changes FROM vietedu_app;
DROP POLICY erased_delete ON learning.consent_records;
DROP POLICY erased_update ON learning.consent_records;
REVOKE UPDATE (guardian_id, guardian_name, evidence_note), DELETE ON learning.consent_records FROM vietedu_app;

-- Chủ schema cũng chịu RLS (FORCE), nên phải tạm bỏ FORCE để thấy các dòng đó.
ALTER TABLE learning.consent_records NO FORCE ROW LEVEL SECURITY;
DELETE FROM learning.consent_records WHERE guardian_id IS NULL;
ALTER TABLE learning.consent_records FORCE ROW LEVEL SECURITY;
ALTER TABLE learning.consent_records ALTER COLUMN guardian_id SET NOT NULL;

ALTER TABLE learning.students DROP CONSTRAINT erased_is_archived, DROP COLUMN erased_at;
