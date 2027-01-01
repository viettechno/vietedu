---
title: "Kịch bản: học sinh và đồng ý của phụ huynh"
description: "Hồ sơ học sinh, nhập Excel, đồng ý của phụ huynh và xóa hồ sơ."
sidebar:
  label: Học sinh
  order: 4
---

# Kịch bản: học sinh và đồng ý của phụ huynh

Dữ liệu ở đây là của trẻ em, nên chỉ dùng tên và số điện thoại giả.

### E2E-STU-001 · Thêm học sinh với ít thông tin nhất

**Ưu tiên:** P1 · **Kiểm tra:** PRD CON-01 · **Chạy bằng:** API + Web

**Chuẩn bị:** chủ trung tâm.

**Các bước**

1. Mở **Học sinh**, bấm **Thêm học sinh**.
2. Nhập tên học sinh, tên phụ huynh, quan hệ và số điện thoại. Bỏ trống ngày sinh, địa chỉ và mã. Bấm **Thêm học sinh**.
3. Tìm em bằng tên không dấu. Sửa hồ sơ, thêm ngày sinh và địa chỉ.
4. Thêm em khác mà không có số điện thoại lẫn email của phụ huynh.

**Kết quả mong đợi**

- Hồ sơ mở ra, có mã tự đặt và nhãn “Chưa có đồng ý”.
- Tìm không dấu vẫn ra. Ngày sinh và địa chỉ được lưu.
- Bước 4 bị từ chối: cần ít nhất một cách liên hệ.

### E2E-STU-002 · Cảnh báo học sinh có thể trùng

**Ưu tiên:** P2 · **Kiểm tra:** đường đi chính · **Chạy bằng:** API

**Chuẩn bị:** đã có một em.

**Các bước**

1. Thêm em trùng tên và số điện thoại phụ huynh.
2. Xác nhận vẫn thêm.

**Kết quả mong đợi**

- Bước 1 cảnh báo và chưa thêm.
- Sau bước 2 có hai hồ sơ, mã khác nhau.

### E2E-STU-003 · Nhập học sinh từ Excel

**Ưu tiên:** P1 · **Kiểm tra:** PRD IMP-01, PRD IMP-02 · **Chạy bằng:** API + Web

**Chuẩn bị:** file 300 dòng theo mẫu, trong đó 10 dòng thiếu tên phụ huynh. Bản web dùng file 3 dòng có 1 dòng lỗi.

**Các bước**

1. Mở **Nhập từ Excel**, chọn file.
2. Xem trang **Xem trước**, chưa bấm gì. Xem danh sách học sinh ở cửa sổ khác.
3. Bấm **Nhập 290 học sinh**.
4. Chọn lại đúng file đó.

**Kết quả mong đợi**

- Bước 1 chỉ đúng 10 dòng lỗi và cột bị thiếu.
- Bước 2: chưa có học sinh nào được lưu.
- Sau bước 3 có 290 học sinh, 10 dòng lỗi bị bỏ qua.
- Bước 4 không tạo thêm học sinh.

### E2E-STU-004 · Ghi đồng ý cần đủ thông tin

**Ưu tiên:** P1 · **Kiểm tra:** PRD CON-02 · **Chạy bằng:** API

**Chuẩn bị:** một học sinh chưa có đồng ý.

**Các bước**

1. Ghi câu trả lời của phụ huynh nhưng thiếu lần lượt: người trả lời, ngày, bằng chứng, phiên bản mẫu.
2. Ghi đủ, chọn **Đồng ý**.

**Kết quả mong đợi**

- Mỗi lần thiếu đều bị từ chối, trạng thái vẫn “Chưa có đồng ý”.
- Sau bước 2, hồ sơ ghi ai đồng ý và ai ghi lại.

### E2E-STU-005 · Phụ huynh rút đồng ý thì ngừng ghi mới

**Ưu tiên:** P1 · **Kiểm tra:** PRD CON-04 · **Chạy bằng:** API

