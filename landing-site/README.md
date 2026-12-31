# Trang giới thiệu sản phẩm

Một trang cho chủ trung tâm nhỏ và giáo viên tự do (Astro). Trang chỉ được đăng bằng tay, khi chủ sản phẩm đồng ý.

```sh
make run-landing                   # xem ở http://localhost:4321
make lint-landing build-landing    # kiểm tra và build, báo lỗi nếu có link hỏng
```

## Trước khi mở cho mọi người

Mọi thứ cần đổi nằm ở `src/product.mjs`:

- `name`: tên sản phẩm. Không viết tên này ở chỗ khác trong `src`, `make lint-landing` sẽ báo lỗi. Đổi tên thì đổi cả ở `web/src/product.ts`, `help-site/src/product.mjs` và `backend/internal/identity/emails.go`.
- `site`: địa chỉ của trang. Tên miền phải được gắn vào project Cloudflare trước khi đăng.
- `signupUrl`: địa chỉ đăng ký dùng thử. Đang là Zalo của Viettechno, theo liên hệ Akagi đưa ngày 31/12/2026. Để `null` thì trang không có nút đăng ký và ghi là chưa mở.
- `contact`: Zalo, điện thoại và email ở cuối trang. Đổi thì đổi cả ở `web/src/product.ts` và `help-site/src/content/docs/tro-giup/cau-hoi-thuong-gap.md`.
- `indexed`: đang là `false` nên Google không liệt kê trang.

Biểu tượng `public/icon-192.png` chép từ `web/public`.

## Viết nội dung

- Chỉ viết về tính năng đã có trên `master`. Phần mềm chưa làm được gì thì nói rõ ở "Câu hỏi thường gặp".
- Không ghi giá, số khách hàng hay lời khen khi chưa có thật.
- Khi có thêm tính năng, đọc lại câu hỏi thường gặp, ví dụ câu về ngân hàng và về mạng.

## Ảnh và sổ điểm danh

- Ảnh màn hình lấy thẳng từ `help-site/src/assets`, chụp lại ở đó thì trang này đổi theo. Thanh trên cùng của ảnh có tên phần mềm nên bị cắt đi và vẽ lại bằng `name`.
- Sổ điểm danh ở đầu trang tính bằng `src/fee.ts`, phải ra cùng kết quả với `backend/internal/finance/formula.go`. Đổi công thức học phí theo tháng thì sửa cả hai.

## Đưa lên Cloudflare

Khác với hai trang kia, phát hành release **không** đăng trang này. Muốn đăng: Actions → Deploy landing → Run workflow, để nguyên `master` hoặc điền một tag. Địa chỉ của trang nằm trong kết quả bước "Create the Pages project if it is missing". Workflow dùng chung hai secret Cloudflare với `docs-site`.
