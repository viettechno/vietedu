-- Gói dịch vụ của tổ chức: giới hạn học sinh, ngày hết hạn và tính năng.
CREATE EXTENSION IF NOT EXISTS btree_gist;   -- để hai kỳ của một tổ chức không chồng nhau
CREATE SCHEMA subscription;

CREATE TABLE subscription.features (         -- chỉ migration được thêm; mỗi mã có chỗ kiểm tra trong code
  code text PRIMARY KEY,
  name text NOT NULL,
  position int NOT NULL UNIQUE               -- thứ tự hiện trên bảng gói
);
CREATE TABLE subscription.plans (            -- không sửa gói đã bán: thêm dòng mới, ngừng bán dòng cũ
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  code text NOT NULL,
  name text NOT NULL,
  student_limit int CHECK (student_limit > 0),   -- NULL = không giới hạn
  monthly_price bigint NOT NULL CHECK (monthly_price >= 0),   -- VND
  on_sale boolean NOT NULL DEFAULT true,     -- gói dùng thử và gói làm riêng không hiện trên bảng giá
  retired_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX plans_current ON subscription.plans (code) WHERE retired_at IS NULL;
CREATE TABLE subscription.plan_features (
  plan_id uuid NOT NULL REFERENCES subscription.plans(id),
  feature text NOT NULL REFERENCES subscription.features(code),
  PRIMARY KEY (plan_id, feature)
);

CREATE TABLE subscription.periods (          -- tổ chức dùng gói nào, từ lúc nào đến lúc nào
  organization_id uuid NOT NULL REFERENCES identity.organizations(id),
  id uuid NOT NULL DEFAULT uuidv7(),
  plan_id uuid NOT NULL REFERENCES subscription.plans(id),
  kind text NOT NULL CHECK (kind IN ('TRIAL','PAID','GRANT')),   -- GRANT = được tặng hoặc gia hạn
  starts_at timestamptz NOT NULL,
  ends_at timestamptz NOT NULL,              -- 0 giờ, giờ Việt Nam, của ngày sau ngày dùng cuối
  stopped_at timestamptz,                    -- dừng sớm khi đổi gói; bằng starts_at là hủy cả kỳ
  trial_user_id uuid REFERENCES identity.users(id),   -- người đã dùng lượt miễn phí của mình
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (organization_id, id),
  CHECK (ends_at > starts_at),
  CHECK (stopped_at >= starts_at AND stopped_at <= ends_at),
  CHECK ((kind = 'TRIAL') = (trial_user_id IS NOT NULL)),
  CONSTRAINT periods_apart EXCLUDE USING gist (
    organization_id WITH =, tstzrange(starts_at, coalesce(stopped_at, ends_at)) WITH &&)
);
CREATE UNIQUE INDEX one_trial_per_user ON subscription.periods (trial_user_id) WHERE kind = 'TRIAL';
CREATE UNIQUE INDEX one_trial_per_organization ON subscription.periods (organization_id) WHERE kind = 'TRIAL';

INSERT INTO subscription.features (position, code, name) VALUES
  (1, 'staff_accounts', 'Nhân viên và phân quyền'),
  (2, 'substitute_teachers', 'Giáo viên dạy thay'),
  (3, 'parent_accounts', 'Tài khoản phụ huynh'),
  (4, 'owed_makeups', 'Danh sách buổi còn nợ bù'),
  (5, 'bulk_cancellation', 'Cho nghỉ nhiều buổi cùng lúc');
INSERT INTO subscription.plans (code, name, student_limit, monthly_price, on_sale) VALUES
  ('TRIAL', 'Dùng thử miễn phí', 300, 0, false),
  ('TEACHER', 'Giáo viên', 50, 79000, true),
  ('CENTER', 'Trung tâm', 150, 299000, true),
  ('CENTER_PLUS', 'Trung tâm Plus', 500, 599000, true);
INSERT INTO subscription.plan_features
  SELECT p.id, f.code FROM subscription.plans p CROSS JOIN subscription.features f WHERE p.code <> 'TEACHER';

INSERT INTO identity.role_permissions (role, permission) VALUES ('OWNER', 'subscription.view'), ('ADMIN', 'subscription.view');

-- Tổ chức có từ trước nhận 3 tháng tính từ lúc nâng cấp. Chủ của nhiều tổ chức dùng lượt miễn phí cho
-- tổ chức đầu, các tổ chức sau được tặng. Chủ bảng cũng bị lọc theo tổ chức, nên tạm tắt trong transaction này.
ALTER TABLE identity.organizations NO FORCE ROW LEVEL SECURITY;
ALTER TABLE identity.memberships NO FORCE ROW LEVEL SECURITY;
WITH owners AS (
  SELECT o.id, o.created_at, (SELECT m.user_id FROM identity.memberships m
    WHERE m.organization_id = o.id AND m.role = 'OWNER' ORDER BY m.status = 'ACTIVE' DESC, m.id LIMIT 1) AS user_id
  FROM identity.organizations o
), firsts AS (
  SELECT DISTINCT ON (user_id) id, user_id FROM owners WHERE user_id IS NOT NULL ORDER BY user_id, created_at, id
)
INSERT INTO subscription.periods (organization_id, plan_id, kind, trial_user_id, starts_at, ends_at)
SELECT o.id, p.id, CASE WHEN f.id IS NULL THEN 'GRANT' ELSE 'TRIAL' END, f.user_id, now(),
  ((now() AT TIME ZONE 'Asia/Ho_Chi_Minh')::date + interval '3 months' + interval '1 day') AT TIME ZONE 'Asia/Ho_Chi_Minh'
FROM owners o JOIN subscription.plans p ON p.code = 'TRIAL' LEFT JOIN firsts f ON f.id = o.id;
ALTER TABLE identity.organizations FORCE ROW LEVEL SECURITY;
ALTER TABLE identity.memberships FORCE ROW LEVEL SECURITY;

GRANT USAGE ON SCHEMA subscription TO vietedu_app;
GRANT SELECT ON subscription.features, subscription.plans, subscription.plan_features TO vietedu_app;
ALTER TABLE subscription.periods ENABLE ROW LEVEL SECURITY;
ALTER TABLE subscription.periods FORCE ROW LEVEL SECURITY;
-- App của trung tâm chỉ tạo được kỳ dùng thử cho người đang đăng nhập, không tự gia hạn hay bật gói trả tiền
GRANT SELECT, INSERT (organization_id, plan_id, kind, trial_user_id, starts_at, ends_at) ON subscription.periods TO vietedu_app;
CREATE POLICY org_read ON subscription.periods FOR SELECT TO vietedu_app USING (organization_id = platform.current_org());
CREATE POLICY org_trial ON subscription.periods FOR INSERT TO vietedu_app WITH CHECK (
  organization_id = platform.current_org() AND kind = 'TRIAL' AND trial_user_id = platform.current_user_id()
  AND starts_at = now() AND ends_at <= now() + interval '3 months 2 days'
  AND plan_id IN (SELECT id FROM subscription.plans WHERE code = 'TRIAL'));
