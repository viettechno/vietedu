---
title: "Kịch bản: tài khoản và đăng nhập"
description: "Đăng ký, đăng nhập, xác minh email và quên mật khẩu."
sidebar:
  label: Tài khoản
  order: 2
---

# Kịch bản: tài khoản và đăng nhập

Chữ **đậm** là nút hoặc ô trên màn hình. Cách chạy và dữ liệu mẫu ở [trang kiểm thử](index.md).

### E2E-IAM-001 · Đăng ký và mở trung tâm

**Ưu tiên:** P1 · **Kiểm tra:** đường đi chính · **Chạy bằng:** API + Web

**Chuẩn bị:** một email chưa có tài khoản.

**Các bước**

1. Mở `/dang-ky`, nhập họ tên, email và mật khẩu, bấm **Tạo tài khoản**.
2. Chọn **Trung tâm**, đặt tên `Trung tâm Hoa Mai`, bấm **Tạo**.

**Kết quả mong đợi**

- Sau bước 1, trang “Bạn dạy theo cách nào?” mở ra. Email chưa xác minh vẫn dùng được.
- Sau bước 2, trang của trung tâm mở ra, ghi “Vai trò của bạn: Chủ” và có nút **Nhân viên**.

### E2E-IAM-002 · Đăng nhập và đăng xuất

**Ưu tiên:** P1 · **Kiểm tra:** đường đi chính · **Chạy bằng:** API + Web

**Chuẩn bị:** một tài khoản, đang đăng nhập trên máy khác.

**Các bước**

1. Đăng nhập bằng mật khẩu sai, rồi bằng một email không có tài khoản.
2. Đăng nhập đúng, sao lại cookie `session`, rồi bấm **Đăng xuất**.
3. Mở lại một trang cần đăng nhập. Gửi lại cookie đã sao.

**Kết quả mong đợi**

- Bước 1 báo “Email hoặc mật khẩu chưa đúng.” cho cả hai trường hợp, không nói sai ở đâu.
- Bước 3 về trang đăng nhập. Cookie cũ không dùng được nữa.
- Máy khác vẫn đăng nhập.

### E2E-IAM-003 · Xác minh email

**Ưu tiên:** P2 · **Kiểm tra:** đường đi chính · **Chạy bằng:** API

**Chuẩn bị:** hai tài khoản, mới đăng ký.

**Các bước**

1. Mở email “Xác minh email” của tài khoản thứ nhất trong hộp thư giả.
2. Dùng link đó khi chưa đăng nhập, rồi khi đăng nhập bằng tài khoản thứ hai.
3. Dùng link khi đăng nhập đúng tài khoản.

**Kết quả mong đợi**

- Bước 2 bị từ chối cả hai lần, và link chưa mất.
- Sau bước 3, tài khoản được ghi là đã xác minh email.

### E2E-IAM-004 · Quên mật khẩu

**Ưu tiên:** P1 · **Kiểm tra:** đường đi chính · **Chạy bằng:** API + Web

**Chuẩn bị:** một tài khoản, đang đăng nhập trên một máy.

**Các bước**

1. Ở trang đăng nhập, bấm **Quên mật khẩu?**, nhập email, bấm **Gửi link đặt lại**.
2. Mở link trong email. Thử mật khẩu dễ đoán `12345678`, rồi đặt mật khẩu mới.
3. Mở lại link đó. Đăng nhập bằng mật khẩu cũ, rồi mật khẩu mới.

**Kết quả mong đợi**

- `12345678` bị từ chối, và link vẫn dùng được.
- Đổi xong thì mọi máy bị đăng xuất.
- Link chỉ dùng một lần. Chỉ mật khẩu mới đăng nhập được.

### E2E-IAM-005 · Quên mật khẩu không cho biết ai có tài khoản

**Ưu tiên:** P2 · **Kiểm tra:** bảo mật · **Chạy bằng:** API

**Chuẩn bị:** một email có tài khoản và một email không có.

**Các bước**

1. Xin đặt lại mật khẩu cho từng email.

**Kết quả mong đợi**

- Hai câu trả lời giống hệt nhau, cả mã trạng thái lẫn nội dung.

### E2E-IAM-006 · Đăng ký với dữ liệu sai

**Ưu tiên:** P2 · **Kiểm tra:** dữ liệu sai · **Chạy bằng:** API

**Chuẩn bị:** một email đã có tài khoản.

**Các bước**

1. Đăng ký lần lượt với: email đã có, email sai dạng, mật khẩu quá ngắn, mật khẩu `password`, tên chỉ có dấu cách.

**Kết quả mong đợi**

- Mỗi lần báo đúng lỗi của ô đó, không tạo tài khoản và không đăng nhập.

### E2E-IAM-007 · Không dò được mật khẩu

**Ưu tiên:** P1 · **Kiểm tra:** bảo mật · **Chạy bằng:** API

**Chuẩn bị:** một tài khoản.

**Các bước**

1. Từ một địa chỉ mạng, đăng nhập sai 10 lần, rồi nhập đúng mật khẩu.
2. Từ địa chỉ khác, đăng nhập đúng.

**Kết quả mong đợi**

- Lần thứ 11 bị chặn vì thử quá nhiều, dù mật khẩu đúng.
- Chủ tài khoản ở nơi khác không bị khóa.

### E2E-IAM-008 · Mở một trang khi chưa đăng nhập rồi quay lại đúng trang đó

**Ưu tiên:** P2 · **Kiểm tra:** đường đi chính · **Chạy bằng:** Web

**Chuẩn bị:** chủ trung tâm, chưa đăng nhập trên máy này.

**Các bước**

1. Mở thẳng trang **Thêm học sinh** của trung tâm.
2. Đăng nhập.

**Kết quả mong đợi**

- Bước 1 hiện trang đăng nhập.
- Sau bước 2, trang **Thêm học sinh** mở ra, không phải trang chủ.
