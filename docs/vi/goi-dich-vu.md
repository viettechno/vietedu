---
title: Gói dịch vụ
description: Thiết kế module bán gói theo giới hạn học sinh, ngày hết hạn và tính năng, có 3 tháng miễn phí.
sidebar:
  label: Gói dịch vụ
---

# Gói dịch vụ

Module `subscription` quyết định mỗi tổ chức được có bao nhiêu học sinh, dùng đến ngày nào và dùng tính năng gì. Tổ chức mới có 3 tháng miễn phí. Sau đó đội Viettechno bật gói trả tiền trong trang quản trị nội bộ.

Tài liệu này là thiết kế, chưa có code.

| Nội dung | Trạng thái |
| --- | --- |
| Có gói miễn phí 3 tháng | Akagi đề xuất, 30/12/2026 |
| Gói phân biệt theo số học sinh, ngày hết hạn và tính năng | Akagi chốt, 30/12/2026 |
| Mọi chi tiết còn lại | Claude đề xuất, chờ Akagi duyệt |

## 1. Các gói

| Gói | Học sinh đang học | Mời nhân viên | Mời phụ huynh | Giá mỗi tháng |
| --- | --- | --- | --- | --- |
| Dùng thử, 3 tháng | 300 | Có | Có | Miễn phí |
| Giáo viên | 50 | Không | Có | 79.000đ |
| Trung tâm | 150 | Có | Có | 299.000đ |
| Trung tâm Plus | 500 | Có | Có | 599.000đ |

- **Giá** là giả thuyết trong [PRD v1.2](prd-v1.2.md), để hỏi khách. Giới hạn học sinh của từng gói là đề xuất mới. Trung tâm lớn hơn 500 em thì lập gói riêng.
- **Gói dùng thử mở hết tính năng** và cho 300 em, vì khách chính là trung tâm 50–300 học sinh. Giới hạn thấp hơn thì họ không thử được bằng cả trung tâm.
- **Gói này thay** mức “miễn phí tới 50 học sinh” không thời hạn trong PRD. Một số đối thủ có gói miễn phí tới 70–100 học sinh, nên giáo viên tự do ít học sinh có thể chọn họ khi hết 3 tháng.

### Tính năng nào được tách theo gói

Mọi gói đều có: học sinh, lớp và lịch, điểm danh, học phí, mã VietQR, tin nhắc phí, nhập Excel, xem và xuất dữ liệu. Khách mua phần mềm vì những việc này, nên không khóa chúng để bán gói cao hơn.

| Mã | Tính năng | Chỗ kiểm tra |
| --- | --- | --- |
| `staff_accounts` | Mời nhân viên và giáo viên khác | Tạo lời mời nhân viên |
| `parent_accounts` | Mời phụ huynh xem lịch, điểm danh, học phí | Tạo lời mời phụ huynh |

Tính năng làm sau như đối soát sao kê, nhiều chi nhánh, tính lương sẽ thêm mã khi xây xong. Không đưa vào bảng giá trước khi dùng được.

**Quy tắc chung khi gói không có một tính năng:** không tạo thêm được, còn thứ đã có vẫn chạy. Nhân viên và phụ huynh đã vào từ trước vẫn đăng nhập được, và chủ trung tâm vẫn thu hồi được quyền của họ.

## 2. Ba tháng miễn phí

- Bắt đầu ngay khi tạo tổ chức, không cần đăng ký thêm hay nhập thẻ.
- Tính theo tháng lịch, giờ Việt Nam. Tạo ngày 24/01 thì dùng hết ngày 24/04. Tháng cuối không có ngày đó thì lấy ngày cuối tháng: tạo 30/11 thì hết ngày 28/02.
- **Mỗi tài khoản một lần.** Người đã dùng thử mà tạo tổ chức thứ hai thì tổ chức đó chưa có gói, và màn hình hướng dẫn liên hệ Viettechno. Nhân viên có quyền tặng thêm thời gian được. Cách này không chặn người đăng ký bằng email khác.
- **Mua sớm không mất ngày miễn phí:** gói trả tiền bắt đầu khi hết 3 tháng, trừ khi khách muốn đổi ngay.
- Tổ chức có từ trước khi module này lên cũng được 3 tháng, tính từ ngày nâng cấp.

