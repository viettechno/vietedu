---
title: "Kịch bản: thu tiền, nhắc phí và công nợ"
description: "Ghi và xác nhận tiền, mã VietQR, tin nhắc, số dư, hoàn tiền và công nợ."
sidebar:
  label: Thu tiền
  order: 8
---

# Kịch bản: thu tiền, nhắc phí và công nợ

Quy tắc gốc: ghi nhận chưa phải là đã thu. Chỉ khi chủ hoặc kế toán xác nhận thì nợ mới giảm. Trừ khi ghi khác, An có một phiếu 500.000đ.

### E2E-PAY-001 · Ghi nhận học phí đã đóng đủ

**Ưu tiên:** P1 · **Kiểm tra:** PRD PAY-02 · **Chạy bằng:** API + Web

**Chuẩn bị:** lễ tân, và phụ huynh đã có tài khoản. Bản web dùng phiếu 1.200.000đ.

**Các bước**

1. Lễ tân ghi đã nhận 500.000đ. Lễ tân thử tự xác nhận. Phụ huynh mở học phí của con.
2. Chủ mở **Thu tiền và nhắc phí** và xác nhận khoản đó.
3. Với một phiếu khác, chủ chọn **Đã nhận đủ** và xác nhận thẳng.

**Kết quả mong đợi**

- Sau bước 1, An vẫn nợ 500.000đ. Cả trung tâm và phụ huynh đều thấy 500.000đ chờ xác nhận. Lễ tân không xác nhận được.
- Xác nhận rồi thì phiếu hết nợ ở cả hai phía và rời danh sách **Còn phải thu**.

### E2E-PAY-002 · Xác nhận nhiều khoản: được hết hoặc không khoản nào

**Ưu tiên:** P1 · **Kiểm tra:** PRD PAY-03 · **Chạy bằng:** API

**Chuẩn bị:** An và Bình mỗi em có một phiếu 500.000đ.

**Các bước**

1. Xác nhận cả hai, trong đó khoản của Bình đã cũ.
2. Tải lại rồi xác nhận lại cả hai.

**Kết quả mong đợi**

- Bước 1 bị từ chối, và khoản của An cũng không được ghi.
- Sau bước 2 có hai khoản thu, không còn phiếu nào phải thu.

### E2E-PAY-003 · Xác nhận hai lần chỉ tính một lần

**Ưu tiên:** P1 · **Kiểm tra:** PRD PAY-04 · **Chạy bằng:** API

**Chuẩn bị:** An có khoản 500.000đ chờ xác nhận. Bình có phiếu 500.000đ chưa ghi gì.

**Các bước**

1. Bấm xác nhận khoản của An từ 5 máy cùng lúc.
2. Ghi và xác nhận thẳng phiếu của Bình từ 5 máy cùng lúc.

**Kết quả mong đợi**

- Mỗi bước chỉ một máy làm được. Cả hai em hết nợ và không có số dư thừa.

### E2E-PAY-004 · Phụ huynh chuyển thừa

**Ưu tiên:** P1 · **Kiểm tra:** PRD PAY-05 · **Chạy bằng:** API

**Chuẩn bị:** phiếu 500.000đ.

**Các bước**

1. Xác nhận 600.000đ.

**Kết quả mong đợi**

- Phiếu hết nợ. An có số dư 100.000đ.

### E2E-PAY-005 · Phụ huynh chuyển thiếu

**Ưu tiên:** P1 · **Kiểm tra:** PRD PAY-06 · **Chạy bằng:** API

**Chuẩn bị:** phiếu 500.000đ.

**Các bước**

1. Xác nhận 300.000đ, rồi 200.000đ.

**Kết quả mong đợi**

- Sau lần đầu còn nợ 200.000đ và phiếu vẫn mở. Sau lần hai phiếu hết nợ.

### E2E-PAY-006 · Hủy một khoản đã xác nhận

**Ưu tiên:** P1 · **Kiểm tra:** PRD PAY-07 · **Chạy bằng:** API

**Chuẩn bị:** phiếu 500.000đ, đã xác nhận 600.000đ.

**Các bước**

1. Hủy xác nhận mà không ghi lý do, rồi ghi lý do. Hủy lần nữa.

**Kết quả mong đợi**

- Hủy bắt buộc có lý do, và chỉ hủy được một lần.
- An nợ lại 500.000đ, số dư về 0. Khoản thu vẫn còn trong lịch sử, có người hủy và lý do.

### E2E-PAY-007 · Soạn tin nhắc phí có mã QR

**Ưu tiên:** P1 · **Kiểm tra:** PRD REM-01 · **Chạy bằng:** API + Web

**Chuẩn bị:** phiếu 500.000đ, chưa có tài khoản nhận tiền. Bản web dùng phiếu 1.200.000đ.

**Các bước**

1. Mở tin nhắc.
2. Thêm tài khoản Vietcombank `0011 0022 33`, xác nhận 300.000đ, rồi mở lại tin.
3. Bấm **Sao chép tin nhắn**, quay lại danh sách.

