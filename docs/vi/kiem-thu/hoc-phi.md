---
title: "Kịch bản: học phí"
description: "Học phí tháng, gói buổi, khóa học, bảo lưu, điều chỉnh và dữ liệu đầu kỳ."
sidebar:
  label: Học phí
  order: 7
---

# Kịch bản: học phí

Số tiền mong đợi lấy từ [PRD mục 6.4 và mục 10](../prd-v1.2.md). Test ghi sẵn số tiền, không tự tính lại. Test sai số thì tìm lỗi ở code trước; chỉ đổi số khi quy tắc nghiệp vụ đổi và có người duyệt.

## Học phí tháng

### E2E-TUI-001 · Chốt học phí một tháng

**Ưu tiên:** P1 · **Kiểm tra:** PRD TUI-01 · **Chạy bằng:** API + Web

**Chuẩn bị:** lớp 800.000đ mỗi tháng, tháng trước có 8 buổi, An và Bình. Bản web dùng 1.200.000đ và một em.

**Các bước**

1. Mở **Học phí và công nợ**, chọn tháng trước, xem bản nháp.
2. Bấm **Phát hành** từ 5 máy cùng lúc. Sau đó thử phát hành lần nữa.
3. Mở **Thu tiền và nhắc phí**.

**Kết quả mong đợi**

- Bản nháp nhắc còn buổi chưa điểm danh, và chưa ai nợ gì.
- Chỉ một máy phát hành được, các lần khác báo học phí đã đổi.
- Mỗi em có đúng một khoản và một phiếu, nợ 800.000đ. Cả tháng là 1.600.000đ.

### E2E-TUI-002 · Vào lớp giữa tháng

**Ưu tiên:** P1 · **Kiểm tra:** PRD TUI-02 · **Chạy bằng:** API

**Chuẩn bị:** lớp 800.000đ mỗi tháng, tháng có 8 buổi. An vào khi còn 5 buổi.

**Các bước**

1. Mở học phí của tháng, rồi phát hành.

**Kết quả mong đợi**

- An đóng 500.000đ.

### E2E-TUI-005 · Đổi giá không đổi phiếu cũ

**Ưu tiên:** P1 · **Kiểm tra:** PRD TUI-05 · **Chạy bằng:** API

**Chuẩn bị:** đã phát hành tháng trước với giá 800.000đ.

**Các bước**

1. Đổi giá thành 900.000đ từ đầu tháng này. Giảm 10% cho An.
2. Mở học phí tháng này.

**Kết quả mong đợi**

- Phiếu tháng trước vẫn là 800.000đ, và không hiện trong danh sách bị lệch.
- Tháng này An đóng 810.000đ.

### E2E-TUI-006 · Lớp mở giữa tháng

**Ưu tiên:** P1 · **Kiểm tra:** PRD TUI-06 · **Chạy bằng:** API

**Chuẩn bị:** lớp 800.000đ mỗi tháng, mở ngày 20.

**Các bước**

1. Mở học phí của tháng đó.

**Kết quả mong đợi**

- Kỳ đầu từ ngày 20 tới hết ngày 19 tháng sau, thu trọn 800.000đ.

### E2E-TUI-007 · Trung tâm hủy buổi thì dạy bù, không giảm tiền

**Ưu tiên:** P1 · **Kiểm tra:** PRD TUI-07 · **Chạy bằng:** API

**Chuẩn bị:** lớp 800.000đ mỗi tháng, 8 buổi.

**Các bước**

1. Hủy một buổi, rồi mở học phí của tháng và danh sách nợ buổi bù.

**Kết quả mong đợi**

- Học phí vẫn 800.000đ. Trung tâm nợ An một buổi bù.

### E2E-TUI-016 · Vắng thì giảm tiền hoặc học bù, không được cả hai

**Ưu tiên:** P1 · **Kiểm tra:** PRD ATT-02 · **Chạy bằng:** API

**Chuẩn bị:** lớp A 800.000đ mỗi tháng, 8 buổi, có giảm khi vắng có phép. Lớp B thu gói 12 buổi.

**Các bước**

1. Ghi An ở lớp A vắng có phép. Xem học phí. Xếp An học bù và ghi có mặt. Xem lại học phí.
2. Ghi Bình ở lớp B vắng. Xem số buổi còn lại. Xếp Bình học bù và ghi có mặt. Xem lại.