## 3. Khi chạm giới hạn

### Đủ số học sinh

- **Học sinh được tính** là em chưa chuyển sang “Ngừng học”. Em học nhiều lớp chỉ tính một lần. Em đang chờ xếp lớp vẫn tính.
- Chặn ở ba chỗ: thêm từng em, nhập Excel, và đưa em đã ngừng học quay lại.
- **Nhập Excel** quá số chỗ còn lại thì không nhập dòng nào, và báo còn bao nhiêu chỗ để chọn bớt dòng. Phần mềm không tự chọn em nào được vào.
- Chuyển sang gói nhỏ hơn số em hiện có thì không em nào bị mất. Trung tâm chỉ không thêm được cho tới khi dưới giới hạn.

### Hết hạn

| Việc | Còn hạn | 14 ngày đầu sau khi hết hạn | Sau 14 ngày |
| --- | --- | --- | --- |
| Xem, sửa và xuất dữ liệu | Được | Được | Được |
| Điểm danh lớp đang có, chốt học phí, ghi tiền, hoàn tiền | Được | Được | Được |
| Phụ huynh đã có tài khoản vào xem | Được | Được | Được |
| Thêm học sinh, mở lớp, ghi danh | Được | Được | Không |
| Mời nhân viên và phụ huynh | Theo gói | Theo gói | Không |

Điểm danh và thu học phí không bao giờ bị khóa vì hết hạn. Nếu khóa, trung tâm mất dấu buổi học và tiền của phụ huynh, và phần mềm mất lòng tin.

Mặt trái là trung tâm không nhận học sinh mới có thể dùng tiếp mà không trả tiền. Trung tâm đang hoạt động gần như luôn có em mới hoặc lớp mới, nên đề xuất chấp nhận rủi ro này lúc đầu và đo lại sau vài tháng.

**Không dùng chức năng tạm khóa tổ chức cho việc hết hạn.** Tạm khóa chặn cả nhân viên lẫn phụ huynh, chỉ dành cho vi phạm hoặc sự cố.

Phần mềm chưa có chức năng xuất dữ liệu. Phải làm xong trước khi có trung tâm đầu tiên bị giới hạn vì hết hạn.

### Nhắc trước

- Chủ và quản trị thấy dải nhắc trên trang chính khi còn 14 ngày, và khi đã dùng từ 90% số học sinh.
- Nhân viên khác chỉ thấy lời giải thích khi thao tác của họ bị từ chối. Phụ huynh không thấy gì.
- Trang quản trị nội bộ có danh sách trung tâm sắp hết hạn để đội gọi điện. Email nhắc tự động làm sau.

## 4. Bán gói

### Giai đoạn 1: bật bằng tay

Dùng được khi chưa có pháp nhân, vì phần mềm chưa ghi nhận tiền.

1. Chủ trung tâm mở mục “Gói dịch vụ”, xem gói đang dùng và cách liên hệ.
2. Nhân viên nội bộ tìm trung tâm, thấy gói, ngày hết hạn và số học sinh đang học.
3. Nhân viên chọn gói, ngày bắt đầu, số tháng và lý do rồi bật. Trung tâm dùng được ngay.
4. Bật nhầm thì dừng gói đó và bật lại. Cả hai lần đều nằm trong nhật ký nội bộ.

Quyền `subscription.manage` đã có sẵn, đang gán cho Quản trị hệ thống và Kế toán nội bộ. Nhân viên thấy số lượng học sinh nhưng không thấy tên em nào, nên không cần mở phiên hỗ trợ.

### Giai đoạn 2: đơn hàng và thu tiền

Làm khi đã có pháp nhân và tài khoản ngân hàng công ty. Cách xuất hóa đơn cần hỏi kế toán trước.

