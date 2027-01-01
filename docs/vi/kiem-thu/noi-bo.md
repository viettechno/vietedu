---
title: "Kịch bản: trang quản trị nội bộ"
description: "Đăng nhập hai bước, mở dữ liệu để hỗ trợ, nhóm quyền, nhật ký và tạm khóa."
sidebar:
  label: Quản trị nội bộ
  order: 11
---

# Kịch bản: trang quản trị nội bộ

Trang này chỉ dành cho nhân viên Viettechno. Lý do phải dài ít nhất 10 ký tự.

### E2E-ADM-001 · Thiết lập tài khoản nội bộ và đăng nhập hai bước

**Ưu tiên:** P1 · **Kiểm tra:** PRD mục 4 · **Chạy bằng:** API + Web

**Chuẩn bị:** người vận hành máy chủ tạo quản trị viên bằng lệnh `create-admin` và nhận link.

**Các bước**

1. Mở link, thêm khóa vào ứng dụng xác thực, đặt mật khẩu, nhập mã 6 số, bấm **Hoàn tất**.
2. Mời một nhân viên. Tạo link thiết lập mới cho người đó, rồi mở link cũ.
3. Đăng xuất. Đăng nhập với mã `000000`, rồi với mã đúng. Dùng lại mã đó.
4. Quản trị viên khóa tài khoản của nhân viên đang đăng nhập.

**Kết quả mong đợi**

- Link cũ hết dùng khi có link mới. Nhân viên chưa ở nhóm nào thì chưa có quyền gì.
- Mã sai bị từ chối. Mỗi mã chỉ dùng một lần.
- Khóa tài khoản thì người đó bị đăng xuất ngay.

### E2E-ADM-002 · Mở dữ liệu của trung tâm để hỗ trợ

**Ưu tiên:** P1 · **Kiểm tra:** PRD ADM-01 · **Chạy bằng:** API + Web

**Chuẩn bị:** nhân viên hỗ trợ. Một trung tâm có lớp, điểm danh và học phí. Một trung tâm khác.

**Các bước**

1. Tìm trung tâm, chọn **Lớp, lịch và điểm danh**, ghi lý do `xem`, rồi lý do đầy đủ. Bấm **Bắt đầu xem**.
2. Trong lượt xem đó, thử mở phần học phí.
3. Mở lượt xem học phí. Thử mở học sinh của trung tâm khác.
4. Đồng nghiệp mở địa chỉ của lượt xem này.
5. Bấm **Xem xong, đóng lại** rồi mở lại địa chỉ cũ. Để lượt còn lại quá 60 phút.

**Kết quả mong đợi**

- Lý do quá ngắn bị từ chối. Lượt xem đếm ngược từ 60 phút.
- Mỗi lượt chỉ xem đúng phần và đúng trung tâm đã chọn. Người khác không dùng được.
- Không thấy số điện thoại hay tên phụ huynh, hay email của chủ.
- Đóng hoặc hết giờ thì không xem được nữa.

### E2E-ADM-003 · Mọi lượt xem đều có trong nhật ký

**Ưu tiên:** P1 · **Kiểm tra:** PRD ADM-02 · **Chạy bằng:** API

**Chuẩn bị:** một quản trị hệ thống và một nhân viên hỗ trợ.

**Các bước**

1. Mỗi người mở một lượt xem ở cùng trung tâm.
2. Quản trị hệ thống mở nhật ký của trung tâm. Nhân viên hỗ trợ thử mở nhật ký.

**Kết quả mong đợi**

- Nhật ký có cả hai người, kèm lý do và thời gian. Quản trị hệ thống không được miễn.
- Nhân viên hỗ trợ không xem được nhật ký.

### E2E-ADM-004 · Nhóm và vai trò đổi quyền ngay

**Ưu tiên:** P1 · **Kiểm tra:** PRD ADM-03, PRD ADM-05 · **Chạy bằng:** API

**Chuẩn bị:** một nhân viên chưa ở nhóm nào, một nhóm trống.

**Các bước**

1. Thêm người đó vào nhóm. Gắn vai trò hỗ trợ cho nhóm, rồi gỡ ra.
2. Cho người đó ở cả nhóm này và nhóm **Hỗ trợ khách hàng**, rồi bỏ từng nhóm.

**Kết quả mong đợi**

- Quyền đổi ngay ở lần bấm kế tiếp, không cần đăng nhập lại.
- Ở hai nhóm thì có quyền của cả hai. Chỉ hết quyền khi bỏ cả hai.
- Nhật ký ghi mọi lần thêm, bỏ người và vai trò.

### E2E-ADM-005 · Luôn còn một quản trị hệ thống

**Ưu tiên:** P1 · **Kiểm tra:** PRD ADM-06 · **Chạy bằng:** API

**Chuẩn bị:** chỉ còn một quản trị hệ thống. Một nhân viên hỗ trợ.

**Các bước**

1. Quản trị hệ thống thử rời nhóm, gỡ vai trò của nhóm, và khóa chính mình.
2. Nhân viên hỗ trợ thử tự vào nhóm quản trị, và thử mời người vào nhóm đó.

**Kết quả mong đợi**

- Bước 1 bị từ chối cả ba lần vì là quản trị cuối cùng.
- Bước 2 bị từ chối: không ai cấp quyền mà mình không có.

### E2E-ADM-006 · Tạm khóa và mở lại một trung tâm

**Ưu tiên:** P1 · **Kiểm tra:** PRD mục 4 · **Chạy bằng:** API

**Chuẩn bị:** trung tâm có chủ, một học sinh và một phụ huynh.

**Các bước**

1. Nhân viên hỗ trợ thử tạm khóa. Quản trị hệ thống tạm khóa, có lý do.
2. Chủ và phụ huynh mở ứng dụng.
3. Quản trị hệ thống mở lại.

**Kết quả mong đợi**

- Chỉ quản trị hệ thống khóa được.
- Khi khóa, chủ và phụ huynh không xem được gì và được báo là đang tạm khóa.
- Mở lại thì dữ liệu còn nguyên.