**Kết quả mong đợi**

- An: 700.000đ khi vắng, trở lại 800.000đ khi đã học bù.
- Bình: còn 12 buổi khi vắng, còn 11 buổi khi đã học bù.

### E2E-TUI-017 · Sửa điểm danh sau khi phát hành

**Ưu tiên:** P1 · **Kiểm tra:** PRD ATT-03 · **Chạy bằng:** API

**Chuẩn bị:** lớp có giảm khi vắng có phép. An đã đóng đủ 800.000đ.

**Các bước**

1. Sửa một buổi của An thành có phép.
2. Ở mục **Học phí bị lệch**, xem trước rồi duyệt tính lại.
3. Cộng thêm 50.000đ mà không ghi lý do, rồi ghi `Tiền sách`.

**Kết quả mong đợi**

- Sau bước 1 tiền chưa đổi. Mục bị lệch ghi từ 800.000đ thành 700.000đ.
- Sau bước 2, sổ có dòng điều chỉnh −100.000đ và An có số dư 100.000đ.
- Điều chỉnh bắt buộc có lý do. Sau bước 3 khoản phí là 750.000đ.

## Gói buổi

### E2E-TUI-003 · Gói buổi thu trước buổi đầu tiên

**Ưu tiên:** P1 · **Kiểm tra:** PRD TUI-03 · **Chạy bằng:** API

**Chuẩn bị:** lớp thu gói 12 buổi, 150.000đ một buổi, buổi đầu sau 5 ngày nữa.

**Các bước**

1. Thêm An vào lớp. Mở học phí của An vài lần.

**Kết quả mong đợi**

- Có đúng một khoản 1.800.000đ, hạn là ngày trước buổi đầu. An còn 12 buổi.

### E2E-TUI-012 · Điểm danh trừ buổi của gói

**Ưu tiên:** P1 · **Kiểm tra:** PRD PKG-01 · **Chạy bằng:** API

**Chuẩn bị:** An có gói 12 buổi.

**Các bước**

1. Ghi An có mặt 5 buổi, đi muộn 1, có phép 1, vắng 1.

**Kết quả mong đợi**

- An còn 6 buổi: chỉ có mặt và đi muộn bị trừ.

### E2E-TUI-013 · Sửa điểm danh trả lại buổi

**Ưu tiên:** P1 · **Kiểm tra:** PRD PKG-02 · **Chạy bằng:** API

**Chuẩn bị:** An có gói 12 buổi, đã có mặt 1 buổi.

**Các bước**

1. Sửa buổi đó thành vắng. Gửi lại đúng yêu cầu đó nhiều lần.

**Kết quả mong đợi**

- Từ 11 buổi trở lại 12 buổi, và vẫn là 12 sau các lần gửi lại.

### E2E-TUI-014 · Nghỉ hẳn khi gói còn buổi

**Ưu tiên:** P1 · **Kiểm tra:** PRD PKG-03 · **Chạy bằng:** API

**Chuẩn bị:** An đã đóng đủ gói 1.800.000đ, học 5 trên 12 buổi.

**Các bước**

1. Cho An nghỉ.
2. Ở danh sách cần xử lý, thử trả 1.000.000đ, rồi trả đúng số được đề nghị.

**Kết quả mong đợi**

- Hệ thống đề nghị 1.050.000đ cho 7 buổi chưa học.
- Số khác bị từ chối. Làm đúng thì An có số dư 1.050.000đ.

### E2E-TUI-015 · Gói sắp hết và học vượt gói

**Ưu tiên:** P1 · **Kiểm tra:** PRD PKG-04, PRD PKG-05 · **Chạy bằng:** API

**Chuẩn bị:** An có gói 12 buổi, lớp có 13 buổi.

**Các bước**

1. Ghi An có mặt 9 buổi, rồi buổi thứ 10.
2. Ghi có mặt đủ 13 buổi. Thu gói mới.

**Kết quả mong đợi**

- Còn 3 buổi thì chưa nhắc. Còn 2 buổi thì An hiện trong danh sách cần đóng gói mới.
- Học vượt ghi là −1. Sau gói mới An còn 11 buổi.

### E2E-TUI-019 · Số buổi còn lại từ trước khi dùng phần mềm

