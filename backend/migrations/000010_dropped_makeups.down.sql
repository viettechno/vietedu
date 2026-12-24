-- MẤT các thông báo lượt học bù bị bỏ mà chưa ai xử lý. Buổi vắng và điểm danh vẫn còn.
ALTER TABLE learning.attendance_records DROP COLUMN dropped_makeup_for;
