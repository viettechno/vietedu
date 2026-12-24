-- Người dạy thay vẫn còn trong session_teachers, nên số buổi đã dạy không đổi, nhưng họ MẤT quyền xem và điểm danh buổi đó.
ALTER TABLE learning.session_teachers DROP COLUMN substitute;
