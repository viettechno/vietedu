# E2E

Kịch bản kiểm thử trên trình duyệt, bằng Playwright, với màn hình điện thoại. Cách làm, cách chạy và mọi kịch bản nằm ở [docs/vi/kiem-thu](../../docs/vi/kiem-thu/index.md).

```sh
make e2e-install                 # cài Chromium, một lần
make test-stack-up
make e2e-test                    # tất cả, khoảng 20 giây
make e2e-test GREP=E2E-PAY-001   # một kịch bản
```

- `tests/*.spec.ts`: mỗi test là một kịch bản, tên là `E2E-PAY-001 · <tên kịch bản>`, giống hệt trong tài liệu.
- `src/api.ts`: chuẩn bị dữ liệu qua API. Điều kịch bản cần kiểm tra thì luôn bấm trên trình duyệt.
- Tìm nút và ô theo chữ người dùng thấy (`getByRole`, `getByLabel`), không theo class hay id.
- Không dùng `waitForTimeout`. Chờ điều người dùng chờ, bằng `expect(...)`.
- Sau khi chuyển trang, chờ tiêu đề của trang mới rồi mới điền, vì trang cũ còn hiện thêm một chút và có thể có ô cùng tên.
- Test đạt ở lần thử lại vẫn là lỗi cần sửa.

Test hỏng thì mở báo cáo, có ảnh chụp và từng bước đã bấm: `cd testing/e2e && npx playwright show-report`. Trên CI, báo cáo nằm trong mục Artifacts của lần chạy.
