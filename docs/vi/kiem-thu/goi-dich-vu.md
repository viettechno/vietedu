---
title: "Kịch bản: gói dịch vụ"
description: "Dùng thử, giới hạn học sinh, tính năng theo gói và hết hạn."
sidebar:
  label: Gói dịch vụ
  order: 10
---

# Kịch bản: gói dịch vụ

Mã “Gói PLN” là ca kiểm thử trong [thiết kế gói dịch vụ](../goi-dich-vu.md#kiểm-thử-bắt-buộc).

### E2E-PLN-001 · Trung tâm mới được dùng thử

**Ưu tiên:** P1 · **Kiểm tra:** đường đi chính · **Chạy bằng:** API

**Chuẩn bị:** trung tâm vừa tạo, có một học sinh.

**Các bước**

1. Mở **Gói dịch vụ**.

**Kết quả mong đợi**

- Gói là dùng thử, đang còn hạn, tối đa 300 học sinh, bắt đầu từ hôm nay, đang dùng 1.
- Có bảng ba gói để chọn: Giáo viên, Trung tâm, Trung tâm Plus.

### E2E-PLN-002 · Đủ số học sinh của gói

**Ưu tiên:** P1 · **Kiểm tra:** Gói PLN-02, Gói PLN-03, Gói PLN-04 · **Chạy bằng:** API

**Chuẩn bị:** trung tâm ở gói 50 học sinh, đang có 49 em.

**Các bước**

1. Nhập file Excel có 2 em.
2. 5 người cùng thêm một em.
3. Cho một em ngừng học, thêm em khác, rồi cho em cũ học lại.

**Kết quả mong đợi**

- Bước 1 bị từ chối cả file, báo giới hạn 50 và đang dùng 49.
- Bước 2 đúng một người thêm được.
- Bước 3 thêm được em thay chỗ, nhưng em cũ không học lại được vì đã đủ 50.

### E2E-PLN-003 · Tính năng mà gói không có

**Ưu tiên:** P1 · **Kiểm tra:** Gói PLN-08 · **Chạy bằng:** API

**Chuẩn bị:** trung tâm đã có một phụ huynh và một giáo viên, rồi chuyển sang gói Giáo viên.

**Các bước**

1. Thử mời phụ huynh, mời nhân viên, xem nợ buổi bù, xếp dạy thay và cho nghỉ nhiều ngày.
2. Phụ huynh và giáo viên cũ mở ứng dụng.

**Kết quả mong đợi**

- Bước 1 báo gói chưa có tính năng này, cả năm lần.
- Phụ huynh vẫn xem được học phí, giáo viên vẫn mở được lớp.

### E2E-PLN-004 · Mỗi người chỉ dùng thử một lần

**Ưu tiên:** P2 · **Kiểm tra:** Gói PLN-07 · **Chạy bằng:** API

**Chuẩn bị:** một người đã có trung tâm đang dùng thử.

**Các bước**

1. Tạo trung tâm thứ hai.

**Kết quả mong đợi**

- Tạo được, nhưng trung tâm mới không có gói và ghi hết hạn.

### E2E-PLN-005 · Hết hạn vẫn làm được việc hằng ngày

**Ưu tiên:** P1 · **Kiểm tra:** PRD PLN-01, Gói PLN-01, Gói PLN-05 · **Chạy bằng:** API

**Chuẩn bị:** trung tâm có An đang học và còn nợ. Test đổi ngày hết hạn trong database, vì không thể đợi 3 tháng.

**Các bước**

1. Hết hạn được 5 ngày: thêm học sinh.
2. Hết hạn được 15 ngày: thêm học sinh, thêm lớp.
3. Vẫn ở ngày 15: điểm danh, xác nhận tiền, phát hành học phí, xuất dữ liệu.

**Kết quả mong đợi**

- 14 ngày đầu sau khi hết hạn vẫn thêm được.
- Bước 2 bị từ chối vì gói đã hết hạn.
- Bước 3 làm được hết.
- Mốc 23:59 và 00:00 của ngày hết hạn do kiểm thử của module `subscription` giữ.

### E2E-PLN-006 · Nhân viên Viettechno bật gói

**Ưu tiên:** P1 · **Kiểm tra:** Gói PLN-06, Gói PLN-09 · **Chạy bằng:** API

**Chuẩn bị:** trung tâm đang dùng thử. Một quản trị hệ thống và một nhân viên hỗ trợ.

**Các bước**

1. Quản trị hệ thống bật gói Trung tâm 2 tháng, bắt đầu từ ngày cuối của bản dùng thử.
2. Bật lại từ ngày trống đầu tiên, từ 5 máy cùng lúc.
3. Hủy gói đó với lý do quá ngắn, rồi lý do đầy đủ.
4. Nhân viên hỗ trợ mở phần gói.

**Kết quả mong đợi**

- Bước 1 bị từ chối vì chồng ngày. Bước 2 chỉ tạo một gói, nối ngay sau bản dùng thử.
- Chủ trung tâm thấy gói sắp tới. Hủy xong thì không còn.
- Nhân viên hỗ trợ không xem và không bật được gói.
- Trung tâm vừa hết hạn hiện trong danh sách cần gọi.