**Ưu tiên:** P2 · **Kiểm tra:** đường đi chính · **Chạy bằng:** API

**Chuẩn bị:** An vừa vào lớp thu gói 12 buổi, đã đóng tiền ở sổ cũ và còn 5 buổi.

**Các bước**

1. Nhập 5 buổi còn lại, giá 90.000đ. Ghi An có mặt một buổi.
2. Bỏ điểm danh đó, rồi hoàn tác số đã nhập.

**Kết quả mong đợi**

- An còn 5 buổi và không nợ gì. Có mặt một buổi thì còn 4.
- Hoàn tác được khi chưa dùng buổi nào.

## Khóa học và bảo lưu

### E2E-TUI-004 · Khóa đóng hai đợt

**Ưu tiên:** P1 · **Kiểm tra:** PRD TUI-04 · **Chạy bằng:** API

**Chuẩn bị:** khóa 3.000.000đ, đợt một 1.000.000đ, đợt hai 2.000.000đ, hạn khác nhau.

**Các bước**

1. Thêm An vào lớp. Mở học phí của An hai lần.

**Kết quả mong đợi**

- Có đúng hai khoản, đúng số tiền và hạn. Mở lại không tạo thêm.

### E2E-TUI-008 · Vào khóa muộn

**Ưu tiên:** P1 · **Kiểm tra:** PRD TUI-08 · **Chạy bằng:** API

**Chuẩn bị:** khóa 3.000.000đ có 24 buổi, đã học 6 buổi.

**Các bước**

1. Thêm An vào lớp từ buổi 7.

**Kết quả mong đợi**

- An đóng 2.250.000đ: 18 trên 24 buổi.

### E2E-TUI-009 · Nghỉ giữa khóa: không trả, trả lại, hoặc bảo lưu

**Ưu tiên:** P1 · **Kiểm tra:** PRD TUI-09 · **Chạy bằng:** API

**Chuẩn bị:** khóa 3.000.000đ có 24 buổi. An đã đóng đủ và học 10 buổi. Làm ba lần, mỗi lần đặt một cách xử lý.

**Các bước**

1. Cho An nghỉ, rồi xử lý phần chưa học nếu hệ thống hỏi.

**Kết quả mong đợi**

- Không trả lại (mặc định): không có gì phải xử lý, không có số dư.
- Trả lại: An có số dư 1.750.000đ.
- Bảo lưu: An giữ 14 buổi, không có số dư.

### E2E-TUI-010 · Học lại bằng số buổi bảo lưu

**Ưu tiên:** P1 · **Kiểm tra:** PRD TUI-10 · **Chạy bằng:** API

**Chuẩn bị:** An đang bảo lưu 14 buổi. Khóa mới cùng chương trình đã học 10 trên 24 buổi.

**Các bước**

1. Thêm An vào khóa mới từ hôm nay.

**Kết quả mong đợi**

- An không phải đóng thêm, và không còn buổi bảo lưu.

### E2E-TUI-011 · Số buổi bảo lưu không đủ

**Ưu tiên:** P1 · **Kiểm tra:** PRD TUI-11 · **Chạy bằng:** API

**Chuẩn bị:** An đang bảo lưu 14 buổi. Khóa mới còn 18 buổi.

**Các bước**

1. Thêm An vào khóa mới.
2. Ở danh sách chờ kế toán, tính tiền phần chênh.

**Kết quả mong đợi**

- Sau bước 1 không có khoản thu nào tự sinh ra. Danh sách ghi 4 buổi, 500.000đ.
- Sau bước 2 An nợ thêm đúng 500.000đ và hết buổi bảo lưu.

## Dữ liệu đầu kỳ

### E2E-TUI-018 · Nhập nợ cũ

**Ưu tiên:** P2 · **Kiểm tra:** đường đi chính · **Chạy bằng:** API

**Chuẩn bị:** An nợ 700.000đ từ trước khi dùng phần mềm.

**Các bước**

1. Nhập nợ cũ, hạn 30 ngày trước, ghi chú `tháng 11`. Gửi lại đúng yêu cầu đó.
2. Mở công nợ quá hạn và tin nhắc phí của An.

**Kết quả mong đợi**

- Chỉ có một khoản nợ cũ.
- Nợ quá hạn là 700.000đ. Tin nhắc ghi “Nợ cũ (tháng 11)” và 700.000đ.
