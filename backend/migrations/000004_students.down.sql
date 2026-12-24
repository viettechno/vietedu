-- MẤT tên và quan hệ của người đồng ý trong các bản ghi đồng ý.
REVOKE DELETE ON learning.guardian_links, learning.guardians FROM vietedu_app;
GRANT UPDATE ON learning.consent_forms TO vietedu_app;
ALTER TABLE learning.consent_records DROP COLUMN relation, DROP COLUMN guardian_name;
DROP INDEX learning.guardians_organization_id_phone_idx;
DROP INDEX learning.consent_records_organization_id_student_id_decided_at_idx;
DROP INDEX learning.guardian_links_organization_id_guardian_id_idx;
ALTER TABLE learning.students DROP COLUMN name_key;   -- kèm index của cột
DROP FUNCTION learning.name_key(text);
