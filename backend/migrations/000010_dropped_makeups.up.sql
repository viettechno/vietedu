-- Lượt học bù tự bị bỏ, ví dụ vì buổi bù bị hủy: dòng ở buổi bù nhớ buổi vắng mà nó từng bù cho,
-- để nhân viên thấy và báo lại phụ huynh. Xếp lượt khác, hoặc bấm đã báo, thì trở về NULL.
ALTER TABLE learning.attendance_records ADD COLUMN dropped_makeup_for uuid,
  ADD FOREIGN KEY (organization_id, dropped_makeup_for) REFERENCES learning.class_sessions;
CREATE INDEX attendance_dropped_makeups ON learning.attendance_records (organization_id, dropped_makeup_for, student_id)
  WHERE dropped_makeup_for IS NOT NULL;