1. Nhân viên tạo đơn: gói, số tháng, số tiền, mã chuyển khoản duy nhất. Giá được chép vào đơn, nên đổi bảng giá không ảnh hưởng đơn cũ.
2. Khách nhận mã VietQR của công ty và chuyển khoản.
3. Kế toán nội bộ đối chiếu tài khoản rồi xác nhận. Ghi tiền và bật gói trong cùng một transaction, nên không có chuyện thu tiền mà quên bật.
4. Ghi nhầm thì thêm dòng đảo, không sửa dòng cũ.

**Đổi lên gói cao hơn giữa kỳ:** phần chưa dùng được trừ vào đơn mới.

> Tiền trừ = tiền đã trả × số ngày còn lại ÷ tổng số ngày, làm tròn tới 1.000đ.

Ví dụ: trả 299.000đ cho 01/03–31/03, đổi sang gói Plus từ 16/03 thì còn 16 trong 31 ngày. Được trừ 154.000đ, trả thêm 445.000đ, và gói mới chạy từ 16/03 đến hết 15/04.

Đổi xuống gói thấp hơn thì có hiệu lực từ kỳ sau, không hoàn tiền.

### Giai đoạn 3: khách tự mua

Khách tự chọn gói và trả tiền trên web, giao dịch ngân hàng về thì tự bật gói. Dùng lại đơn hàng của giai đoạn 2, nên không phải đổi dữ liệu.

## 5. Thiết kế kỹ thuật

### Dữ liệu

Schema mới `subscription`, thuộc module `backend/internal/subscription/`.

| Bảng | Nội dung | Giai đoạn |
| --- | --- | --- |
| `features` | Danh mục mã tính năng, chỉ migration được thêm | 1 |
| `plans`, `plan_features` | Gói, giới hạn học sinh, tính năng. Đổi giới hạn là thêm gói mới và ngừng bán gói cũ bằng migration; người đã mua giữ nguyên quyền lợi | 1 |
| `periods` | Tổ chức dùng gói nào, từ lúc nào đến lúc nào: `TRIAL`, `PAID` hoặc `GRANT` (được tặng) | 1 |
| `usage` | Số học sinh đang học của mỗi tổ chức | 1 |
| `plan_prices`, `orders`, `payments` | Giá theo số tháng, đơn hàng, sổ tiền chỉ thêm dòng | 2 |

Gói đang dùng là kỳ có `starts_at <= now()` và chưa tới `coalesce(stopped_at, ends_at)`. Trạng thái còn hạn hay hết hạn được tính lúc đọc, nên không cần tác vụ nền chạy lúc nửa đêm. 14 ngày thêm tính từ lúc kỳ gần nhất hết hạn. Tổ chức chưa từng có kỳ nào, hoặc có kỳ bị dừng mà không có kỳ thay thế, thì không có 14 ngày này.

Database tự chặn các trường hợp sau, kể cả khi code có lỗi:

- Hai kỳ của một tổ chức chồng ngày nhau.
- App của trung tâm tự tạo kỳ trả tiền, tạo kỳ dùng thử dài hơn 3 tháng, hoặc sửa kỳ của mình.
- Một tài khoản dùng thử hai lần.
- Nhân viên nội bộ không có `subscription.manage` xem hoặc bật gói, và mở lại kỳ đã dừng.

### Cách các module gọi nhau

`subscription` cần `identity` để kiểm tra quyền, còn `identity` và `learning` cần hỏi gói. Để không import vòng, `identity` khai báo interface mà nó cần và `cmd/server` nối vào, giống `learning.Billing` hiện nay.

```go
// Declared by identity, implemented by subscription.
type Plans interface {
	// StartTrial follows the creation of an organization, in the same transaction.
	StartTrial(ctx context.Context, tx pgx.Tx, orgID, userID uuid.UUID) error
	// AllowStaff refuses an invitation the plan does not include.
	AllowStaff(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) error
}

// Exported by subscription, called by learning.
func CheckGrowth(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) error                    // new class or enrollment
func CheckFeature(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, feature Feature) error  // parent invitation
func StudentsChanged(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, before, after int) error
```

