---
title: Nhập lớp từ Excel
description: Tạo nhiều lớp cùng lúc kèm giáo viên và lịch học, từ một file Excel.
audience: ['Chủ', 'Quản trị', 'Lễ tân']
---

Dùng khi trung tâm chuyển từ Excel sang và đã có sẵn nhiều lớp. Chỉ có một hai lớp thì [tạo từng lớp](/lop/tao-lop/) nhanh hơn.

## Các bước

1. [Mời giáo viên](/bat-dau/nhan-vien/) trước và đợi họ nhận lời mời, để lớp có người dạy ngay khi nhập.
2. Vào **Lớp học** và bấm **Nhập từ Excel**.
3. Bấm **Tải file mẫu**, rồi điền mỗi lớp một dòng. Bạn cũng dùng được file của mình nếu tên cột giống file mẫu.
4. Bấm **Chọn file Excel**. Hệ thống đọc file và cho xem trước, chưa lưu gì.
5. Kiểm tra thứ, giờ học và người dạy của từng lớp, rồi bấm **Nhập … lớp**.

![Trang nhập lớp với link tải file mẫu và ví dụ cách ghi lịch](../../../assets/lop/nhap-excel/01-chon-file.png)
![Xem trước: một dòng lỗi, một lớp đã có, hai lớp sẽ được tạo](../../../assets/lop/nhap-excel/02-xem-truoc.png)

## Các cột trong file

| Cột                  | Cách điền                                                                        |
| -------------------- | -------------------------------------------------------------------------------- |
| Tên lớp              | Bắt buộc, không trùng tên lớp đang mở                                            |
| Môn                  | Bắt buộc. Môn chưa có thì hệ thống tự tạo                                        |
| Khóa                 | Không bắt buộc. Xem [khóa là gì](/lop/tao-lop/#khóa-là-gì)                       |
| Giáo viên, Trợ giảng | Không bắt buộc. Ghi tên như trong danh sách nhân viên, nhiều người thì thêm phẩy |
| Lịch học             | Không bắt buộc. Xem cách ghi bên dưới                                            |
| Học từ ngày          | Bắt buộc khi có lịch học. Ghi ngày/tháng/năm                                     |
| Đến ngày             | Không bắt buộc. Để trống nếu lớp học liên tục                                    |

Lớp đã mở từ trước thì ghi ngày bắt đầu cũ, để lịch có đủ các buổi của tháng. Phần mềm nhận ngày trong vòng một năm, nên lớp mở lâu hơn thì ghi một ngày gần đây, ví dụ ngày 1 của tháng này.

## Cách ghi lịch học

Ghi thứ trước, rồi giờ bắt đầu và giờ kết thúc, theo giờ 24. Các buổi khác giờ thì cách nhau bằng dấu chấm phẩy.

| Ghi trong ô              | Phần mềm hiểu là                               |
| ------------------------ | ---------------------------------------------- |
| T2, T4 18:00-19:30       | Thứ Hai và thứ Tư, 18:00 đến 19:30             |
| 2-4-6 18h-19h30          | Thứ Hai, thứ Tư và thứ Sáu, 18:00 đến 19:30    |
| T3 17h30-19h; CN 8h-9h30 | Thứ Ba 17:30 đến 19:00, Chủ nhật 8:00 đến 9:30 |

Chỗ nào chưa chắc thì phần mềm báo lỗi chứ không đoán. Ví dụ "T2-T6" có thể là hai buổi hoặc năm buổi, nên hãy ghi rõ "T2, T6" hoặc "T2, T3, T4, T5, T6".

## Dòng lỗi, lớp đã có và giáo viên chưa rõ

- Dòng có lỗi bị bỏ qua. Bạn nhập các dòng đúng trước, sửa file rồi nhập lại.
- Lớp trùng tên với lớp đang mở cũng bị bỏ qua, nên nhập lại cùng một file không tạo lớp hai lần.
- Tên không khớp nhân viên nào, hoặc có hai người trùng tên, thì lớp vẫn được tạo nhưng chưa có người đó. Bạn mời họ rồi chọn lại file, hoặc cứ nhập rồi bấm **Sửa lớp** để xếp sau.

## Giới hạn

- File phải là `.xlsx`, không đặt mật khẩu, tối đa 2 MB và 200 lớp.
- Chỉ một sheet chứa danh sách lớp.
- File này chỉ tạo lớp. Bước tiếp theo: [chọn cách tính học phí cho lớp](/hoc-phi/hoc-phi-cua-lop/), rồi [thêm học sinh](/lop/ghi-danh/).
