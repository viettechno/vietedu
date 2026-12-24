-- Học bù: từ buổi vắng tìm ra các lượt học bù của nó.
CREATE INDEX attendance_makeups ON learning.attendance_records (organization_id, makeup_for_session_id, student_id)
  WHERE makeup_for_session_id IS NOT NULL;

-- Buổi đã hủy vì lịch đổi hoặc lớp kết thúc, không phải vì trung tâm cho nghỉ, nên không ai cần học bù.
ALTER TABLE learning.class_sessions ADD COLUMN retired boolean NOT NULL DEFAULT false,
  ADD CONSTRAINT retired_is_cancelled CHECK (NOT retired OR status = 'CANCELLED');
-- Chủ schema cũng chịu RLS (FORCE), nên phải tạm bỏ FORCE để thấy các dòng cũ.
ALTER TABLE learning.class_sessions NO FORCE ROW LEVEL SECURITY;
UPDATE learning.class_sessions SET retired = true
WHERE status = 'CANCELLED' AND cancel_reason = 'Lịch học đã đổi' AND schedule_id IS NULL AND planned_time IS NULL;
ALTER TABLE learning.class_sessions FORCE ROW LEVEL SECURITY;