**Chuẩn bị:** lớp có 2 buổi đã qua, học phí 500.000đ mỗi tháng. Em đã có mặt buổi đầu.

**Các bước**

1. Ghi phụ huynh đồng ý, rồi rút đồng ý.
2. Điểm danh buổi thứ hai. Mở học phí của tháng.
3. Ghi phụ huynh đồng ý lại, rồi điểm danh và phát hành học phí.

**Kết quả mong đợi**

- Bước 2: không điểm danh được. Học phí của em ghi là không thu khoản mới.
- Điểm danh buổi đầu vẫn còn.
- Sau bước 3 mọi việc làm được trở lại, em nợ 500.000đ.

### E2E-STU-006 · Chưa có đồng ý thì chỉ nhắc

**Ưu tiên:** P1 · **Kiểm tra:** PRD CON-03 · **Chạy bằng:** API

**Chuẩn bị:** một em chưa có câu trả lời của phụ huynh, ở lớp 500.000đ mỗi tháng.

**Các bước**

1. Điểm danh, rồi phát hành học phí.

**Kết quả mong đợi**

- Màn hình nhắc là chưa có đồng ý, nhưng cả hai việc đều làm được. Em nợ 500.000đ.

### E2E-STU-007 · Tải rồi xóa hồ sơ học sinh

**Ưu tiên:** P1 · **Kiểm tra:** PRD CON-05 · **Chạy bằng:** API + Web

**Chuẩn bị:** một em có ngày sinh, địa chỉ, 2 buổi học và một phiếu học phí 500.000đ.

**Các bước**

1. Mở **Xóa hồ sơ** của em, bấm **Tải hồ sơ của em trước khi xóa**.
2. Thử xóa khi em còn học và còn nợ.
3. Thu đủ tiền, cho em nghỉ từ hôm qua. Gõ sai mã, rồi gõ đúng mã và bấm **Xóa vĩnh viễn**.
4. Mở hồ sơ, lớp, điểm danh, khoản thu, công nợ và hai file xuất toàn bộ.

**Kết quả mong đợi**

- File tải về có đủ hồ sơ. Chỉ chủ tải và xóa được.
- Bước 2 nói rõ hai việc phải làm trước: còn học và còn nợ.
- Gõ sai mã thì không xóa.
- Bước 4: không nơi nào còn tên, ngày sinh, địa chỉ hay số điện thoại. Số tiền đã phát hành và đã thu không đổi.
- Em chưa học và chưa đóng tiền thì hồ sơ được xóa hẳn.

### E2E-STU-008 · Giáo viên chỉ thấy học sinh của mình

**Ưu tiên:** P1 · **Kiểm tra:** PRD mục 4 · **Chạy bằng:** API

**Chuẩn bị:** lớp 6A của cô Hoa có An; lớp 6B không phải của cô có Bình.

**Các bước**

1. Cô Hoa mở danh sách học sinh và lớp.
2. Cô mở thẳng địa chỉ của Bình và của lớp 6B.
3. Cô mở học phí của An, công nợ và khoản thu.

**Kết quả mong đợi**

- Chỉ thấy An và lớp 6A. Các địa chỉ còn lại bị từ chối.
- Giáo viên không xem được tiền, kể cả của học sinh mình.

### E2E-STU-009 · Liên hệ của phụ huynh

**Ưu tiên:** P2 · **Kiểm tra:** đường đi chính · **Chạy bằng:** API

**Chuẩn bị:** một em có mẹ là liên hệ.

**Các bước**

1. Thêm bố, sửa số điện thoại của bố.
2. Ghi mẹ đồng ý, rồi thử xóa mẹ. Xóa bố.
3. Ở em khác chỉ có một liên hệ, thử xóa liên hệ đó.

**Kết quả mong đợi**

- Số `0988 888 888` được lưu thành `0988888888`.
- Không xóa được người đã trả lời đồng ý, và không xóa được liên hệ cuối cùng.
- Bố bị xóa thì hồ sơ không còn tên bố.
