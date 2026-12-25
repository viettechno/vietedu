# VietEdu

Phần mềm quản lý lớp, điểm danh và học phí cho giáo viên và trung tâm tại Việt Nam.

- [PRD v1.2](docs/vi/prd-v1.2.md)
- [Thiết kế kỹ thuật và kế hoạch 4 tuần](docs/vi/thiet-ke-ky-thuat.md)
- [Triển khai, sao lưu và khôi phục](docs/vi/van-hanh.md)
- [Phiên bản công nghệ](docs/vi/phien-ban.md)
- [Quy tắc khi viết code](AGENTS.md), cho cả người và AI agent

## Chạy ở máy dev

Cần Docker. Muốn chạy hoặc kiểm thử ngoài Docker thì cần thêm Go 1.27 và Node 26.

```sh
make docker-up    # tạo .env, chạy PostgreSQL, backend, web và hộp thư giả
```

Rồi mở http://127.0.0.1:8091. Email hệ thống gửi (xác minh, đặt lại mật khẩu, lời mời) nằm trong hộp thư giả ở http://127.0.0.1:8092, không gửi ra ngoài.

Backend cần `PUBLIC_URL` để tạo link. Khi `MAIL_PROVIDER` để trống, hệ thống không gửi email: lời mời vẫn dùng được bằng cách tự gửi link, còn quên mật khẩu thì chưa lấy lại được.

| Lệnh | Việc |
| --- | --- |
| `make check` | Mọi kiểm tra mà CI chạy. Chạy trước khi mở pull request |
| `make run` | Chạy backend ngoài Docker (dừng container backend trước: `make docker-down-backend`) |
| `make run-web` | Chạy web có tự tải lại khi sửa code |
| `make api` | Sinh lại kiểu TypeScript sau khi sửa `api/openapi.yaml` |
| `make test-unit` | Kiểm thử nhanh, không cần Docker |
| `make test-integration` | Mọi kiểm thử, kể cả trên PostgreSQL thật |
| `make test-web`, `make lint-web` | Kiểm thử và kiểm tra code web |
| `make run-docs` | Xem trang tài liệu ở http://localhost:4321 |
| `make run-help` | Xem trang hướng dẫn sử dụng ở http://localhost:4321 |
| `make run-landing` | Xem trang giới thiệu ở http://localhost:4321 |
| `make lint` | golangci-lint đúng phiên bản của CI, tự cài vào `./bin` ở lần đầu |
| `make smoke` | Build image và chạy thử cả hệ thống trên database trống, không đụng dữ liệu dev |
| `make test-deploy` | Chạy thử cài máy chủ, cập nhật, sao lưu và khôi phục với kho S3 giả, khoảng 3 phút |
| `make docker-clean` | Xóa database ở máy dev |

`make help` liệt kê mọi lệnh.

### Gửi email thật bằng Mailjet

Máy dev luôn dùng `MAIL_PROVIDER=smtp` với hộp thư giả. Trên máy chủ:

1. Trong Mailjet, thêm tên miền gửi ở **Senders & domains**, rồi tạo bản ghi DNS SPF và DKIM mà Mailjet đưa ra, cùng một bản ghi DMARC. Mỗi tên miền chỉ được có một bản ghi SPF.
2. Tạo cặp khóa API riêng cho từng môi trường, không dùng chung với VietGara.
3. Đặt `MAIL_PROVIDER=mailjet`, `MAIL_FROM_ADDRESS`, `MAIL_FROM_NAME`, `MAILJET_API_KEY` và `MAILJET_SECRET_KEY`. Không đưa khóa vào repo.

## Cấu trúc

```
api/openapi.yaml          hợp đồng API, viết trước code
backend/cmd/server        chương trình chạy
backend/internal/         identity, learning, finance, bankfeed, notify, ops (nghiệp vụ), platform (dùng chung)
backend/migrations/       migration SQL, nhúng vào chương trình
web/                      ứng dụng web: React, Vite, Tailwind; Caddy phục vụ
deploy/                   chạy trên máy chủ thật, sao lưu và khôi phục
docs/vi/                  tài liệu thiết kế
docs-site/                trang web nội bộ hiển thị docs/vi, xem docs-site/README.md
help-site/                trang web hướng dẫn sử dụng, công khai, xem help-site/README.md
landing-site/             trang giới thiệu sản phẩm, chưa đăng, xem landing-site/README.md
```

## Database

Migration chạy bằng tài khoản chủ schema. Backend kết nối bằng tài khoản khác, thuộc role `vietedu_app`, nên luôn chịu row-level security: transaction không khai báo tổ chức thì không thấy dữ liệu của tổ chức nào.

Nếu backend bị tắt ngang lúc đang chạy migration, lần chạy sau sẽ dừng với lỗi `Dirty database version N`. PostgreSQL đã tự hủy phần dở dang của migration đó, trừ khi file có lệnh `COMMIT` hoặc `CONCURRENTLY`. Kiểm tra lại, chạy `make migrate-force VERSION=<N-1>`, rồi khởi động lại backend. Nếu `N` là 1 thì dùng `VERSION=-1`.
