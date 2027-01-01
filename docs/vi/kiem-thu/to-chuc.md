---
title: "Kịch bản: trung tâm và nhân viên"
description: "Cô lập dữ liệu, lời mời nhân viên và quyền của từng vai trò."
sidebar:
  label: Trung tâm
  order: 3
---

# Kịch bản: trung tâm và nhân viên

Gồm yêu cầu quan trọng nhất: trung tâm này không thấy dữ liệu của trung tâm kia.

### E2E-ORG-001 · Trung tâm khác không đọc và không sửa được gì

**Ưu tiên:** P1 · **Kiểm tra:** PRD ORG-01 · **Chạy bằng:** API

**Chuẩn bị:** trung tâm A có học sinh, lớp, buổi học, học phí, khoản thu, nhân viên và lời mời. Người lạ làm chủ trung tâm B.

**Các bước**

1. Người lạ gọi **mọi** API có mã tổ chức trong `api/openapi.yaml`, với mã của A.
2. Gọi lại, lần này với mã tổ chức của B nhưng mã học sinh, lớp, phiếu… của A.
3. Gửi các yêu cầu đầy đủ: thêm và đổi tên học sinh, xác nhận tiền, điểm danh ở A.

**Kết quả mong đợi**

- Mọi lần đọc trả 404. Mọi lần ghi bị từ chối.
- Câu trả lời không chứa tên ai ở A.
- Dữ liệu của A không đổi. B không có thêm học sinh.

### E2E-ORG-002 · Mời giáo viên vào làm

**Ưu tiên:** P1 · **Kiểm tra:** đường đi chính · **Chạy bằng:** API + Web

**Chuẩn bị:** chủ trung tâm. Một giáo viên chưa có tài khoản.

**Các bước**

1. Mở **Nhân viên**, nhập email, chọn vai trò **Giáo viên**, bấm **Tạo lời mời**.
2. Trên máy của giáo viên, mở link, nhập tên và mật khẩu, bấm **Tạo tài khoản và tham gia**.
3. Mời chính email đó vào trung tâm thứ hai. Người khác mở link này khi chưa đăng nhập.

**Kết quả mong đợi**

- Link chỉ rõ tên trung tâm và vai trò. Người nhận vào được ngay với vai trò giáo viên.
- Giáo viên thấy lịch học và lớp, không thấy **Học phí**, **Nhân viên** hay **Cài đặt**.
- Link dùng lại thì bị từ chối.
- Email đã có tài khoản thì phải đăng nhập mới nhận được; có link thôi thì chưa đủ.

### E2E-ORG-003 · Lời mời không còn dùng được

**Ưu tiên:** P2 · **Kiểm tra:** dữ liệu sai · **Chạy bằng:** API

**Chuẩn bị:** chủ trung tâm.

**Các bước**

1. Mời một email hai lần, mở link thứ nhất.
2. Hủy lời mời thứ hai, mở link của nó.
3. Mời lần nữa, cho quá 7 ngày, mở link.

**Kết quả mong đợi**

- Cả ba link bị từ chối như nhau.
- Danh sách nhân viên ghi lời mời cuối đã hết hạn.

### E2E-ORG-004 · Ngừng nhân viên có hiệu lực ngay

**Ưu tiên:** P1 · **Kiểm tra:** PRD ORG-03 · **Chạy bằng:** API

**Chuẩn bị:** lễ tân đang đăng nhập.

**Các bước**

1. Chủ bấm **Ngừng làm việc**. Lễ tân mở danh sách học sinh mà không đăng nhập lại.
2. Chủ cho làm lại với vai trò giáo viên. Người đó thử thêm học sinh.
3. Chủ thử ngừng chính mình.

**Kết quả mong đợi**

- Bước 1 bị từ chối ngay, và trung tâm biến mất khỏi danh sách nơi làm việc.
- Bước 2 bị từ chối vì vai trò mới không có quyền này.
- Bước 3 bị từ chối: trung tâm luôn có chủ.

### E2E-ORG-005 · Từng vai trò làm được gì

**Ưu tiên:** P1 · **Kiểm tra:** PRD mục 4 · **Chạy bằng:** API

**Chuẩn bị:** một trung tâm có đủ chủ, quản trị, kế toán, lễ tân và giáo viên. Một học sinh còn nợ.

**Các bước**

1. Từng người thử từng việc trong danh sách dưới đây.
2. Quản trị thử mời một kế toán.

**Kết quả mong đợi**

- Chỉ chủ: đổi thông tin trung tâm, đổi tài khoản nhận tiền, xuất toàn bộ dữ liệu.
- Chủ và quản trị: mời nhân viên, xem gói dịch vụ.
- Chủ, quản trị và lễ tân: thêm học sinh, tạo lớp.
- Chủ, quản trị và kế toán: đặt cách tính học phí, xem học phí của tháng.
- Mọi người trừ giáo viên: ghi khoản thu chờ xác nhận. Chỉ chủ và kế toán xác nhận được tiền.
- Bước 2 bị từ chối: không ai cấp quyền mà mình không có.

### E2E-ORG-006 · Giáo viên tự do chuyển thành trung tâm

**Ưu tiên:** P2 · **Kiểm tra:** đường đi chính · **Chạy bằng:** API

**Chuẩn bị:** một người mở nơi dạy loại **Cá nhân**, có một học sinh.

**Các bước**

1. Thử mời nhân viên.
2. Chuyển thành trung tâm, rồi mời lại.
3. Thử chuyển ngược về cá nhân.

**Kết quả mong đợi**

- Bước 1 bị từ chối. Sau khi chuyển thì mời được, và học sinh cũ vẫn còn.
- Không chuyển ngược được.

### E2E-ORG-007 · Chưa đăng nhập thì không gọi được API nào

**Ưu tiên:** P1 · **Kiểm tra:** bảo mật · **Chạy bằng:** API

**Chuẩn bị:** người chưa đăng nhập.

**Các bước**

1. Gọi mọi API của ứng dụng và của trang quản trị nội bộ, trừ các API công khai như đăng nhập, đăng ký và xem lời mời.

**Kết quả mong đợi**

- Mọi lần gọi trả 401.

### E2E-ORG-008 · Trang web khác không mượn được phiên đăng nhập

**Ưu tiên:** P1 · **Kiểm tra:** bảo mật · **Chạy bằng:** API

**Chuẩn bị:** chủ trung tâm đang đăng nhập.

**Các bước**

1. Gửi yêu cầu thêm học sinh kèm phiên đó, nhưng từ một trang web khác.
2. Xem cookie mà server đặt khi đăng nhập.

**Kết quả mong đợi**

- Bước 1 bị từ chối, không có học sinh mới.
- Cookie có `HttpOnly` và `SameSite=Lax`.