- `StudentsChanged` từ chối khi `after > before` mà quá giới hạn hoặc đã hết hạn; nếu được thì ghi `usage`. `learning` tự đếm học sinh của mình rồi truyền số vào, nên không module nào đọc bảng của module khác.
- Thêm em, nhập Excel, ngừng học và quay lại đều giữ `lockStudentList` trước khi đếm. Hai người cùng thêm em cuối cùng thì chỉ một người được. Hiện ngừng học và quay lại chưa giữ khóa này, phải thêm.
- Ghi danh gồm cả duyệt em đang chờ và chuyển lớp. Tạm nghỉ, học lại, học bù và kết thúc không bị chặn.

### API

| API | Nội dung |
| --- | --- |
| `GET /v1/organizations/{organizationId}/subscription` | Gói, ngày hết hạn, trạng thái, số học sinh đã dùng. Chủ và quản trị xem được |
| `GET /v1/plans` (nội bộ) | Các gói đang bán |
| `GET /v1/subscriptions?state=` (nội bộ) | Trung tâm sắp hết hạn, đã hết hạn |
| `GET, POST /v1/organizations/{organizationId}/periods` (nội bộ) | Lịch sử gói; bật kỳ mới, cần lý do |
| `POST /v1/organizations/{organizationId}/periods/{periodId}/stop` (nội bộ) | Dừng một kỳ, cần lý do |

Khi bị chặn, server trả 409 với một trong ba mã: `student_limit_reached` (kèm giới hạn và số đang dùng), `subscription_expired`, `feature_not_included`. Đường dẫn chính thức chốt khi viết `openapi.yaml` và `ops.yaml`.

### Kiểm thử bắt buộc

| Mã | Tình huống |
| --- | --- |
| PLN-01 | Vượt giới hạn hoặc hết hạn vẫn điểm danh, chốt kỳ, ghi tiền và xem dữ liệu được |
| PLN-02 | Còn 1 chỗ, hai người cùng thêm một em: đúng một người được |
| PLN-03 | Nhập Excel 10 em khi còn 9 chỗ: không em nào được thêm, báo còn 9 chỗ |
| PLN-04 | Đủ giới hạn thì không đưa em ngừng học quay lại được; cho một em nghỉ rồi thì được |
| PLN-05 | Dùng thử tạo 24/01: 23:59 ngày 24/04 còn hạn, 00:00 ngày 25/04 hết hạn; 14 ngày sau mới bị giới hạn |
| PLN-06 | Mua sớm khi còn dùng thử: gói mới bắt đầu đúng lúc hết 3 tháng, không hở và không chồng |
| PLN-07 | Cùng tài khoản tạo tổ chức thứ hai: vẫn tạo được nhưng không có 3 tháng mới |
| PLN-08 | Gói không có `parent_accounts`: không mời thêm được, phụ huynh cũ vẫn xem được |
| PLN-09 | Tổ chức A không thấy gói của B; nhân viên hỗ trợ không thấy và không bật được gói |

### Thứ tự làm

Bản dùng thử với người quen ngày 24/01 không cần module này. Nếu Akagi đồng ý, làm giai đoạn 1 sau ngày đó. Mỗi dòng là một pull request.

1. Migration, kỳ dùng thử khi tạo tổ chức và API xem gói.
2. Chặn theo số học sinh, hết hạn và tính năng.
3. Trang quản trị nội bộ: danh sách, bật và dừng gói.
4. Màn hình “Gói dịch vụ” và dải nhắc trong app, kèm trang hướng dẫn.
5. Xuất dữ liệu của trung tâm.

Pull request 1–3 chạm phân quyền hoặc migration, nên cần Akagi duyệt trước khi gộp.

## 6. Cần Akagi quyết định

1. Hết 3 tháng mà chưa mua thì sao: giới hạn dần như mục 3, chỉ cho xem, hay chuyển sang gói miễn phí nhỏ không thời hạn.
2. Giới hạn 300 em trong 3 tháng miễn phí.
3. Giới hạn, tính năng và giá của ba gói trả tiền ở mục 1.

## Phụ lục: bản nháp migration giai đoạn 1

