# Quy tắc khi viết code

Áp dụng cho cả người và AI agent.

## Ranh giới module

- Mỗi module trong `backend/internal/` giữ một schema PostgreSQL. Không đọc hay ghi bảng của module khác; gọi interface Go của module đó.
- Chỉ import package gốc của module khác, không import package con. `platform` không import module nghiệp vụ. `boundaries_test.go` kiểm tra import; phần SQL phải tự soát khi duyệt.

## Database

- Mọi truy vấn dữ liệu của tổ chức chạy trong `db.InOrg`. Không tự gọi `set_config`.
- Migration đã vào `master` thì không sửa; thêm file mới, có cả `.up.sql` và `.down.sql`.
- Bảng mới của tổ chức cần đủ: khóa chính `(organization_id, id)`, khóa ngoại ghép `organization_id`, `ENABLE` và `FORCE ROW LEVEL SECURITY`, policy `TO vietedu_app` theo `platform.current_org()`, và `GRANT` cho `vietedu_app`. Quyền không tự cấp cho bảng mới.
- RLS không phân biệt người dùng trong cùng tổ chức. Phụ huynh chỉ xem con mình, giáo viên chỉ xem lớp mình là việc của code, và phải có kiểm thử.
- Trang quản trị nội bộ kết nối bằng tài khoản thuộc `vietedu_ops`, không bao giờ thuộc `vietedu_app`. Bảng mới không cấp cho `vietedu_ops`, trừ khi nhân viên VietClass cần xem qua phiên hỗ trợ.

## Tiền và số buổi

- Tiền là số nguyên VND (`bigint`, `int64`), không dùng số thực.
- Sổ, phân bổ, điều chỉnh và nhật ký chỉ thêm dòng. Sửa sai bằng dòng đảo.
- Công thức học phí là hàm thuần: không đọc database hay đồng hồ.
- Không sửa kết quả mong đợi của kiểm thử tiền để cho qua. Đổi phải có lý do nghiệp vụ và người duyệt.

## Dữ liệu cá nhân

- Chỉ dùng dữ liệu giả ở máy dev, kiểm thử và CI.
- Log không chứa tên, số điện thoại, email, số tài khoản hay URL đầy đủ.

## Web

- Làm cho màn hình điện thoại trước. Nút bấm cao ít nhất 44px.
- Dữ liệu từ server đi qua TanStack Query và `web/src/api/`. Kiểu dữ liệu sinh từ OpenAPI bằng `make api`, không viết tay.
- Ẩn nút trên giao diện không phải là phân quyền; server luôn tự kiểm tra.

## Quy trình

- Viết `api/openapi.yaml` (hoặc `api/ops.yaml` cho trang quản trị nội bộ) và kiểm thử trước, rồi mới viết code. API nghiệp vụ nằm dưới `/v1`.
- Pull request nhỏ, trong một module, vào `master`. Thay đổi ở tiền, phân quyền và migration cần một người khác duyệt.
- Đổi điều người dùng thấy thì sửa kịch bản trong `docs/vi/kiem-thu` và test cùng mã trong `testing/`.
- Trước khi mở pull request: `make check` (mọi kiểm tra mà CI chạy).
- Comment trong code Go viết bằng tiếng Anh; tài liệu và comment SQL viết bằng tiếng Việt.
