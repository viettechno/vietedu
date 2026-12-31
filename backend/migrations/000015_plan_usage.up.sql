-- Số học sinh đang học của mỗi tổ chức. Module learning tự đếm rồi báo sang, nên module gói dịch vụ và nhân viên
-- nội bộ biết trung tâm dùng tới đâu mà không đọc bảng học sinh.
CREATE TABLE subscription.usage (            -- mỗi tổ chức một dòng; chưa có dòng là chưa có học sinh
  organization_id uuid PRIMARY KEY REFERENCES identity.organizations(id),
  active_students int NOT NULL CHECK (active_students >= 0),
  counted_at timestamptz NOT NULL DEFAULT now()
);

-- Chủ bảng cũng bị lọc theo tổ chức, nên tạm tắt trong transaction này.
ALTER TABLE learning.students NO FORCE ROW LEVEL SECURITY;
INSERT INTO subscription.usage (organization_id, active_students)
  SELECT organization_id, count(*) FILTER (WHERE archived_at IS NULL) FROM learning.students GROUP BY organization_id;
ALTER TABLE learning.students FORCE ROW LEVEL SECURITY;

ALTER TABLE subscription.usage ENABLE ROW LEVEL SECURITY;
ALTER TABLE subscription.usage FORCE ROW LEVEL SECURITY;
CREATE POLICY org_isolation ON subscription.usage TO vietedu_app
  USING (organization_id = platform.current_org()) WITH CHECK (organization_id = platform.current_org());
GRANT SELECT, INSERT, UPDATE (active_students, counted_at) ON subscription.usage TO vietedu_app;
