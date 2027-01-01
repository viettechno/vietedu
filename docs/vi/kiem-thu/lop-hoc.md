---
title: "Kịch bản: lớp và lịch học"
description: "Lịch hằng tuần, dời và hủy buổi, ghi danh, chuyển lớp và kết thúc lớp."
sidebar:
  label: Lớp học
  order: 5
---

# Kịch bản: lớp và lịch học

Giờ trong lịch là giờ Việt Nam.

### E2E-CLS-001 · Tạo lớp có lịch hằng tuần và thêm học sinh

**Ưu tiên:** P1 · **Kiểm tra:** đường đi chính · **Chạy bằng:** API + Web

**Chuẩn bị:** một học sinh.

**Các bước**

1. Mở **Tạo lớp**, nhập tên `Toán 6A`, môn `Toán`, một buổi 18:00 dài 90 phút mỗi tuần. Bấm **Tạo lớp**.
2. Bấm **Thêm học sinh**, chọn em, bấm **Thêm 1 học sinh**.
3. Mở lịch học của hai tuần tới, hai lần.
4. Đổi giờ thành 19:30 từ tuần sau.
5. Thử đặt hai buổi chồng giờ. Thử tạo lớp khác tên `toán 6a`.

**Kết quả mong đợi**

- Mỗi tuần có đúng một buổi, đúng thứ và giờ. Mở lại không sinh thêm buổi.
- Buổi tuần này vẫn 18:00, từ tuần sau là 19:30.
- Bước 5 bị từ chối cả hai.

### E2E-CLS-002 · Dời, hủy và thêm buổi

**Ưu tiên:** P1 · **Kiểm tra:** đường đi chính · **Chạy bằng:** API

**Chuẩn bị:** lớp có hai buổi sắp tới, cách nhau một tuần.

**Các bước**

1. Dời buổi đầu vào đúng lúc buổi sau đang diễn ra, rồi dời sang ngày trống.
2. Hủy buổi sau mà không ghi lý do, rồi ghi lý do.
3. Thêm một buổi lẻ.

**Kết quả mong đợi**

- Không dời chồng lên buổi khác được. Buổi đã dời vẫn nhớ ngày ban đầu.
- Hủy buổi bắt buộc có lý do.
- Lịch có đủ ba buổi: đã dời, mới thêm và đã hủy.

### E2E-CLS-003 · Học sinh mới phải chờ duyệt

**Ưu tiên:** P2 · **Kiểm tra:** PRD ENR-01 · **Chạy bằng:** API

**Chuẩn bị:** lớp đặt **Học sinh mới phải chờ duyệt**.

**Các bước**

1. Thêm An và Bình.
2. Duyệt An, từ chối Bình.

**Kết quả mong đợi**

- Sau bước 1, lớp có 0 học sinh và 2 em chờ duyệt.
- Sau bước 2, lớp có 1 học sinh, không còn ai chờ.

### E2E-CLS-004 · Tạm nghỉ rồi học lại

**Ưu tiên:** P1 · **Kiểm tra:** PRD ENR-02 · **Chạy bằng:** API

**Chuẩn bị:** lớp 800.000đ mỗi tháng, tháng trước có 8 buổi. An có mặt buổi đầu.

**Các bước**

1. Cho An tạm nghỉ từ buổi 3, học lại từ buổi 5.
2. Mở điểm danh buổi 1 và buổi 3, rồi học phí của tháng.

**Kết quả mong đợi**

- Vẫn là một lần ghi danh, có ngày bắt đầu và kết thúc tạm nghỉ.
- Buổi 1 vẫn ghi có mặt. Buổi 3 không có An.
- Học phí là 600.000đ: 6 trên 8 buổi.

### E2E-CLS-005 · Chuyển lớp

**Ưu tiên:** P2 · **Kiểm tra:** đường đi chính · **Chạy bằng:** API

**Chuẩn bị:** An học 6A từ 10 ngày trước. Có lớp 6B.

**Các bước**

1. Chuyển An sang 6B từ hôm nay.
2. Thêm An vào 6B lần nữa.

**Kết quả mong đợi**

- Ở 6A, An nghỉ từ hôm qua. Ở 6B, An học từ hôm nay. Không có ngày nào học cả hai.
- Bước 2 bị từ chối.

### E2E-CLS-006 · Nhập lớp từ Excel

**Ưu tiên:** P2 · **Kiểm tra:** đường đi chính · **Chạy bằng:** API

**Chuẩn bị:** có giáo viên Trần Lan. File ba lớp: 6A có giáo viên `cô Trần Lan` và lịch `T2 18h-19h30`; 6B không có lịch; Lý 8 ghi lịch `tối thứ hai`.

**Các bước**

1. Xem trước file, rồi nhập.
2. Nhập lại đúng file đó.

**Kết quả mong đợi**

- Xem trước ghi hai lớp đúng và một lớp lỗi, chưa lưu gì.
- Sau khi nhập có hai lớp. 6A đúng giáo viên và học lúc 18:00.
- Bước 2 không tạo thêm lớp.

### E2E-CLS-007 · Cho nghỉ nhiều ngày

**Ưu tiên:** P1 · **Kiểm tra:** đường đi chính · **Chạy bằng:** API

**Chuẩn bị:** hai lớp học hằng ngày, trong 4 ngày tới.

**Các bước**

1. Mở **Cho nghỉ nhiều ngày**, chọn hai ngày đầu, lý do `Nghỉ Tết`. Trước khi bấm, lịch bị người khác đổi.
2. Tải lại rồi bấm lại.

**Kết quả mong đợi**

- Bước 1 bị từ chối, không buổi nào bị hủy.
- Sau bước 2, đúng 4 buổi của hai lớp bị hủy, 4 buổi sau vẫn còn.

### E2E-CLS-008 · Kết thúc lớp và cho học sinh ngừng học

**Ưu tiên:** P2 · **Kiểm tra:** đường đi chính · **Chạy bằng:** API

**Chuẩn bị:** lớp học hằng ngày, từ hai hôm trước tới 5 hôm sau. An đang học.

**Các bước**

1. Thử cho An ngừng học ở trung tâm.
2. Kết thúc lớp từ hôm nay, rồi cho An ngừng học.
3. Thử thêm buổi vào lớp đã kết thúc.

**Kết quả mong đợi**

- Bước 1 bị từ chối vì An còn trong lớp.
- Các buổi sau hôm nay biến mất, 3 buổi đã qua vẫn còn. Lớp chuyển sang danh sách đã kết thúc.
- An chuyển sang danh sách ngừng học.
- Bước 3 bị từ chối.
