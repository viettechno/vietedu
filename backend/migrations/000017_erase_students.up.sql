-- Xóa hoặc ẩn danh hồ sơ một học sinh khi phụ huynh yêu cầu (PRD mục 9.2).

-- Có giá trị = hồ sơ đã ẩn danh: không còn tên, ngày sinh, địa chỉ và liên hệ, và không mở lại được.
-- Dòng học sinh ở lại vì điểm danh và sổ tiền trỏ tới nó.
ALTER TABLE learning.students
  ADD COLUMN erased_at timestamptz,
  ADD CONSTRAINT erased_is_archived CHECK (erased_at IS NULL OR archived_at IS NOT NULL);

-- Bản ghi đồng ý ở lại làm bằng chứng nhưng không còn nói ai đã trả lời.
ALTER TABLE learning.consent_records ALTER COLUMN guardian_id DROP NOT NULL;

-- Hai bảng này vẫn chỉ thêm dòng. Riêng dòng của học sinh đã đánh dấu erased_at thì bỏ được phần nhận ra người.
-- Policy RESTRICTIVE được cộng thêm vào org_isolation, nên cả hai điều kiện đều phải đúng.
GRANT UPDATE (guardian_id, guardian_name, evidence_note), DELETE ON learning.consent_records TO vietedu_app;
CREATE POLICY erased_update ON learning.consent_records AS RESTRICTIVE FOR UPDATE TO vietedu_app
  USING (EXISTS (SELECT FROM learning.students s
    WHERE s.organization_id = consent_records.organization_id AND s.id = consent_records.student_id AND s.erased_at IS NOT NULL));
CREATE POLICY erased_delete ON learning.consent_records AS RESTRICTIVE FOR DELETE TO vietedu_app
  USING (EXISTS (SELECT FROM learning.students s
    WHERE s.organization_id = consent_records.organization_id AND s.id = consent_records.student_id AND s.erased_at IS NOT NULL));

-- Một lý do sửa điểm danh được ghi cho mọi em sửa cùng lúc, nên mở theo buổi có em đã xóa chứ không chỉ theo em.
GRANT UPDATE (reason) ON learning.attendance_changes TO vietedu_app;
CREATE POLICY erased_update ON learning.attendance_changes AS RESTRICTIVE FOR UPDATE TO vietedu_app
  USING (EXISTS (SELECT FROM learning.attendance_records a
    JOIN learning.attendance_records o ON o.organization_id = a.organization_id AND o.session_id = a.session_id
    JOIN learning.students s ON s.organization_id = o.organization_id AND s.id = o.student_id
    WHERE a.organization_id = attendance_changes.organization_id AND a.id = attendance_changes.attendance_id AND s.erased_at IS NOT NULL));

-- Xóa hẳn chỉ khi chưa từng ghi danh và chưa có dòng tiền nào: khóa ngoại chặn các trường hợp còn lại.
GRANT DELETE ON learning.students TO vietedu_app;
CREATE POLICY erased_delete ON learning.students AS RESTRICTIVE FOR DELETE TO vietedu_app USING (erased_at IS NOT NULL);
