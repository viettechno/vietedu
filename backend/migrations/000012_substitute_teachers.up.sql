-- Người dạy thay của một buổi: không dạy lớp đó, nhưng xem và điểm danh được đúng buổi này.
-- Người dạy của lớp được chép vào session_teachers thì substitute = false và không được thêm quyền gì.
ALTER TABLE learning.session_teachers ADD COLUMN substitute boolean NOT NULL DEFAULT false;
CREATE INDEX session_substitutes ON learning.session_teachers (organization_id, membership_id) WHERE substitute;
