-- Lớp học, lịch lặp, buổi học và ghi danh.

---------------------------------------------------------------- lớp
-- Hai lớp đang mở cùng tên trong một chi nhánh thì không ai phân biệt được; cũng chặn bấm tạo hai lần.
CREATE UNIQUE INDEX one_active_class_name ON learning.classes (organization_id, branch_id, lower(name))
  WHERE status = 'ACTIVE';
-- Khóa chính của các bảng dưới không bắt đầu bằng cột hay dùng để tìm
CREATE INDEX ON learning.class_teachers (organization_id, membership_id);
CREATE INDEX ON learning.class_schedules (organization_id, class_id);
CREATE INDEX ON learning.enrollments (organization_id, class_id);
CREATE INDEX ON learning.enrollment_pauses (organization_id, enrollment_id);

---------------------------------------------------------------- sinh buổi học từ lịch lặp
-- Đã sinh buổi tới hết ngày này; NULL là chưa sinh buổi nào. Buổi được sinh thêm khi có người xem lịch.
ALTER TABLE learning.class_schedules ADD COLUMN generated_to date;
-- Giờ gốc theo lịch hằng tuần, cùng planned_date không đổi khi dời buổi; NULL là buổi thêm lẻ. Lịch bị thay thì
-- buổi đã dời hoặc đã hủy của lịch đó còn lại, và hai cột này cho biết nó ứng với buổi nào của lịch mới.
ALTER TABLE learning.class_sessions ADD COLUMN planned_time time;

-- Đổi lịch thì bỏ các buổi chưa diễn ra của lịch cũ. Buổi đã dạy hoặc đã hủy là lịch sử, không ai xóa được;
-- khóa ngoại của attendance_records chặn xóa buổi đã điểm danh.
GRANT DELETE ON learning.class_sessions TO vietedu_app;
CREATE POLICY delete_scheduled_only ON learning.class_sessions AS RESTRICTIVE FOR DELETE TO vietedu_app
  USING (status = 'SCHEDULED');

---------------------------------------------------------------- tạm nghỉ
CREATE UNIQUE INDEX one_open_pause ON learning.enrollment_pauses (organization_id, enrollment_id)
  WHERE to_date IS NULL;
-- Bỏ lần tạm nghỉ bị hủy trước khi bắt đầu
GRANT DELETE ON learning.enrollment_pauses TO vietedu_app;
