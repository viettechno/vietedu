# Trang hướng dẫn sử dụng

Hướng dẫn cho người dùng phần mềm: chủ trung tâm, quản trị, giáo viên, lễ tân, kế toán (Astro Starlight, theo cách của `vietgara-help`). Trang này **công khai**. Tài liệu thiết kế nằm ở `docs/vi` và `docs-site`, không đưa vào đây.

```sh
make run-help                # xem ở http://localhost:4321
make lint-help build-help    # kiểm tra và build, báo lỗi nếu có link hỏng
```

## Viết bài

- Mỗi bài là một file `.md` trong `src/content/docs`. Bài mới cần thêm vào `sidebar` trong `astro.config.mjs`.
- **Chữ đậm chỉ dùng cho chữ có trên màn hình**, như tên nút. Thông báo của phần mềm viết dạng `_"..."_`. `make lint-help` so từng chữ với `web/src`; `…` thay cho phần thay đổi, như con số hay tên. Đổi chữ trên giao diện thì sửa cả hướng dẫn.
- Chỉ viết về tính năng đã có trên `master`.
- Viết "phần mềm", không viết tên sản phẩm.

## Đổi tên sản phẩm

Tên và địa chỉ trang chỉ nằm ở `src/product.mjs`. Sửa ở đó rồi chụp lại ảnh, vì ảnh có tên phần mềm. File này cũng có `indexed`: đang là `false` nên Google không liệt kê trang, đổi thành `true` khi mở cho mọi người.

## Ảnh màn hình

Ảnh được chụp tự động, bằng dữ liệu giả. Chụp lại khi giao diện đổi:

```sh
make docker-up                       # ở thư mục gốc, chạy cả hệ thống
cd help-site
npx playwright install chromium      # lần đầu
npm run screenshots                  # mọi ảnh
ONLY=diem-danh npm run screenshots   # chỉ các ảnh có đường dẫn chứa chữ này
```

`WEB_URL` đổi địa chỉ của phần mềm (mặc định `http://127.0.0.1:8091`), `CHROMIUM_PATH` dùng trình duyệt có sẵn. Mỗi lần chụp tạo một trung tâm giả mới trong database của máy dev; không chạy vào hệ thống thật. Ảnh nằm trong `src/assets`, xem lại trước khi commit.

## Đưa lên Cloudflare

`.github/workflows/deploy-help.yml` chạy khi phát hành một GitHub release: build đúng tag đó rồi đăng lên project Cloudflare Pages `vietedu-help`. Lần đầu workflow tự tạo project. Muốn đăng lại một tag: Actions → Deploy help → Run workflow.

Workflow dùng chung hai secret với `docs-site`: `CLOUDFLARE_API_TOKEN` và `CLOUDFLARE_ACCOUNT_ID`, xem [docs-site/README.md](../docs-site/README.md). Không cần Cloudflare Access vì trang này công khai.
