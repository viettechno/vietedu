# VietEdu

Phần mềm quản lý lớp, điểm danh và học phí cho giáo viên và trung tâm tại Việt Nam.

- [PRD v1.2](https://claude.ai/artifact/XWEj5DE7SkmatLorTJNBFv)
- [Thiết kế kỹ thuật và kế hoạch 4 tuần](https://claude.ai/artifact/SxTZFB4r3Qqkn8LYrLeUbT)
- [Phiên bản công nghệ](docs/phien-ban.md)
- [Quy tắc khi viết code](AGENTS.md), cho cả người và AI agent

## Chạy ở máy dev

Cần Docker. Muốn chạy hoặc kiểm thử backend ngoài Docker thì cần thêm Go 1.27.

```sh
make up                                  # tạo .env, chạy PostgreSQL và backend
curl http://127.0.0.1:8090/readyz        # {"status":"ok"}
```

| Lệnh | Việc |
| --- | --- |
| `make run` | Chạy backend ngoài Docker (dừng container backend trước: `docker compose stop backend`) |
| `make test` | Kiểm thử nhanh, không cần Docker |
| `make test-integration` | Mọi kiểm thử, kể cả trên PostgreSQL thật |
| `make lint` | golangci-lint |
| `make reset` | Xóa database ở máy dev |

## Cấu trúc

```
api/openapi.yaml          hợp đồng API, viết trước code
backend/cmd/server        chương trình chạy
backend/internal/         identity, learning, finance, bankfeed, notify (nghiệp vụ), platform (dùng chung)
backend/migrations/       migration SQL, nhúng vào chương trình
docs/                     tài liệu kỹ thuật
```

Phần web, triển khai lên VM và sao lưu chưa có.

## Database

Migration chạy bằng tài khoản chủ schema. Backend kết nối bằng tài khoản khác, thuộc role `vietedu_app`, nên luôn chịu row-level security: transaction không khai báo tổ chức thì không thấy dữ liệu của tổ chức nào.
