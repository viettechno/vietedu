-- Học bù: từ buổi vắng tìm ra các lượt học bù của nó.
CREATE INDEX attendance_makeups ON learning.attendance_records (organization_id, makeup_for_session_id, student_id)
  WHERE makeup_for_session_id IS NOT NULL;

-- Buổi đã hủy vì lịch đổi hoặc lớp kết thúc, không phải vì trung tâm cho nghỉ, nên không ai cần học bù.
ALTER TABLE learning.class_sessions ADD COLUMN retired boolean NOT NULL DEFAULT false,
  ADD CONSTRAINT retired_is_cancelled CHECK (NOT retired OR status = 'CANCELLED');
