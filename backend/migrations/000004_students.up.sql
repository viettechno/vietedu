-- Hồ sơ học sinh, liên hệ phụ huynh, bản ghi đồng ý và nhập danh sách từ Excel.

---------------------------------------------------------------- tìm theo tên không dấu
-- Phải cho cùng kết quả với textinput.Key trong Go (có kiểm thử so hai bên).
CREATE FUNCTION learning.name_key(name text) RETURNS text
  LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE SET search_path = pg_catalog, pg_temp AS $$
  SELECT lower(translate(regexp_replace(normalize(name, NFD), '[\u0300-\u036f]', '', 'g'), 'Đđ', 'dd'))
$$;
ALTER TABLE learning.students
  ADD COLUMN name_key text NOT NULL GENERATED ALWAYS AS (learning.name_key(full_name)) STORED;
CREATE INDEX ON learning.students (organization_id, name_key);
-- Khóa chính của guardian_links và consent_records không bắt đầu bằng học sinh
CREATE INDEX ON learning.guardian_links (organization_id, guardian_id);
CREATE INDEX ON learning.consent_records (organization_id, student_id, decided_at DESC);
CREATE INDEX ON learning.guardians (organization_id, phone);

---------------------------------------------------------------- bằng chứng đồng ý
-- Giữ tên và quan hệ lúc đồng ý, để sửa liên hệ sau này không làm đổi bằng chứng.
ALTER TABLE learning.consent_records
  ADD COLUMN guardian_name text,
  ADD COLUMN relation text CHECK (relation IN ('MOTHER','FATHER','GUARDIAN'));
-- Chỉ có dòng cũ khi migration này từng bị lùi: lấy lại tên và quan hệ hiện tại, là thông tin gần đúng nhất còn lại.
-- Chủ schema cũng chịu RLS (FORCE), nên phải tạm bỏ FORCE để thấy các dòng đó.
ALTER TABLE learning.consent_records NO FORCE ROW LEVEL SECURITY;
ALTER TABLE learning.guardians NO FORCE ROW LEVEL SECURITY;
ALTER TABLE learning.guardian_links NO FORCE ROW LEVEL SECURITY;
UPDATE learning.consent_records c
SET guardian_name = g.full_name, relation = CASE l.relation WHEN 'OTHER' THEN 'GUARDIAN' ELSE l.relation END
FROM learning.guardians g JOIN learning.guardian_links l ON l.organization_id = g.organization_id AND l.guardian_id = g.id
WHERE g.organization_id = c.organization_id AND g.id = c.guardian_id AND l.student_id = c.student_id;
ALTER TABLE learning.consent_records FORCE ROW LEVEL SECURITY;
ALTER TABLE learning.guardians FORCE ROW LEVEL SECURITY;
ALTER TABLE learning.guardian_links FORCE ROW LEVEL SECURITY;
ALTER TABLE learning.consent_records ALTER COLUMN guardian_name SET NOT NULL, ALTER COLUMN relation SET NOT NULL;
-- Mẫu đã có người đồng ý thì không được đổi nội dung; sửa mẫu là thêm phiên bản.
REVOKE UPDATE ON learning.consent_forms FROM vietedu_app;

---------------------------------------------------------------- xóa liên hệ nhập nhầm
-- Khóa ngoại của consent_records chặn xóa người đã có bản ghi đồng ý.
GRANT DELETE ON learning.guardian_links, learning.guardians TO vietedu_app;
