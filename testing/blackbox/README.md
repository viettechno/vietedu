# Blackbox

Kịch bản kiểm thử qua API, trên hệ thống chạy thật. Bộ này là module Go riêng và không import gì từ `backend`, nên chỉ biết điều người ngoài biết. Cách làm, cách chạy và mọi kịch bản nằm ở [docs/vi/kiem-thu](../../docs/vi/kiem-thu/index.md).

```sh
make test-stack-up
make blackbox-test                       # tất cả, khoảng 10 giây
make blackbox-test RUN=TestPayTooMuch    # một kịch bản
```

- `scenarios/*_test.go`: mỗi test là một kịch bản, có dòng `// Scenario: E2E-PAY-004.` ngay trên.
- `scenarios/actor_test.go`, `center_test.go`, `staff_test.go`: người dùng và những việc chuẩn bị hay dùng.
- `scenarios/contract_test.go`: so mọi câu trả lời với `api/openapi.yaml` và `api/ops.yaml`.
- `scenarios/clock_test.go`: đẩy lùi ngày trong database để không phải chờ hết hạn. Chỗ duy nhất chạm vào database.
- `traceability/`: so kịch bản, test và tiêu chí nghiệm thu với nhau, không cần hệ thống đang chạy.

Chạy cả bộ quá ba lần trong 15 phút thì trang quản trị nội bộ chặn vì thử quá nhiều (lỗi 429). Chạy `make test-stack-restart` để xóa bộ đếm.

Số tiền mong đợi ghi sẵn theo PRD. Test sai số thì tìm lỗi ở code trước, xem [AGENTS.md](../../AGENTS.md).
