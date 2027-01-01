---
title: "Kịch bản: tài khoản phụ huynh"
description: "Link mời phụ huynh, nhiều con ở nhiều nơi, thu hồi quyền và những gì phụ huynh thấy."
sidebar:
  label: Phụ huynh
  order: 9
---

# Kịch bản: tài khoản phụ huynh

Phụ huynh chỉ xem được con mình, và không thấy ghi chú nội bộ của trung tâm.

### E2E-PAR-001 · Phụ huynh nhận link mời và xem học phí của con

**Ưu tiên:** P1 · **Kiểm tra:** PRD PAR-01 · **Chạy bằng:** API + Web

**Chuẩn bị:** An có số điện thoại của mẹ. Mẹ chưa có tài khoản.

**Các bước**

1. Trung tâm bấm **Mời xem bằng tài khoản** ở hồ sơ của An, gửi link cho mẹ.
2. Mẹ mở link, bấm **Tạo tài khoản**, rồi nhập số điện thoại trung tâm đang lưu và bấm **Nhận quyền xem**.
3. Mẹ mở An, chọn **Học phí**.
4. Người khác mở lại link đó.

**Kết quả mong đợi**

- Trước khi nhận, link chỉ hiện tên trung tâm, không hiện tên học sinh.
- Mẹ thấy An, số tiền còn nợ và mã QR. Hồ sơ của An ghi mẹ đang xem.
- Link chỉ dùng một lần.

### E2E-PAR-002 · Link mời phụ huynh không còn dùng được

**Ưu tiên:** P1 · **Kiểm tra:** PRD PAR-01 · **Chạy bằng:** API

**Chuẩn bị:** An có số điện thoại của mẹ.

**Các bước**

1. Tạo link hai lần, mở link thứ nhất.
2. Hủy link thứ hai, mở nó.
3. Tạo link thứ ba, để quá hạn, mở nó.

**Kết quả mong đợi**

- Cả ba bị từ chối và mẹ không thấy em nào. Hồ sơ ghi link mời đã hết hạn.

### E2E-PAR-003 · Hai con ở hai nơi

**Ưu tiên:** P1 · **Kiểm tra:** PRD PAR-02 · **Chạy bằng:** API

**Chuẩn bị:** mẹ đã xem được An ở trung tâm Sao Mai. Chi học lớp thầy Minh. Bình cũng ở Sao Mai nhưng không phải con của mẹ.

**Các bước**

1. Mẹ nhận thêm link của Chi.
2. Mẹ mở thẳng địa chỉ của Bình, của Chi ở Sao Mai, danh sách học sinh và công nợ.

**Kết quả mong đợi**

- Mẹ thấy cả An và Chi, mỗi em đúng nơi học.
- Mọi địa chỉ ở bước 2 trả 404.

### E2E-PAR-004 · Thu hồi quyền xem có hiệu lực ngay

**Ưu tiên:** P1 · **Kiểm tra:** PRD PAR-04 · **Chạy bằng:** API

**Chuẩn bị:** mẹ đang mở học phí của An.

**Các bước**

1. Trung tâm bấm **Thu hồi quyền xem**.
2. Mẹ mở lại học phí và lịch học mà không đăng nhập lại.

**Kết quả mong đợi**

- Cả hai bị từ chối ngay, và An biến mất khỏi danh sách con.

### E2E-PAR-005 · Link bị chuyển cho người khác

**Ưu tiên:** P1 · **Kiểm tra:** bảo mật · **Chạy bằng:** API

**Chuẩn bị:** link mời của An, chưa dùng.

**Các bước**

1. Người lạ mở link và nhập một số khác.
2. Mẹ mở link và nhập đúng số, viết theo kiểu `+84`.

**Kết quả mong đợi**

- Người lạ bị từ chối, và không thấy gì.
- Mẹ vẫn dùng được link: `+84` và `0` ở đầu là cùng một số.

### E2E-PAR-006 · Phụ huynh thấy gì và không thấy gì

**Ưu tiên:** P1 · **Kiểm tra:** PRD mục 6.8 · **Chạy bằng:** API

**Chuẩn bị:** An có một buổi đã sửa điểm danh với lý do nội bộ, một khoản thu ghi nhầm đã bỏ, và một khoản 200.000đ đã xác nhận cho phiếu 500.000đ.

**Các bước**

1. Mẹ mở học phí và lịch học của An.

**Kết quả mong đợi**

- Còn nợ 300.000đ, có mã QR, và chỉ có một lần đóng tiền.
- Buổi học ghi có phép.
- Không có lý do sửa, khoản ghi nhầm hay tên nhân viên đã ghi.
