---
title: Nhập học sinh từ Excel
description: Điền file mẫu, xem trước, sửa dòng lỗi và nhập cả danh sách.
audience: ['Chủ', 'Quản trị', 'Lễ tân']
---

## Các bước

1. Vào **Học sinh** và bấm **Nhập từ Excel**.
2. Bấm **Tải file mẫu**, rồi điền danh sách. Bạn cũng dùng được file của mình nếu tên cột giống file mẫu.
3. Bấm **Chọn file Excel**. Hệ thống đọc file và cho xem trước, chưa lưu gì.
4. Xem các dòng có lỗi và các dòng có thể trùng.
5. Bấm **Nhập … học sinh**.

![Trang Nhập từ Excel với link tải file mẫu](../../../assets/hoc-sinh/nhap-excel/01-chon-file.png)
![Xem trước: một dòng lỗi, một dòng có thể trùng, ba dòng sẵn sàng](../../../assets/hoc-sinh/nhap-excel/02-xem-truoc.png)

## Các cột trong file

| Cột                                              | Cách điền                                                         |
| ------------------------------------------------ | ----------------------------------------------------------------- |
| Họ và tên học sinh                               | Bắt buộc                                                          |
| Tên phụ huynh                                    | Bắt buộc                                                          |
| Số điện thoại phụ huynh, Email phụ huynh         | Cần ít nhất một trong hai                                         |
| Quan hệ với học sinh                             | Mẹ, Bố, Người giám hộ hoặc Khác. Bắt buộc khi phụ huynh đã đồng ý |
| Phụ huynh đã đồng ý                              | Bắt buộc, ghi Có hoặc Chưa                                        |
| Hình thức đồng ý, Ngày đồng ý, Bằng chứng đồng ý | Bắt buộc khi cột trên ghi Có. Hình thức là Giấy hoặc Tin nhắn     |
| Ngày sinh, Địa chỉ, Mã học sinh                  | Không bắt buộc. Ngày ghi theo ngày/tháng/năm                      |

Chỉ ghi Có khi phụ huynh thật sự đã trả lời theo [mẫu xin đồng ý](/hoc-sinh/dong-y-phu-huynh/). Em ghi Chưa vẫn được nhập, và nằm trong danh sách cần xin đồng ý.

## Dòng lỗi và dòng trùng

- Dòng có lỗi bị bỏ qua. Bạn nhập các dòng đúng trước, sửa file rồi nhập lại. Em đã có hồ sơ được báo là có thể trùng nên không bị thêm lần nữa.
- Dòng có thể trùng cũng bị bỏ qua. Nếu là em khác, đánh dấu **Vẫn thêm dòng …** trước khi nhập.

## Giới hạn

- File phải là `.xlsx`, không đặt mật khẩu, tối đa 2 MB và 1000 học sinh.
- Chỉ một sheet chứa danh sách học sinh. Mỗi lớp một sheet thì hãy tách thành từng file.
- Đúng một file đã nhập thì không nhập lại được.
- File này chỉ tạo hồ sơ học sinh. Danh sách lớp có [file riêng](/lop/nhap-excel/), còn học phí làm sau, trong phần mềm.
