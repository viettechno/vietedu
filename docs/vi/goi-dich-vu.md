---
title: Gói dịch vụ
description: Thiết kế module bán gói theo giới hạn học sinh, ngày hết hạn và tính năng, có 3 tháng miễn phí.
sidebar:
  label: Gói dịch vụ
---

# Gói dịch vụ

Module `subscription` quyết định mỗi tổ chức được có bao nhiêu học sinh, dùng đến ngày nào và dùng tính năng gì. Tổ chức mới có 3 tháng miễn phí. Sau đó đội Viettechno bật gói trả tiền trong trang quản trị nội bộ.

Akagi duyệt thiết kế này ngày 31/12/2026, gồm số học sinh, tính năng và giá của từng gói, và quyết định xây ngay. Phần đã xong nằm ở mục [Thứ tự làm](#thứ-tự-làm).

## 1. Các gói

| Gói               | Học sinh đang học | Giá mỗi tháng | Tính năng |
| ----------------- | ----------------- | ------------- | --------- |
| Dùng thử, 3 tháng | 300               | Miễn phí      | Tất cả    |
| Giáo viên         | 50                | 79.000đ       | Cơ bản    |
| Trung tâm         | 150               | 299.000đ      | Tất cả    |
| Trung tâm Plus    | 500               | 599.000đ      | Tất cả    |

- **Giá** chưa hỏi khách. Nếu khách phản hồi khác thì đổi bảng giá, đơn đã bán giữ giá cũ. Trung tâm lớn hơn 500 em thì lập gói riêng.
- **Gói dùng thử mở hết tính năng** và cho 300 em, vì khách chính là trung tâm 50–300 học sinh. Giới hạn thấp hơn thì họ không thử được bằng cả trung tâm.
- **Gói này thay** mức “miễn phí tới 50 học sinh” không thời hạn trong PRD. Một số đối thủ có gói miễn phí tới 70–100 học sinh, nên giáo viên tự do ít học sinh có thể chọn họ khi hết 3 tháng.

### Tính năng nào được tách theo gói

Mọi gói đều có phần cơ bản: học sinh, nhập Excel và đồng ý của phụ huynh; lớp, lịch học, điểm danh và xếp học bù; học phí tháng, gói buổi, khóa, giảm giá và bảo lưu; VietQR, tin nhắc phí, ghi tiền, công nợ và hoàn tiền; xem và xuất dữ liệu. Không khóa việc điểm danh hay thu tiền để bán gói cao hơn.

Năm tính năng dưới đây có từ gói Trung tâm trở lên:

| Mã                    | Tính năng                    | Chỗ kiểm tra                                            |
| --------------------- | ---------------------------- | ------------------------------------------------------- |
| `staff_accounts`      | Nhân viên và phân quyền      | Mời nhân viên                                           |
| `substitute_teachers` | Giáo viên dạy thay           | Đổi người dạy của một buổi                              |
| `parent_accounts`     | Tài khoản phụ huynh          | Mời phụ huynh                                           |
| `owed_makeups`        | Danh sách buổi còn nợ bù     | Mở danh sách. Xếp học bù từ màn hình điểm danh vẫn được |
| `bulk_cancellation`   | Cho nghỉ nhiều buổi cùng lúc | Hủy nhiều buổi. Hủy từng buổi vẫn được                  |

Hiện Trung tâm Plus chỉ hơn Trung tâm ở số học sinh. Nhiều chi nhánh, tính lương, đối soát sao kê và báo cáo nâng cao dự kiến thuộc gói Plus, chỉ đưa vào bảng giá khi đã dùng được.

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

| Việc                                                     | Còn hạn  | 14 ngày đầu sau khi hết hạn | Sau 14 ngày |
| -------------------------------------------------------- | -------- | --------------------------- | ----------- |
| Xem, sửa và xuất dữ liệu                                 | Được     | Được                        | Được        |
| Điểm danh lớp đang có, chốt học phí, ghi tiền, hoàn tiền | Được     | Được                        | Được        |
| Phụ huynh đã có tài khoản vào xem                        | Được     | Được                        | Được        |
| Thêm học sinh, mở lớp, ghi danh                          | Được     | Được                        | Không       |
| Năm tính năng theo gói ở mục 1                           | Theo gói | Theo gói                    | Không       |

Điểm danh và thu học phí không bao giờ bị khóa vì hết hạn. Nếu khóa, trung tâm mất dấu buổi học và tiền của phụ huynh, và phần mềm mất lòng tin.

Mặt trái là trung tâm không nhận học sinh mới có thể dùng tiếp mà không trả tiền. Trung tâm đang hoạt động gần như luôn có em mới hoặc lớp mới, nên chấp nhận rủi ro này lúc đầu và đo lại sau vài tháng.

**Không dùng chức năng tạm khóa tổ chức cho việc hết hạn.** Tạm khóa chặn cả nhân viên lẫn phụ huynh, chỉ dành cho vi phạm hoặc sự cố.

**Xuất dữ liệu** nằm trong phần Cài đặt, chỉ chủ tải được: một file Excel cho học sinh, lớp và điểm danh, một file cho học phí và tiền. Hết gói vẫn tải được. Mỗi lần tải được ghi vào nhật ký của trung tâm.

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
5. Khách muốn đổi gói ngay thì dừng gói đang dùng rồi bật gói mới từ hôm nay. Ngày bắt đầu được chọn sẵn là ngày đầu tiên chưa có gói, nên mua sớm không mất ngày.

Một tháng tính từ ngày bắt đầu tới trước ngày cùng số của tháng sau: 16/03 đến hết 15/04. Tháng cuối không có ngày đó thì hết ngày cuối tháng.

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

| Bảng                     | Nội dung                                                                                                                                                         | Giai đoạn |
| ------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------- |
| `features`               | Danh mục mã tính năng, chỉ migration được thêm                                                                                                                   | 1         |
| `plans`, `plan_features` | Gói, giới hạn học sinh, tính năng. Có giá mỗi tháng. Đổi giới hạn hoặc giá là thêm gói mới và ngừng bán gói cũ bằng migration; người đã mua giữ nguyên quyền lợi | 1         |
| `periods`                | Tổ chức dùng gói nào, từ lúc nào đến lúc nào: `TRIAL`, `PAID` hoặc `GRANT` (được tặng)                                                                           | 1         |
| `usage`                  | Số học sinh đang học của mỗi tổ chức                                                                                                                             | 1         |
| `orders`, `payments`     | Đơn hàng, sổ tiền chỉ thêm dòng                                                                                                                                  | 2         |

Gói đang dùng là kỳ có `starts_at <= now()` và chưa tới `coalesce(stopped_at, ends_at)`. Trạng thái còn hạn hay hết hạn được tính lúc đọc, nên không cần tác vụ nền chạy lúc nửa đêm. 14 ngày thêm tính từ lúc kỳ gần nhất hết hạn. Tổ chức chưa từng có kỳ nào, hoặc có kỳ bị dừng mà không có kỳ thay thế, thì không có 14 ngày này.

Database tự chặn các trường hợp sau, kể cả khi code có lỗi:

- Hai kỳ của một tổ chức chồng ngày nhau.
- App của trung tâm tự tạo kỳ trả tiền, tạo kỳ dùng thử dài hơn 3 tháng, hoặc sửa kỳ của mình.
- Một tài khoản dùng thử hai lần.
- Nhân viên nội bộ không có `subscription.manage` xem hoặc bật gói, và mở lại kỳ đã dừng.

### Cách các module gọi nhau

`subscription` cần `identity` để kiểm tra quyền, còn `identity` và `learning` cần hỏi gói. Để không import vòng, hai module này khai báo interface `Plans` gồm những gì mình cần và `cmd/server` nối vào `subscription.Rules`, giống `learning.Billing`.

| Hàm của `Rules`  | Khi nào gọi                                                          |
| ---------------- | -------------------------------------------------------------------- |
| `StartTrial`     | `identity` vừa tạo tổ chức, cùng transaction                         |
| `CheckFeature`   | Trước khi dùng một tính năng theo gói                                |
| `CheckGrowth`    | Trước khi mở lớp hoặc ghi danh                                       |
| `StudentsChange` | Trước khi số học sinh đang học thay đổi, kèm số hiện tại và số sẽ có |

- `StudentsChange` từ chối khi số học sinh tăng mà quá giới hạn hoặc đã hết hạn; nếu được thì ghi `usage`. `learning` tự đếm học sinh của mình rồi truyền số vào, nên không module nào đọc bảng của module khác.
- Thêm em, nhập Excel, ngừng học và quay lại đều giữ `lockStudentList` trước khi đếm. Hai người cùng thêm em cuối cùng thì chỉ một người được.
- Ghi danh gồm cả duyệt em đang chờ và chuyển lớp. Tạm nghỉ, học lại, học bù và kết thúc không bị chặn.

### API

| API                                                                        | Nội dung                                                                                                                             |
| -------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------ |
| `GET /v1/organizations/{organizationId}/subscription`                      | Gói, ngày hết hạn, trạng thái, số học sinh đã dùng, các gói đang bán. Cần quyền `subscription.view`, có sẵn ở chủ và quản trị        |
| `GET /v1/plans` (nội bộ)                                                   | Các gói bật được, gồm cả gói dùng thử để tặng thêm thời gian                                                                         |
| `GET /v1/subscriptions?state=` (nội bộ)                                    | Trung tâm hết hạn trong 14 ngày tới (`ENDING`), mới hết hạn (`GRACE`), đang bị giới hạn (`EXPIRED`). Không gồm nơi đã có gói kế tiếp |
| `GET, POST /v1/organizations/{organizationId}/periods` (nội bộ)            | Lịch sử gói; bật kỳ mới, cần lý do                                                                                                   |
| `POST /v1/organizations/{organizationId}/periods/{periodId}/stop` (nội bộ) | Dừng một kỳ, cần lý do                                                                                                               |

Khi bị chặn, server trả 409 với một trong ba mã: `student_limit_reached` (kèm giới hạn và số đang dùng), `subscription_expired`, `feature_not_included`. Đường dẫn chính thức chốt khi viết `openapi.yaml` và `ops.yaml`.

### Kiểm thử bắt buộc

| Mã     | Tình huống                                                                                          |
| ------ | --------------------------------------------------------------------------------------------------- |
| PLN-01 | Vượt giới hạn hoặc hết hạn vẫn điểm danh, chốt kỳ, ghi tiền và xem dữ liệu được                     |
| PLN-02 | Còn 1 chỗ, hai người cùng thêm một em: đúng một người được                                          |
| PLN-03 | Nhập Excel 10 em khi còn 9 chỗ: không em nào được thêm, báo còn 9 chỗ                               |
| PLN-04 | Đủ giới hạn thì không đưa em ngừng học quay lại được; cho một em nghỉ rồi thì được                  |
| PLN-05 | Dùng thử tạo 24/01: 23:59 ngày 24/04 còn hạn, 00:00 ngày 25/04 hết hạn; 14 ngày sau mới bị giới hạn |
| PLN-06 | Mua sớm khi còn dùng thử: gói mới bắt đầu đúng lúc hết 3 tháng, không hở và không chồng             |
| PLN-07 | Cùng tài khoản tạo tổ chức thứ hai: vẫn tạo được nhưng không có 3 tháng mới                         |
| PLN-08 | Gói không có `parent_accounts`: không mời thêm được, phụ huynh cũ vẫn xem được                      |
| PLN-09 | Tổ chức A không thấy gói của B; nhân viên hỗ trợ không thấy và không bật được gói                   |

### Thứ tự làm

Mỗi dòng là một pull request.

| #   | Nội dung                                                          | Trạng thái |
| --- | ----------------------------------------------------------------- | ---------- |
| 1   | Database, 3 tháng miễn phí khi tạo tổ chức, API xem gói           | Xong       |
| 2   | Chặn theo số học sinh, hết hạn và tính năng                       | Xong       |
| 3   | Trang quản trị nội bộ: danh sách, bật và dừng gói                 | Xong       |
| 4   | Màn hình “Gói dịch vụ” và dải nhắc trong app, kèm trang hướng dẫn | Xong |
| 5   | Xuất dữ liệu của trung tâm                                        | Xong       |

Pull request 1–3 chạm phân quyền hoặc migration, nên cần Akagi duyệt trước khi gộp.
