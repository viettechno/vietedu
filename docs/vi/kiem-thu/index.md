---
title: Kiểm thử blackbox và e2e
description: Cách viết, cách chạy và danh sách kịch bản kiểm thử của Viettechno Edu.
sidebar:
  label: Cách làm và cách chạy
  order: 1
---

# Kiểm thử blackbox và e2e

Kịch bản kiểm thử nhìn hệ thống như người dùng nhìn: không biết code bên trong, chỉ biết điều phải xảy ra. Mỗi kịch bản viết một lần ở đây, rồi có test tự động mang cùng mã. Cách làm lấy theo `vietgara-docs`, `vietgara-backend` và `vietgara-e2e`.

## Các tầng kiểm thử

| Tầng | Kiểm tra gì | Ở đâu | Lệnh |
| --- | --- | --- | --- |
| Đơn vị và tích hợp | Từng hàm, từng module, ranh giới module, row-level security | `backend`, `web` | `make test-integration`, `make test-web` |
| Blackbox qua API | Quy tắc nghiệp vụ, số tiền, phân quyền, cô lập dữ liệu, bấm cùng lúc | [testing/blackbox](../../../testing/blackbox/README.md) | `make blackbox-test` |
| E2E trên trình duyệt | Các đường đi chính, bấm thật trên màn hình điện thoại | [testing/e2e](../../../testing/e2e/README.md) | `make e2e-test` |
| Thủ công | Việc máy không làm thay được, như quét QR bằng ứng dụng ngân hàng | Kịch bản ghi **Thủ công** | |

Quy tắc và số tiền kiểm tra qua API, vì chạy nhanh và chỉ ra đúng chỗ sai. Trình duyệt chỉ kiểm tra điều API không thấy: nút có bấm được không, người dùng có đi hết được việc của mình không.

## Cách chạy

Cần Docker, Go và Node. Hệ thống để thử có database, cổng và hộp thư giả riêng, nên không đụng dữ liệu ở máy dev.

```sh
make test-e2e        # dựng hệ thống, chạy cả hai bộ, rồi xóa
```

Khi đang viết test thì giữ hệ thống chạy và chỉ chạy bộ cần thiết:

```sh
make test-stack-up
make blackbox-test RUN=TestPayTooMuch
make e2e-test GREP=E2E-PAY-001
make test-stack-down
```

Ứng dụng ở `http://127.0.0.1:18101`, trang quản trị nội bộ ở cổng 18104, hộp thư giả ở cổng 18102. Người kiểm thử thủ công cũng dùng hệ thống này. Code backend hay web đổi thì chạy lại `make test-stack-up`.

Hai bộ cùng tạo quản trị viên nội bộ, nên chạy lần lượt, không chạy cùng lúc.

## Dữ liệu mẫu

Mỗi test tự tạo trung tâm và người dùng mới, không dựa vào dữ liệu có sẵn hay thứ tự chạy. Người kiểm thử thủ công cũng tạo mới như phần **Chuẩn bị** của kịch bản.

- **Người và trung tâm:** chỉ dùng tên bịa, email `@example.test`, số điện thoại bịa. Không dùng dữ liệu của người thật.
- **Trung tâm:** mới đăng ký, loại Trung tâm, đang dùng thử.
- **Ngày học:** tháng trước, vì tháng đó đã xong. Nhờ vậy số tiền đúng vào mọi ngày trong năm.
- **Chờ hết hạn:** link mời, gói dịch vụ và lượt xem hỗ trợ được đẩy lùi ngày trong database. Đây là chỗ duy nhất test chạm vào database, và chỉ để chuẩn bị.

## Cách viết một kịch bản

Mã có dạng `E2E-<PHẦN>-<SỐ>`. Mã đã dùng thì không dùng lại cho việc khác.

- **Ưu tiên:** P1 hỏng thì không phát hành, gồm tiền, phân quyền, dữ liệu cá nhân và đường đi chính. P2 hỏng thì sửa trong đợt phát hành. P3 thì ghi lại để sửa sau.
- **Kiểm tra:** mã nghiệm thu trong [PRD mục 10](../prd-v1.2.md#10-tiêu-chí-nghiệm-thu) viết là `PRD TUI-01`, trong [gói dịch vụ](../goi-dich-vu.md#kiểm-thử-bắt-buộc) viết là `Gói PLN-02`. Số của hai loại mã không liên quan nhau: E2E-PAY-001 kiểm tra PRD PAY-02.
- **Chạy bằng:** API, Web, API + Web hoặc Thủ công. Với **API + Web**, bộ API kiểm tra mọi kết quả, còn bộ Web kiểm tra phần người dùng thấy.

Tính năng mới thì viết kịch bản trước, rồi viết test. `make traceability` báo lỗi nếu:

- kịch bản ghi có test mà không có, hoặc test không có kịch bản;
- test web khác tên với kịch bản, hoặc bị bỏ qua;
- mã nghiệm thu không có kịch bản nào và không có trong bảng dưới đây.

Ngoài ra `make blackbox-test` so mọi câu trả lời với `api/openapi.yaml` và `api/ops.yaml`, và báo lỗi nếu dưới 95% số API từng được gọi thành công.

## Mã nghiệm thu chưa có kịch bản

| Mã | Lý do |
| --- | --- |
| PRD ORG-02 | Không thấy được từ bên ngoài khi chưa có giao diện nhiều chi nhánh. Kiểm thử tích hợp của module `identity` và `learning` kiểm tra quy tắc này |
| PRD ADM-04 | Chưa làm vai trò kế toán nội bộ và kinh doanh |
| PRD PAR-03 | Chưa làm yêu cầu liên kết do phụ huynh gửi |
| PRD STM-01 | Chưa làm nhập sao kê |
| PRD STM-02 | Chưa làm nhập sao kê |
| PRD STM-03 | Chưa làm nhập sao kê |
| PRD OFF-01 | Chưa làm điểm danh khi mất mạng |
| PRD OFF-02 | Chưa làm điểm danh khi mất mạng |
| PRD OFF-03 | Chưa làm điểm danh khi mất mạng. Xung đột khi có mạng ở E2E-ATT-003 |
| PRD OFF-04 | Chưa làm điểm danh khi mất mạng |
| PRD TCH-01 | Chưa làm bảng số buổi dạy |
| PRD EXP-01 | Chưa làm phần chi phí |

## Kiểm thử trước khi phát hành

1. CI đạt, gồm cả hai bộ tự động.
2. Làm các kịch bản **Thủ công** trên điện thoại iPhone và Android thật.
3. Lập một issue cho lần phát hành, ghi commit, người thử, ngày, thiết bị, và mã của kịch bản không đạt. Mỗi lỗi là một issue riêng.
4. Còn kịch bản P1 không đạt thì không phát hành.
