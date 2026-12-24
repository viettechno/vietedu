-- Học bù: từ buổi vắng tìm ra các lượt học bù của nó.
CREATE INDEX attendance_makeups ON learning.attendance_records (organization_id, makeup_for_session_id, student_id)
  WHERE makeup_for_session_id IS NOT NULL;
