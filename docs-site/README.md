# Trang tài liệu nội bộ

Hiển thị `docs/vi` thành trang web có mục lục và tìm kiếm (Astro Starlight), theo cách của `vietgara-docs` và `vietmath-docs`. Trang này **không công khai**: phải đăng nhập qua Cloudflare Access.

```sh
make run-docs                # xem ở http://localhost:4321
make lint-docs build-docs    # kiểm tra và build, báo lỗi nếu có link hỏng
```

## Thêm tài liệu

1. Tạo file `.md` trong `docs/vi`, mở đầu bằng `title` và `sidebar.label` như các file đang có. Giữ dòng `# Tiêu đề` để đọc trên GitHub.
2. Thêm tên file (bỏ đuôi, bỏ dấu chấm) vào `sidebar` trong `astro.config.mjs`, và một dòng vào `docs/vi/index.md`.

Link giữa các tài liệu viết như link file `.md` bình thường.

## Đưa lên Cloudflare

`.github/workflows/deploy-docs.yml` chạy khi phát hành một GitHub release: build đúng tag đó rồi đăng lên project Cloudflare Pages `vietedu-docs`. Merge vào `master` không đăng gì. Muốn đăng lại một tag: Actions → Deploy docs → Run workflow.

Trước mỗi lần đăng, `scripts/check-access.sh` mở thử địa chỉ chính và địa chỉ xem trước của project. Nếu một trong hai không bị Cloudflare Access chặn, workflow dừng và không đăng gì.

### Cài đặt lần đầu

1. Trong Settings → Secrets and variables → Actions của repo, thêm hai secret giống `vietgara-docs`: `CLOUDFLARE_API_TOKEN` (quyền Account → Cloudflare Pages → Edit) và `CLOUDFLARE_ACCOUNT_ID`.
2. Phát hành release đầu tiên. Workflow tạo project trống, in ra địa chỉ rồi dừng vì chưa có Access.
3. Trong Cloudflare Zero Trust → Access → Applications, thêm một ứng dụng self-hosted cho cả `vietedu-docs.pages.dev` và `*.vietedu-docs.pages.dev` (dùng đúng địa chỉ workflow in ra), chỉ cho email của nhóm.
4. Chạy lại workflow với tag đó.