**Kết quả mong đợi**

- Bước 1 không có mã QR.
- Tin có tên em, 200.000đ còn nợ, ngân hàng, số tài khoản và mã phiếu. Tin không nhắc số gốc 500.000đ.
- Mã QR theo chuẩn VietQR, có đúng 200.000đ và mã phiếu.
- Tin trong bộ nhớ tạm giống trên màn hình. Danh sách ghi ngày đã mở tin.

### E2E-PAY-008 · Dùng số dư cho tháng sau

**Ưu tiên:** P1 · **Kiểm tra:** PRD mục 6.6 · **Chạy bằng:** API

**Chuẩn bị:** An đóng 900.000đ cho phiếu 500.000đ.

**Các bước**

1. Phát hành tháng này, 500.000đ.
2. Bấm trừ số dư từ 5 máy cùng lúc.

**Kết quả mong đợi**

- Sau bước 1, số dư 400.000đ vẫn còn: không tự trừ.
- Sau bước 2, chỉ trừ một lần. An còn nợ 100.000đ.

### E2E-PAY-009 · Hoàn số dư cho phụ huynh

**Ưu tiên:** P1 · **Kiểm tra:** PRD mục 6.6 · **Chạy bằng:** API

**Chuẩn bị:** An có số dư 400.000đ.

**Các bước**

1. Hoàn 400.001đ. Hoàn 300.000đ từ 5 máy cùng lúc.
2. Hủy khoản thu đã tạo ra số dư đó.
3. Hoàn tác lần hoàn tiền. Quản trị thử hoàn tiền.

**Kết quả mong đợi**

- Không hoàn quá số dư. Chỉ một máy hoàn được, số dư còn 100.000đ.
- Bước 2 bị từ chối vì tiền đã trả lại phụ huynh.
- Hoàn tác thì số dư về 400.000đ, và lịch sử vẫn ghi cả hai dòng. Quản trị không có quyền hoàn tiền.

### E2E-PAY-010 · Tổng công nợ khớp từng phiếu

**Ưu tiên:** P1 · **Kiểm tra:** PRD RPT-01 · **Chạy bằng:** API

**Chuẩn bị:** An, Bình, Chi mỗi em một phiếu 500.000đ. An đã đóng 200.000đ, Bình đóng 650.000đ và có 1.000đ chờ xác nhận.

**Các bước**

1. Mở công nợ, danh sách phiếu còn phải thu, và file xuất tài chính.

**Kết quả mong đợi**

- Tổng nợ 800.000đ ở cả ba cách cộng: tổng, từng phiếu và từng em. Số dư 150.000đ.
- File xuất có cùng số liệu.

### E2E-PAY-011 · Chỉ chủ đổi được tài khoản nhận tiền

**Ưu tiên:** P1 · **Kiểm tra:** PRD mục 4 · **Chạy bằng:** API

**Chuẩn bị:** trung tâm có quản trị và kế toán.

**Các bước**

1. Chủ nhập tài khoản. Quản trị và kế toán thử đổi.
2. Chủ nhập số tài khoản sai dạng `12-34`.

**Kết quả mong đợi**

- Chỉ chủ đổi được. Số sai dạng bị từ chối, tài khoản cũ vẫn giữ nguyên.

### E2E-PAY-012 · Rút lại khoản ghi nhầm trước khi xác nhận

**Ưu tiên:** P2 · **Kiểm tra:** PRD mục 6.6 · **Chạy bằng:** API

**Chuẩn bị:** lễ tân đã ghi 500.000đ, chưa xác nhận.

**Các bước**

1. Quản trị thử bỏ khoản đó. Lễ tân bỏ khoản mình ghi, có lý do.

**Kết quả mong đợi**

- Chỉ người ghi, chủ và kế toán bỏ được. An vẫn nợ 500.000đ, không còn gì chờ xác nhận.

### E2E-PAY-013 · Quét mã QR bằng ứng dụng ngân hàng thật

**Ưu tiên:** P1 · **Kiểm tra:** PRD PAY-01 · **Chạy bằng:** Thủ công

**Chuẩn bị:** điện thoại có ít nhất ba ứng dụng ngân hàng khác nhau. Trung tâm thử dùng tài khoản nhận tiền thật của người kiểm thử. Không lưu ảnh chụp có số tài khoản vào repo.

**Các bước**

1. Mở tin nhắc phí, quét mã trên màn hình bằng từng ứng dụng.
2. Bấm **Tải ảnh QR**, gửi ảnh qua Zalo, rồi quét ảnh đã nhận.
3. Dừng ở màn hình xác nhận chuyển tiền, không chuyển.

**Kết quả mong đợi**

- Mỗi ứng dụng hiện đúng ngân hàng, số tài khoản, số tiền còn nợ và mã phiếu ở nội dung.
- Ghi tên và phiên bản từng ứng dụng đã thử vào kết quả.
