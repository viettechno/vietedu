---
title: "Kịch bản: điểm danh và học bù"
description: "Điểm danh, sửa điểm danh, học bù và dạy thay."
sidebar:
  label: Điểm danh
  order: 6
---

# Kịch bản: điểm danh và học bù

Trạng thái gồm có mặt, đi muộn, vắng, có phép. Chưa điểm danh không phải là vắng.

### E2E-ATT-001 · Điểm danh một buổi

**Ưu tiên:** P1 · **Kiểm tra:** đường đi chính · **Chạy bằng:** API + Web

**Chuẩn bị:** lớp có một buổi đã qua, 4 học sinh. Bản web dùng 2 em.

**Các bước**

1. Trong lịch học, bấm **Điểm danh**. Bấm **Tất cả có mặt**, rồi sửa từng em thành đi muộn, có phép và vắng.
2. Bấm **Lưu điểm danh**. Gửi lại đúng yêu cầu đó, như khi mạng chập chờn.
3. Tải lại trang.
4. Thử điểm danh một buổi của ngày mai.

**Kết quả mong đợi**

- Buổi được ghi đã hoàn thành, không còn em nào chưa điểm danh, có tên người điểm danh.
- Gửi hai lần chỉ ghi một lần. Tải lại vẫn thấy đúng trạng thái.
- Không điểm danh trước ngày học được.

### E2E-ATT-002 · Sửa điểm danh phải có lý do

**Ưu tiên:** P1 · **Kiểm tra:** PRD mục 6.3 · **Chạy bằng:** API

**Chuẩn bị:** một em đã được điểm danh có mặt.

**Các bước**

1. Sửa thành vắng mà không ghi lý do.
2. Sửa lại, ghi lý do.

**Kết quả mong đợi**

- Bước 1 bị từ chối.
- Lịch sử ghi trạng thái cũ, trạng thái mới, lý do và người sửa.

### E2E-ATT-003 · Hai người cùng sửa điểm danh

**Ưu tiên:** P1 · **Kiểm tra:** không ghi đè ngầm · **Chạy bằng:** API

**Chuẩn bị:** chủ và lễ tân cùng mở một bảng điểm danh.

**Các bước**

1. Chủ sửa một em thành vắng và lưu.
2. Lễ tân, chưa tải lại, sửa em đó thành đi muộn và lưu.

**Kết quả mong đợi**

- Bước 2 bị từ chối và báo điểm danh đã đổi. Em vẫn ghi vắng.

### E2E-ATT-004 · Học bù ở lớp khác

**Ưu tiên:** P1 · **Kiểm tra:** đường đi chính · **Chạy bằng:** API

**Chuẩn bị:** An vắng có phép một buổi 6A. Lớp 6B có hai buổi.

**Các bước**

1. Trước khi ghi An vắng, thử xếp học bù. Ghi An vắng có phép rồi xếp bù vào buổi đầu của 6B.
2. Bỏ học bù, rồi xếp vào buổi thứ hai và điểm danh An có mặt ở đó.
3. Thử sửa buổi 6A của An thành có mặt.

**Kết quả mong đợi**

- Em không vắng thì không xếp bù được.
- An có trong danh sách **còn nợ buổi bù** khi chưa xếp, và hết nợ khi đã xếp hoặc đã học.
- Bảng điểm danh 6B ghi An học bù cho lớp 6A.
- Bước 3 bị từ chối vì An đã học bù.

### E2E-ATT-005 · Dạy thay

**Ưu tiên:** P1 · **Kiểm tra:** đường đi chính · **Chạy bằng:** API

**Chuẩn bị:** cô Hoa dạy 6A, có hai buổi đã qua. Thầy Tú không dạy lớp này.

**Các bước**

1. Thầy Tú mở điểm danh buổi đầu.
2. Xếp thầy Tú dạy thay buổi đầu. Thầy điểm danh buổi đó, rồi mở buổi thứ hai và trang lớp.
3. Cô Hoa điểm danh buổi thứ hai.

**Kết quả mong đợi**

- Trước khi được xếp, thầy Tú không mở được.
- Sau đó thầy chỉ làm được đúng buổi dạy thay, không thấy buổi khác hay hồ sơ lớp.
- Cô Hoa vẫn điểm danh được.

### E2E-ATT-006 · Giáo viên chỉ điểm danh lớp của mình

**Ưu tiên:** P1 · **Kiểm tra:** PRD mục 4 · **Chạy bằng:** API

**Chuẩn bị:** An học 6A của cô Hoa và 6B của người khác. Có một kế toán.

**Các bước**

1. Cô Hoa điểm danh 6A, rồi 6B. Kế toán thử điểm danh 6B.

**Kết quả mong đợi**

- Chỉ lần đầu được. Ở 6B, An vẫn chưa điểm danh.

### E2E-ATT-007 · Chưa điểm danh không phải là vắng

**Ưu tiên:** P1 · **Kiểm tra:** PRD ATT-01 · **Chạy bằng:** API

**Chuẩn bị:** lớp thu gói 12 buổi, có hai buổi đã qua, An và Bình.

**Các bước**

1. Chỉ điểm danh An ở buổi đầu.
2. Xem lịch học, số buổi còn lại và danh sách nợ buổi bù.

**Kết quả mong đợi**

- Lịch ghi buổi đầu còn 1 em, buổi sau còn 2 em chưa điểm danh.
- An còn 11 buổi, Bình còn đủ 12 buổi. Không ai nợ buổi bù.

### E2E-ATT-008 · Buổi học bù bị hủy

**Ưu tiên:** P2 · **Kiểm tra:** đường đi chính · **Chạy bằng:** API

**Chuẩn bị:** An đã được xếp học bù vào một buổi sắp tới của 6B.

**Các bước**

1. Hủy buổi 6B đó.
2. Trong danh sách nợ buổi bù, đánh dấu đã báo phụ huynh.

**Kết quả mong đợi**

- Trung tâm được nhắc báo cho phụ huynh, có tên lớp 6B.
- Sau bước 2 hết nhắc, nhưng An vẫn còn nợ một buổi bù.

### E2E-ATT-009 · Nhắc học phí quá hạn khi điểm danh

**Ưu tiên:** P1 · **Kiểm tra:** PRD mục 4 và 6.4 · **Chạy bằng:** API + Web

**Chuẩn bị:** lớp 6A của cô Hoa có một buổi đã qua, An và Bình. Chủ nhập nợ cũ 500.000đ cho An, hạn đóng hôm qua, và cho Bình, hạn đóng hôm nay. Có một lễ tân. Bản web để hạn của Bình ở tuần sau.

**Các bước**

1. Lễ tân, rồi cô Hoa, mở điểm danh buổi đó.
2. Cô Hoa điểm danh An có mặt.
3. Lễ tân bấm **Xem khoản cần thu** của An.
4. Lễ tân ghi 200.000đ của An, chờ xác nhận, rồi ghi thêm 300.000đ.
5. Chủ bỏ khoản 300.000đ và xác nhận khoản 200.000đ, rồi nhận đủ phần còn lại.

**Kết quả mong đợi**

- Chỉ An có nhãn **Quá hạn học phí**. Bình chưa qua hạn nên không có.
- Lễ tân thấy số tiền 500.000đ và mở được trang thu tiền của An. Cô Hoa chỉ thấy nhãn.
- Điểm danh An vẫn lưu được.
- Ghi 200.000đ thì vẫn nhắc. Tiền chờ xác nhận đủ 500.000đ thì hết nhắc.
- Sau khi bỏ khoản 300.000đ thì nhắc lại, còn 300.000đ. Đóng đủ thì hết nhắc.