Đã chạy thử trên PostgreSQL 19 sau 13 migration hiện có, với chủ bảng không phải superuser. Các quy tắc ở mục “Database tự chặn” đã được thử bằng dữ liệu giả. Bản nháp mới có gói dùng thử; ba gói trả tiền thêm vào sau khi Akagi chốt mục 6. Khi xây, file trong `backend/migrations/` là bản đúng.

<details>
<summary>Xem SQL</summary>

```sql
-- Gói dịch vụ của tổ chức: giới hạn học sinh, ngày hết hạn và tính năng.
CREATE EXTENSION IF NOT EXISTS btree_gist;   -- để hai kỳ hạn của một tổ chức không chồng nhau
CREATE SCHEMA subscription;

CREATE TABLE subscription.features (          -- chỉ migration được thêm; mỗi mã có một chỗ kiểm tra trong code
  code text PRIMARY KEY,
  description text NOT NULL
);
CREATE TABLE subscription.plans (             -- không sửa giới hạn của gói đã bán: thêm dòng mới, ngừng bán dòng cũ
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  code text NOT NULL,
  name text NOT NULL,
  student_limit int CHECK (student_limit > 0),   -- NULL = không giới hạn
  retired_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX plans_on_sale ON subscription.plans (code) WHERE retired_at IS NULL;
CREATE TABLE subscription.plan_features (
  plan_id uuid NOT NULL REFERENCES subscription.plans(id),
  feature text NOT NULL REFERENCES subscription.features(code),
  PRIMARY KEY (plan_id, feature)
);

CREATE TABLE subscription.periods (           -- tổ chức được dùng gói nào, từ lúc nào đến lúc nào
  organization_id uuid NOT NULL REFERENCES identity.organizations(id),
  id uuid NOT NULL DEFAULT uuidv7(),
  plan_id uuid NOT NULL REFERENCES subscription.plans(id),
  kind text NOT NULL CHECK (kind IN ('TRIAL','PAID','GRANT')),   -- GRANT = VietClass tặng hoặc gia hạn
  starts_at timestamptz NOT NULL,
  ends_at timestamptz NOT NULL,               -- 0 giờ ngày hôm sau của ngày dùng cuối, giờ Việt Nam
  stopped_at timestamptz,                     -- dừng sớm khi đổi gói hoặc bật nhầm; bằng starts_at là hủy cả kỳ
  trial_user_id uuid REFERENCES identity.users(id),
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

CREATE TABLE subscription.usage (             -- số học sinh đang học, để nhân viên nội bộ tư vấn gói mà không mở dữ liệu
  organization_id uuid PRIMARY KEY REFERENCES identity.organizations(id),
  active_students int NOT NULL CHECK (active_students >= 0),
  counted_at timestamptz NOT NULL DEFAULT now()
);

INSERT INTO subscription.features VALUES
  ('staff_accounts', 'Mời nhân viên và giáo viên khác'),
  ('parent_accounts', 'Mời phụ huynh xem lịch, điểm danh và học phí');
INSERT INTO subscription.plans (code, name, student_limit) VALUES ('TRIAL', 'Dùng thử miễn phí', 300);
INSERT INTO subscription.plan_features SELECT p.id, f.code FROM subscription.plans p, subscription.features f;

-- Tổ chức có từ trước nhận 3 tháng tính từ lúc nâng cấp. Migration chạy bằng chủ bảng, mà FORCE khiến
-- chủ bảng cũng bị lọc theo tổ chức, nên tạm tắt trong transaction này.
ALTER TABLE identity.organizations NO FORCE ROW LEVEL SECURITY;
ALTER TABLE identity.memberships NO FORCE ROW LEVEL SECURITY;
ALTER TABLE learning.students NO FORCE ROW LEVEL SECURITY;
WITH owners AS (
  SELECT o.id, o.created_at, (SELECT m.user_id FROM identity.memberships m
    WHERE m.organization_id = o.id AND m.role = 'OWNER' ORDER BY m.status = 'ACTIVE' DESC, m.id LIMIT 1) AS user_id
  FROM identity.organizations o
), first_of_user AS (SELECT DISTINCT ON (user_id) id, user_id FROM owners WHERE user_id IS NOT NULL ORDER BY user_id, created_at, id)
INSERT INTO subscription.periods (organization_id, plan_id, kind, trial_user_id, starts_at, ends_at)
SELECT o.id, p.id, CASE WHEN f.id IS NULL THEN 'GRANT' ELSE 'TRIAL' END, f.user_id, now(),
  (((now() AT TIME ZONE 'Asia/Ho_Chi_Minh')::date + interval '3 months') + interval '1 day') AT TIME ZONE 'Asia/Ho_Chi_Minh'
FROM owners o CROSS JOIN subscription.plans p LEFT JOIN first_of_user f ON f.id = o.id;
INSERT INTO subscription.usage (organization_id, active_students)
SELECT o.id, count(s.id) FILTER (WHERE s.archived_at IS NULL)
FROM identity.organizations o LEFT JOIN learning.students s ON s.organization_id = o.id GROUP BY o.id;
ALTER TABLE identity.organizations FORCE ROW LEVEL SECURITY;
ALTER TABLE identity.memberships FORCE ROW LEVEL SECURITY;
ALTER TABLE learning.students FORCE ROW LEVEL SECURITY;

ALTER TABLE subscription.periods ENABLE ROW LEVEL SECURITY;
ALTER TABLE subscription.periods FORCE ROW LEVEL SECURITY;
ALTER TABLE subscription.usage ENABLE ROW LEVEL SECURITY;
ALTER TABLE subscription.usage FORCE ROW LEVEL SECURITY;
GRANT USAGE ON SCHEMA subscription TO vietedu_app, vietedu_ops;
GRANT SELECT ON subscription.features, subscription.plans, subscription.plan_features TO vietedu_app, vietedu_ops;

-- App của trung tâm chỉ tự tạo được kỳ dùng thử, không tự gia hạn hay bật gói trả tiền
GRANT SELECT, INSERT (organization_id, plan_id, kind, trial_user_id, starts_at, ends_at) ON subscription.periods TO vietedu_app;
CREATE POLICY org_read ON subscription.periods FOR SELECT TO vietedu_app USING (organization_id = platform.current_org());
CREATE POLICY org_trial ON subscription.periods FOR INSERT TO vietedu_app WITH CHECK (
  organization_id = platform.current_org() AND kind = 'TRIAL' AND trial_user_id = platform.current_user_id()
  AND starts_at <= now() AND ends_at <= now() + interval '3 months 2 days'
  AND plan_id IN (SELECT id FROM subscription.plans WHERE code = 'TRIAL'));
GRANT SELECT, INSERT (organization_id, active_students, counted_at), UPDATE (active_students, counted_at)
  ON subscription.usage TO vietedu_app;
CREATE POLICY org_isolation ON subscription.usage TO vietedu_app
  USING (organization_id = platform.current_org()) WITH CHECK (organization_id = platform.current_org());

-- Nhân viên nội bộ có subscription.manage: xem mọi trung tâm, bật kỳ mới, dừng kỳ cũ. Không tạo được kỳ dùng thử.
GRANT SELECT, INSERT (organization_id, id, plan_id, kind, starts_at, ends_at), UPDATE (stopped_at) ON subscription.periods TO vietedu_ops;
GRANT SELECT ON subscription.usage TO vietedu_ops;
CREATE POLICY staff_read ON subscription.periods FOR SELECT TO vietedu_ops
  USING (ops.has_permission(ops.current_staff(), 'subscription.manage'));
CREATE POLICY staff_add ON subscription.periods FOR INSERT TO vietedu_ops
  WITH CHECK (kind <> 'TRIAL' AND ops.has_permission(ops.current_staff(), 'subscription.manage'));
CREATE POLICY staff_stop ON subscription.periods FOR UPDATE TO vietedu_ops
  USING (stopped_at IS NULL AND ops.has_permission(ops.current_staff(), 'subscription.manage'))
  WITH CHECK (stopped_at IS NOT NULL);
CREATE POLICY staff_read ON subscription.usage FOR SELECT TO vietedu_ops
  USING (ops.has_permission(ops.current_staff(), 'subscription.manage'));
```

</details>
