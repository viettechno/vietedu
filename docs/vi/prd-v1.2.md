---
title: VietClass PRD v1.2
sidebar:
  label: PRD v1.2
---

# VietClass PRD v1.2

Bản chép ngày 24/12/2026 từ [Claude Docs](https://claude.ai/artifact/XWEj5DE7SkmatLorTJNBFv).

Ngày 25/12/2026 Akagi chốt tên sản phẩm là **Viettechno Edu**, thuộc thương hiệu Viettechno, ở `edu.viettechno.com`. VietClass trong các tài liệu thiết kế là tên làm việc cũ của sản phẩm này.

VietClass giúp trung tâm nhỏ và giáo viên tự do chốt học phí cuối tháng nhanh và đúng, từ lịch học và điểm danh đến thu tiền.

## 1. Quyết định

Các điểm dưới đây do Akagi chốt ngày 23/12/2026. Ở phần còn lại, nội dung ghi **(đề xuất)** là cách xử lý Claude chọn để tài liệu đủ dùng, Akagi chưa duyệt. Quy tắc không có nhãn được giữ từ v1.0 và v1.1.

### Đã chốt

- **Khách trả tiền chính:** trung tâm nhỏ, khoảng 50–300 học sinh. Giáo viên tự do và trung tâm vừa vẫn thuộc MVP.
- **Khả năng mở rộng:** hệ thống, database và codebase phải phát triển được lên trung tâm lớn và chuỗi.
- **Nền tảng:** web cài được lên điện thoại trước, app iOS và Android sau.
- **Ngoại tuyến:** chỉ xem lịch và điểm danh.
- **Học phí:** theo tháng, theo buổi và theo khóa. Theo buổi là gói trả trước, ví dụ 12 buổi, đóng trước buổi đầu tiên. Học sinh vắng, kể cả không phép, không bị trừ buổi. Học phí tháng mặc định không giảm khi vắng, trung tâm đổi được. Kiểu kết hợp (hybrid) để sau.
- **Thu tiền:** đối soát bán thủ công, thiết kế sẵn để nối API ngân hàng.
- **Nhắc phí:** hệ thống soạn tin kèm QR, người dùng tự gửi qua Zalo.
- **Lương:** MVP chỉ đếm số buổi dạy theo giáo viên. Tính lương để sau.
- **Chi nhánh:** có sẵn trong database. Giao diện quản lý chi nhánh để sau.
- **Nguồn lực:** 3 người, có nhiều AI agent hỗ trợ.

* **Phụ huynh:** dùng tài khoản riêng, không xem qua link công khai.
* **Bản dùng thử:** cho vài bạn bè dùng khoảng 24/01/2027, với phạm vi ở mục 3. Marketing rộng sau khi họ dùng qua một kỳ học phí sau Tết.

- **Dữ liệu học sinh:** có phần đồng ý của phụ huynh; thiếu đồng ý thì chỉ cảnh báo. Địa chỉ là thông tin tùy chọn.
- Nhân viên nội bộ VietClass: quản trị hệ thống có toàn quyền. Quyền đi theo chuỗi permission, vai trò, nhóm, người dùng; quản trị gán người vào nhóm và vai trò cho nhóm.
- Quy tắc cho nhân viên nội bộ: quyền chỉ cộng dồn, không ai cấp quyền cao hơn quyền của mình, luôn còn ít nhất một quản trị hệ thống. Mở dữ liệu trung tâm phải có lý do, chỉ xem trong 60 phút và có nhật ký. Nhân viên không xác nhận tiền, hoàn tiền hay chốt kỳ thay trung tâm. Bản dùng thử chỉ có quản trị hệ thống và hỗ trợ khách hàng.

### Còn mở

| Câu hỏi | Tài liệu đang tạm dùng | Cần chốt trước |
| --- | --- | --- |
| VietClass có phải xin giấy chứng nhận dịch vụ xử lý dữ liệu cá nhân không? | Chưa có câu trả lời, cần luật sư | Khi nhận dữ liệu học sinh thật |
| Khi nào lập pháp nhân và chọn loại hình nào? | Hiện chưa có pháp nhân (Akagi, 23/12/2026). Bản dùng thử miễn phí, chưa thu tiền (đề xuất) | Khi thu tiền khách hoặc ký với đối tác |
| Chỉ cảnh báo khi thiếu đồng ý của phụ huynh có đủ theo luật không? | Chỉ cảnh báo, theo quyết định của Akagi. Cần luật sư xác nhận | Khi nhận dữ liệu học sinh thật |
| Công thức theo tháng và theo khóa có đúng thực tế không? | Mục 6.4, Akagi đã xem ngày 24/12/2026 | Khi thử với trung tâm thật |
| Phụ huynh xác minh và lấy lại mật khẩu bằng email, SMS hay Zalo? | Email cho bản dùng thử | Khi làm tài khoản phụ huynh, giữa tháng 1/2027 |
| Giá, giới hạn gói và ngưỡng thành công? | Mức đề xuất ở mục 11 | Khi mời trung tâm ngoài nhóm bạn bè |

## 2. Khách hàng và định vị

Thị trường đã đông và rẻ, nên VietClass không cạnh tranh bằng danh sách tính năng. Số liệu, đối thủ và nguồn nằm trong [VietClass: Thị trường và định vị](https://claude.ai/artifact/GdmGNEzkvjsZME2PRx1N7u).

**Định vị (đề xuất):** dành cho giáo viên và trung tâm nhỏ thu học phí hằng tháng, VietClass biến điểm danh thành phiếu học phí đúng, có mã QR, để biết ngay ai chưa đóng mà không phải cộng tay.

| Nhóm khách | Vai trò trong MVP | Việc cần làm tốt nhất |
| --- | --- | --- |
| Trung tâm nhỏ, 50–300 học sinh | Khách trả tiền chính | Nhiều giáo viên cùng điểm danh, một người chốt và kiểm soát công nợ |
| Giáo viên tự do | Dùng miễn phí hoặc trả ít | Điểm danh, báo phí và biết ai chưa đóng ngay trên điện thoại |
| Trung tâm vừa, trên 300 học sinh | Nhận nếu MVP đã đủ | Phân quyền và báo cáo cơ bản |
| Chuỗi trung tâm | Sau MVP | Nhiều cơ sở, báo cáo hợp nhất |

Hai điểm khác biệt cần kiểm chứng (đề xuất):

1. Tính đúng ca khó: vào giữa tháng, nghỉ có phép, học bù, học nhiều lớp.
2. Chốt cả tháng trên một màn hình, thay vì mở từng học sinh.

## 3. Phạm vi MVP

MVP đủ khi một trung tâm nhỏ chạy trọn một kỳ học phí trên VietClass mà không cần bảng Excel song song.

| Mã | Module | Có trong MVP | Để sau |
| --- | --- | --- | --- |
| M01 | Tổ chức và chi nhánh | Tạo tổ chức, thông tin nhận tiền, một chi nhánh mặc định chạy ngầm | Giao diện nhiều chi nhánh, chuyển cơ sở |
| M02 | Tài khoản và phân quyền | Đăng nhập, mời nhân viên, vai trò, chuyển tổ chức | Đăng nhập Google, vai trò tự định nghĩa |
| M03 | Học sinh và phụ huynh | Hồ sơ, người liên hệ, đồng ý của phụ huynh, lịch sử học, nhập từ Excel | Gộp hồ sơ trùng tự động |
| M04 | Giáo viên và nhân viên | Hồ sơ cơ bản, phân công lớp | Hợp đồng, hồ sơ nhân sự |
| M05 | Môn, khóa và lớp | Môn, khóa, lớp, ghi danh, chuyển lớp, tạm nghỉ | Quản lý phòng và cảnh báo trùng phòng (đề xuất) |
| M06 | Lịch và điểm danh | Lịch lặp, dời, hủy, học bù, điểm danh ngoại tuyến | Điểm danh bằng QR hoặc khuôn mặt |
| M07 | Học phí | Theo tháng, gói buổi trả trước, theo khóa; giảm giá; chốt kỳ | Hybrid |
| M08 | Thu tiền và thu chi | VietQR, xác nhận tay, nhập sao kê, số dư, hoàn tiền, ghi chi phí | API ngân hàng, kế toán đầy đủ |
| M09 | Giảng dạy | Bảng đếm số buổi theo giáo viên | Tính và chốt lương |
| M10 | Phụ huynh và nhắc phí | Tài khoản phụ huynh, tin nhắc phí soạn sẵn | Cổng học sinh (đề xuất), Zalo và SMS tự động |
| M11 | Tổng quan và báo cáo | Học phí, công nợ, thu chi, chuyên cần, xuất Excel (đề xuất) | Báo cáo theo chi nhánh, báo cáo hợp nhất |
| M12 | Gói dịch vụ | [Gói dịch vụ](goi-dich-vu.md): 3 tháng miễn phí, đội VietClass bật gói bằng tay | Tự thanh toán và gia hạn |
| M13 | Quản trị nội bộ VietClass | Permission, vai trò và nhóm cho nhân viên nội bộ, danh sách tổ chức, bật gói, truy cập hỗ trợ có nhật ký | Báo cáo kinh doanh nội bộ, quy trình duyệt nhiều cấp (đề xuất) |

Ngoài phạm vi: LMS, học trực tuyến, thi và ngân hàng câu hỏi, tự động hóa tiếp thị, phần mềm kế toán, nhượng quyền và trợ lý AI cho người dùng cuối.

### Phạm vi bản dùng thử, khoảng 24/01/2027

Bản dùng thử nhỏ hơn MVP. Akagi đã đồng ý cách chia này.

| Giai đoạn | Phạm vi |
| --- | --- |
| Tuần 1–3 | Nhập học sinh từ Excel, ghi nhận đồng ý của phụ huynh (đề xuất thêm), lớp và lịch, điểm danh khi có mạng, ba kiểu học phí, công nợ, VietQR với xác nhận tay, tin nhắc phí soạn sẵn |
| Tuần 4 | Tài khoản phụ huynh bản gọn: trung tâm mời, phụ huynh xem lịch, điểm danh và học phí |
| Sau bản dùng thử | Điểm danh ngoại tuyến, nhập sao kê để gợi ý khớp, thu chi, báo cáo nâng cao, phụ huynh tự xin liên kết |

## 4. Vai trò và phân quyền

Quyền gắn với tư cách thành viên trong từng tổ chức, không gắn với tài khoản. Một người có thể là chủ ở nơi này và giáo viên ở nơi khác.

Giáo viên tự do là chủ của một tổ chức loại INDIVIDUAL. Giao diện của họ ẩn phần nhân viên và phân quyền (đề xuất).

| Việc | Chủ | Quản trị | Kế toán | Lễ tân | Giáo viên |
| --- | --- | --- | --- | --- | --- |
| Cấu hình tổ chức, tài khoản nhận tiền | Có | Không | Không | Không | Không |
| Mời và khóa nhân viên | Có | Có | Không | Không | Không |
| Hồ sơ học sinh, ghi danh | Có | Có | Xem | Có | Xem lớp mình dạy |
| Lớp và lịch | Có | Có | Xem | Có | Xem lớp mình dạy |
| Điểm danh | Có | Có | Xem | Có | Lớp mình dạy |
| Chính sách học phí, chốt kỳ | Có | Có | Có | Không | Không |
| Ghi tiền đã nhận, chờ xác nhận | Có | Có | Có | Có | Không |
| Xác nhận tiền, hoàn tiền | Có | Theo ủy quyền | Có | Không | Không |
| Chi phí, báo cáo tài chính | Có | Theo ủy quyền | Có | Không | Không |

Bảng quyền trên là đề xuất. Quy tắc bắt buộc:

- Mỗi quyền là một permission riêng. Code kiểm tra permission, không kiểm tra tên vai trò.
- Server kiểm tra tổ chức, chi nhánh và từng bản ghi ở mọi API, file xuất và tác vụ nền.
- Vai trò quản lý học thuật của v1.1 có sẵn trong dữ liệu, chưa hiện trong MVP (đề xuất).
- Chủ tổ chức không thể tự rời đi khi chưa chuyển quyền sở hữu.
- Bảng này chỉ dành cho người của trung tâm. Quyền của nhân viên VietClass nằm ở phần dưới.

### Nhân viên nội bộ của VietClass

Akagi đã chốt mô hình phân quyền bốn lớp:

1. **Permission** là một việc được làm, ví dụ xem danh sách tổ chức.
2. **Vai trò (role)** gồm nhiều permission.
3. **Nhóm (user group)** được gán một hoặc nhiều vai trò.
4. **Người dùng** thuộc một hoặc nhiều nhóm, và nhận quyền từ các nhóm đó.

Quản trị hệ thống có toàn quyền, gán người vào nhóm và gán vai trò cho nhóm. Ví dụ, nhân viên mới vào nhóm Hỗ trợ thì có ngay quyền của nhóm, và chuyển bộ phận chỉ cần đổi nhóm.

Akagi đã chốt năm vai trò có sẵn dưới đây, quản trị hệ thống sửa hoặc thêm được. Bản dùng thử chỉ có hai vai trò đầu. Quyền chi tiết của từng vai trò và việc mỗi vai trò có sẵn một nhóm cùng tên là đề xuất. Các quy tắc sau bảng đã chốt, trừ chỗ ghi (đề xuất).

| Vai trò | Được làm | Dữ liệu của trung tâm | Bản |
| --- | --- | --- | --- |
| Quản trị hệ thống | Mọi chức năng nội bộ, gồm tạo vai trò, tạo nhóm, gán người và vai trò | Mở được, theo quy trình truy cập hỗ trợ | Dùng thử |
| Hỗ trợ khách hàng | Xem tình trạng tổ chức và tài khoản, hướng dẫn, giúp nhập dữ liệu khi chủ trung tâm cho phép (đề xuất) | Mở được, theo quy trình truy cập hỗ trợ | Dùng thử |
| Kế toán nội bộ | Gói dịch vụ, hóa đơn và tiền trung tâm trả cho VietClass | Không | Sau |
| Kinh doanh, marketing | Danh sách tổ chức và liên hệ của chủ, số liệu tổng hợp | Không | Sau |
| Kỹ thuật | Tình trạng hệ thống, lỗi, tác vụ nền | Không mặc định. Cần thì qua truy cập hỗ trợ | Sau |

- Danh sách permission nằm trong code. Vai trò và nhóm là dữ liệu, nên thêm hay sửa không phải sửa code (đề xuất). Không gán vai trò thẳng cho người dùng, chỉ gán qua nhóm (đề xuất).
- Quyền chỉ cộng dồn từ mọi nhóm, không có quyền cấm. Người có quyền gán không thể cấp quyền cao hơn quyền của mình. Quyền nội bộ tách hẳn khỏi quyền trong trung tâm. Nhân viên VietClass không là thành viên ẩn của trung tâm nào (đề xuất).
- **Truy cập hỗ trợ:** mở dữ liệu một trung tâm phải nhập lý do, tự hết hạn và ghi nhật ký, kể cả với quản trị hệ thống. Chỉ được xem, trong 60 phút. Ngoại lệ để nhập dữ liệu giúp, khi chủ trung tâm cho phép từng lần, là (đề xuất).
- Chủ trung tâm xem được ai của VietClass đã mở dữ liệu, lúc nào và vì sao (đề xuất).
- Nhân viên VietClass không xác nhận tiền, hoàn tiền hay chốt kỳ thay trung tâm.
- Không ai sửa hoặc xóa được nhật ký qua ứng dụng (đề xuất).
- Tài khoản nội bộ bắt buộc xác thực hai lớp (đề xuất). Luôn còn ít nhất một quản trị hệ thống đang hoạt động: hệ thống chặn mọi thao tác xóa, khóa hoặc đổi nhóm làm mất người cuối cùng.
- Khi nhân viên nghỉ việc, khóa tài khoản chặn truy cập ngay ở yêu cầu kế tiếp (đề xuất).
- Trung tâm dùng cùng mô hình permission, vai trò, nhóm, nhưng dữ liệu tách riêng theo từng tổ chức. Ở bản dùng thử, trung tâm chỉ chọn vai trò có sẵn trong bảng quyền ở trên. Màn hình tự tạo nhóm và vai trò làm sau.

## 5. Luồng chính: một kỳ học phí

Toàn bộ MVP phục vụ vòng lặp này. Ca lệch gồm buổi chưa điểm danh, học sinh vào hoặc nghỉ giữa kỳ, và số dư chưa dùng. Với gói buổi, phiếu phát hành ngay khi học sinh đăng ký hoặc đóng gói mới, không đợi chốt kỳ. Các bước sau khi phát hành phiếu giống nhau.

```mermaid
flowchart LR
  a["Lịch và điểm danh"] --> b["Tính nháp học phí"] --> c{"Còn ca lệch?"}
  c -->|có| d["Xử lý từng ca"] -->|tính lại| b
  c -->|không| e["Phát hành phiếu, QR"] --> f["Nhắc phí qua Zalo"] --> g["Đối chiếu tiền vào"] --> h["Xác nhận đã thu"] --> i["Giảm công nợ"]
```

Trước vòng lặp đầu tiên, trung tâm tạo tổ chức, nhập học sinh từ Excel, tạo lớp, chọn cách tính học phí và khai tài khoản nhận tiền.

## 6. Yêu cầu chức năng và quy tắc nghiệp vụ

### 6.1 Khởi tạo và nhập Excel

- Người dùng tạo tổ chức loại INDIVIDUAL hoặc CENTER. Hệ thống tạo ngầm một chi nhánh mặc định.
- Nhập học sinh, người liên hệ, lớp, số dư và số buổi còn lại đầu kỳ từ một file mẫu.
- Trước khi ghi, hệ thống cho xem trước, báo lỗi theo dòng và cảnh báo hồ sơ có thể trùng. Hệ thống không tự gộp hồ sơ.
- Nhập lại cùng một file không tạo bản ghi thứ hai.

### 6.2 Lớp và ghi danh

- Môn, khóa và lớp là ba khái niệm riêng. Ví dụ: Toán, Toán 6 nâng cao, lớp Toán 6A.
- Ghi danh có ngày bắt đầu, ngày kết thúc và chính sách học phí riêng nếu khác lớp.
- Tổ chức chọn ghi danh có hiệu lực ngay hay chờ duyệt. Lớp có thể đặt khác. Mặc định là có hiệu lực ngay (đề xuất).
- Chuyển lớp sẽ kết thúc ghi danh cũ và mở ghi danh mới. Lịch sử và công nợ cũ giữ nguyên.
- Học sinh tạm nghỉ có thể quay lại học. Thời gian tạm nghỉ không phát sinh học phí mới (đề xuất).

### 6.3 Lịch và điểm danh

- Lịch lặp sinh ra từng buổi độc lập. Dời buổi giữ nguyên mã buổi; hủy buổi phải có lý do.
- Trạng thái điểm danh: PRESENT, LATE, ABSENT, EXCUSED, NOT_MARKED. Chưa điểm danh không bao giờ được hiểu là vắng.
- Học bù là một lượt tham dự gắn với buổi gốc, không phải trạng thái điểm danh (đề xuất, khác v1.1). Học sinh học bù vẫn có thể vắng.
- Mỗi học sinh có tối đa một bản ghi điểm danh cho một buổi.
- Sửa điểm danh sau khi buổi kết thúc phải lưu người sửa, giá trị cũ và lý do.

### 6.4 Công thức học phí

Akagi đã chốt cách thu theo gói buổi, mặc định không giảm học phí tháng khi vắng, và ngày 24/12/2026 chốt thêm: buổi trung tâm hủy, kỳ học phí của lớp mở giữa tháng, vào khóa muộn và nghỉ giữa khóa. Các công thức và giá trị mặc định còn lại là đề xuất, cần thử với cách tính của 5 trung tâm thật.

| Cách thu | Cách tính | Ví dụ |
| --- | --- | --- |
| Theo tháng | Phí cố định mỗi tháng, thu đầu tháng hoặc cuối tháng | 800.000đ/tháng, lớp có 8 buổi |
| Theo tháng, vào giữa kỳ | Phí tháng × số buổi còn lại ÷ số buổi trong tháng | Còn 5 trên 8 buổi: 500.000đ |
| Theo tháng, lớp mở giữa tháng | Kỳ chạy từ ngày mở lớp đến cùng ngày của tháng sau, các kỳ sau cũng vậy | Mở ngày 20/1: kỳ đầu từ 20/1 đến 19/2, đóng đủ một tháng |
| Theo buổi, gói trả trước | Đơn giá × số buổi của gói, đóng trước buổi đầu tiên | 12 buổi × 150.000đ: 1.800.000đ |
| Theo buổi, nghỉ hẳn | Số buổi chưa học × đơn giá đã đóng | Học 5 trên 12 buổi: dư 7 buổi, 1.050.000đ |
| Theo khóa | Tổng phí, thu một lần hoặc chia nhiều đợt có hạn | 3.000.000đ cho 24 buổi, chia hai đợt 1.500.000đ |
| Theo khóa, vào muộn | Tổng phí × số buổi còn lại ÷ tổng số buổi | Vào sau 6 trên 24 buổi: 2.250.000đ |
| Theo khóa, nghỉ giữa chừng | Trung tâm chọn khi đặt cách tính, đổi được cho từng em: không trả lại (mặc định), trả lại tiền, hoặc bảo lưu. Nếu trả lại: phần đã học = tổng phí ÷ số buổi × số buổi đã diễn ra trong thời gian ghi danh | Trả lại, sau 10 buổi: phần đã học 1.250.000đ. Nếu đã đóng 1.500.000đ thì dư 250.000đ |
| Theo khóa, bảo lưu | Giữ số buổi chưa học, không có hạn. Tự trừ khi em học lớp khác của cùng khóa; trung tâm chọn buổi bắt đầu phù hợp với chỗ đã nghỉ. Nếu lớp còn nhiều buổi hơn số bảo lưu thì phần chênh chờ kế toán xem, không tự thu. Không trả lại tiền, nợ khóa cũ giữ nguyên | Nghỉ sau 10 trên 24 buổi: bảo lưu 14 buổi. Vào lại từ buổi 11 thì không đóng thêm |

Điểm danh tác động đến học phí như sau:

| Tình huống | Theo tháng | Theo buổi (gói) | Theo khóa |
| --- | --- | --- | --- |
| Có mặt hoặc đi muộn | Đã gồm | Trừ 1 buổi | Đã gồm |
| Vắng không phép | Không giảm phí | Không trừ buổi | Không giảm phí |
| Vắng có phép | Không giảm phí, tổ chức có thể đổi sang giảm một buổi | Không trừ buổi | Không giảm phí |
| Trung tâm hủy buổi | Học bù, không giảm tiền | Không trừ buổi | Học bù |
| Chưa điểm danh | Cảnh báo | Chưa trừ buổi, cảnh báo | Không ảnh hưởng |

- Tiền giảm một buổi theo tháng bằng phí tháng chia số buổi của tháng đó, tối đa bằng phí tháng. Khoản này vào kỳ gần nhất chưa phát hành.
- Với học phí theo tháng và theo khóa, một buổi vắng chỉ được giảm tiền hoặc học bù, không được cả hai. Với gói buổi, buổi bù có mặt trừ 1 buổi như buổi thường.
- Giảm giá theo phần trăm hoặc số tiền, có lý do và thời hạn. Giảm cho anh chị em do người dùng tự gán.
- Tiền là số nguyên VND. Kết quả chia làm tròn đến 1.000đ, chỉ làm tròn một lần ở cuối phép tính.
- Đổi chính sách chỉ áp dụng cho kỳ sau. Khoản đã phát hành không bị sửa ngầm.
- Trừ tiền buổi nghỉ trong gói tháng không phải là hybrid. Hybrid là thu cùng lúc phí cố định và phí theo buổi, chưa làm trong MVP.

**Gói buổi trả trước**

- Khi học sinh đăng ký, hệ thống tạo gói và một khoản phải thu, hạn đóng trước buổi đầu tiên. Số buổi mỗi gói do trung tâm đặt.
- Số buổi còn lại và số tiền còn nợ là hai con số riêng. Học sinh chưa đóng tiền vẫn điểm danh được, nhưng hiện cảnh báo khi quá hạn đóng (đề xuất).
- Mỗi lần cộng hoặc trừ buổi là một dòng trong sổ buổi. Sửa điểm danh tạo dòng đảo lại, không sửa dòng cũ.
- Gói giữ đơn giá lúc đóng. Đổi giá chỉ áp dụng cho gói sau. Buổi của gói cũ dùng trước (đề xuất).
- Gói mặc định không hết hạn, trung tâm có thể tự đặt hạn. Khi gói quá hạn mà còn buổi, trung tâm chọn gia hạn hoặc đóng gói (đề xuất).
- Hệ thống nhắc đóng gói mới khi còn 2 buổi.
- Hết gói mà vẫn đi học thì vẫn điểm danh được. Buổi đó ghi nợ và trừ vào gói sau.
- Khi nghỉ hẳn, buổi chưa học được hoàn tiền hoặc chuyển sang lớp khác, theo đơn giá đã đóng. Nếu gói chưa đóng đủ, trừ phần còn nợ trước (đề xuất).

### 6.5 Chốt kỳ và phiếu học phí

- Màn hình chốt kỳ hiện tổng số học sinh, tổng tiền và danh sách ca lệch. Người dùng xử lý ca lệch rồi phát hành hàng loạt.
- Phiếu học phí gộp mọi khoản phải thu của một học sinh trong kỳ, kể cả nhiều lớp, nợ cũ và số dư (đề xuất). Mỗi phiếu có một mã QR.
- Mỗi khoản phải thu có khóa nguồn duy nhất, ví dụ ghi danh cộng kỳ thu, hoặc mã gói buổi. Chạy lại việc chốt kỳ không tạo khoản trùng.
- Sau khi phát hành, mọi thay đổi là khoản điều chỉnh có lý do và người duyệt.
- Nếu điểm danh bị sửa sau khi phát hành, hệ thống cho xem chênh lệch rồi mới tạo điều chỉnh.

### 6.6 Thu tiền và đối soát bán thủ công

- VietQR là hướng dẫn chuyển khoản, không phải bằng chứng tiền đã về. Tiền vào thẳng tài khoản của trung tâm; VietClass không giữ tiền.
- Mỗi phiếu có mã tham chiếu ngắn, chỉ gồm chữ cái không dấu và chữ số (đề xuất). Đội kỹ thuật cần thử mã trên app của các ngân hàng phổ biến.
- **Xác nhận tay:** người có quyền xem app ngân hàng rồi bấm “đã nhận” cho một hoặc nhiều phiếu. Tiền mặt cũng xác nhận tại đây.
- **Nhập sao kê (sau bản dùng thử):** người dùng tải file CSV hoặc Excel và chọn cột một lần cho mỗi ngân hàng. Hệ thống chỉ lưu giao dịch tiền vào.

| Kết quả so khớp | Hệ thống làm gì |
| --- | --- |
| Đúng mã, đúng số tiền | Đưa vào nhóm duyệt hàng loạt |
| Đúng mã, sai số tiền | Đề nghị phân bổ một phần, hoặc ghi phần dư |
| Không có mã, có phiếu trùng số tiền | Chỉ gợi ý, người dùng chọn từng ca |
| Không khớp | Giữ ở nhóm chưa xử lý hoặc bỏ qua có lý do |

- Trong MVP, không giao dịch nào tự xác nhận. Con người duyệt mọi khoản.
- Nhập lại sao kê không tạo giao dịch trùng. Nếu phiếu đã được xác nhận tay, giao dịch sao kê gắn vào thanh toán đó làm bằng chứng.
- Chuyển thiếu thì phiếu ở trạng thái đóng một phần. Chuyển thừa thì phần dư vào số dư của học sinh.
- Số dư là một sổ ghi từng lần cộng và trừ, không có hạn dùng (đề xuất). Hệ thống gợi ý trừ vào phiếu sau hoặc hoàn tiền.
- Hoàn tiền và hủy xác nhận tạo bút toán đảo. Không xóa thanh toán đã xác nhận.

### 6.7 Nhắc phí

- Hệ thống soạn tin gồm tên gọi của học sinh, kỳ, số tiền, hạn đóng và ảnh QR. Người dùng bấm chia sẻ hoặc sao chép để tự gửi qua Zalo.
- Phụ huynh trả tiền được ngay từ tin nhắn, không cần đăng nhập.
- Danh sách nhắc lọc theo sắp đến hạn, quá hạn, gói sắp hết buổi và chưa nhắc.
- Hệ thống ghi “đã mở để gửi”, không ghi “đã gửi”, vì không biết tin có đi hay không (đề xuất).

### 6.8 Tài khoản phụ huynh

- Phụ huynh có tài khoản riêng và xem được mọi con đã liên kết, kể cả ở nhiều trung tâm.
- **Trung tâm mời:** nhân viên gửi link mời dùng một lần, có hạn 7 ngày (đề xuất). Phụ huynh xác minh số điện thoại hoặc email khớp với hồ sơ.
- **Phụ huynh xin liên kết (sau bản dùng thử):** phụ huynh nhập mã học sinh. Trung tâm phải duyệt thì mới xem được.
- Chỉ liên kết ACTIVE cho phép xem. Một học sinh có nhiều phụ huynh, một phụ huynh có nhiều con.
- Phụ huynh xem lịch, điểm danh, số buổi còn lại, phiếu học phí, mã QR và lịch sử đóng tiền. Không hiện ghi chú nội bộ, học sinh khác hay tài chính của trung tâm.
- Trung tâm thu hồi liên kết thì server chặn ngay ở yêu cầu kế tiếp.
- Nhân viên trung tâm không được đặt lại mật khẩu phụ huynh, vì một tài khoản có thể dùng ở nhiều trung tâm (đề xuất).
- Phụ huynh không có tài khoản vẫn nhận tin nhắc phí và đóng tiền bình thường.

### 6.9 Ngoại tuyến

- Khi mất mạng, giáo viên xem được lịch, danh sách lớp và điểm danh. Mọi việc khác cần có mạng.
- Máy lưu các buổi trong khoảng 7 ngày trước đến 7 ngày sau (đề xuất), chỉ gồm lớp giáo viên được dạy, tên học sinh và trạng thái điểm danh.
- Lượt điểm danh chưa đồng bộ hiện rõ và còn nguyên khi đóng rồi mở lại ứng dụng.
- Đồng bộ chạy khi ứng dụng đang mở và có mạng. Không dựa vào đồng bộ nền.
- Mỗi thao tác có mã riêng, nên gửi lại không ghi hai lần. Nếu người khác đã sửa cùng học sinh, hệ thống giữ cả hai bản và hỏi người có quyền.
- Server kiểm tra lại quyền khi đồng bộ. Máy không kết nối quá 7 ngày sẽ khóa dữ liệu đã lưu (đề xuất).
- Lượt điểm danh chưa đồng bộ được coi là chưa điểm danh trên server. Vì vậy số buổi còn lại của gói chỉ thay đổi sau khi đồng bộ, và màn hình chốt kỳ hiện cảnh báo.

### 6.10 Buổi dạy, chi phí, báo cáo và gói

- **Số buổi dạy:** đếm buổi COMPLETED theo giáo viên và tháng, tách người dạy chính và trợ giảng, xuất được Excel. Không có số tiền lương.
- **Chi phí:** ghi ngày, danh mục, số tiền, ghi chú. Sửa và hủy có nhật ký.
- **Báo cáo học phí:** phải thu, đã xác nhận, còn nợ, quá hạn theo kỳ, lớp và học sinh.
- **Báo cáo thu chi:** tiền đã nhận trừ tiền hoàn và chi phí trong kỳ. Ghi rõ đây là dòng tiền quản trị, không phải doanh thu kế toán.
- **Gói dịch vụ:** vượt giới hạn thì không thêm được học sinh mới. Dữ liệu cũ, việc chốt kỳ và xuất dữ liệu vẫn dùng được. Thiết kế đầy đủ, gồm hết hạn và tính năng theo gói, ở [Gói dịch vụ](goi-dich-vu.md).

### 6.11 Dữ liệu học sinh và đồng ý của phụ huynh

Akagi đã chốt ba điểm: có phần đồng ý của phụ huynh, thiếu đồng ý thì chỉ cảnh báo, và địa chỉ là tùy chọn. Cách làm dưới đây là đề xuất, cần luật sư xem trước khi dùng dữ liệu thật.

| Dữ liệu | Quy định |
| --- | --- |
| Tên học sinh, một liên hệ của phụ huynh | Bắt buộc |
| Ngày sinh, địa chỉ | Tùy chọn. Ô nhập ghi rõ không bắt buộc và mục đích sử dụng |
| Ảnh, vị trí, sức khỏe, giấy tờ tùy thân | Không thu, và nhắc không ghi vào ô ghi chú |

- Người đồng ý là cha mẹ hoặc người giám hộ, không phải giáo viên hay trung tâm đăng ký VietClass. Với học sinh từ 7 tuổi, luật sư cần xác định khi nào phải có thêm đồng ý của chính em.
- Trung tâm gửi mẫu có sẵn, nêu loại dữ liệu, mục đích, bên xử lý và quyền của phụ huynh. Phụ huynh đồng ý riêng cho từng mục đích, không có ô chọn sẵn.
- Có hai cách ghi nhận: phụ huynh bấm đồng ý trong tài khoản, hoặc trung tâm ghi lại bản giấy hay tin nhắn kèm bằng chứng.
- Mỗi bản ghi lưu người đồng ý, quan hệ với học sinh, thời điểm, mục đích, phiên bản mẫu và cách đồng ý. Không trả lời không được tính là đồng ý.
- Khi chưa có đồng ý, hệ thống cảnh báo trên hồ sơ, màn hình điểm danh và màn hình chốt kỳ, kèm danh sách phụ huynh cần xin đồng ý. Điểm danh và phát hành phiếu vẫn dùng được.
- Khi nhập Excel, trung tâm phải khai đã có đồng ý hay chưa cho từng học sinh. Học sinh chưa có vẫn được nhập và bị gắn cảnh báo.
- Phụ huynh có thể từ chối, rút đồng ý hoặc yêu cầu xóa. Các trường hợp này khác với chưa trả lời, nên không chỉ cảnh báo. Hệ thống ngừng xử lý dữ liệu, báo trung tâm, rồi xóa hoặc ẩn danh phần không phải giữ theo luật.

## 7. Vòng đời trạng thái

Hồ sơ tiền chỉ đi tới. Sửa sai bằng bút toán mới, không quay lại trạng thái cũ.

| Đối tượng | Chuyển trạng thái hợp lệ |
| --- | --- |
| Ghi danh | PENDING → ACTIVE hoặc REJECTED. ACTIVE ↔ SUSPENDED. ACTIVE hoặc SUSPENDED → COMPLETED hoặc WITHDRAWN |
| Buổi học | SCHEDULED → COMPLETED hoặc CANCELLED |
| Gói buổi | ACTIVE → USED_UP. ACTIVE → CLOSED khi nghỉ hẳn và đã hoàn hoặc chuyển buổi dư |
| Đồng ý của phụ huynh | PENDING → GRANTED hoặc DECLINED. GRANTED → WITHDRAWN |
| Kỳ học phí | DRAFT → REVIEW → ISSUED → CLOSED |
| Khoản phải thu | DRAFT → OPEN → PARTIALLY_PAID → PAID. Hủy có thẩm quyền → CANCELLED |
| Giao dịch tiền vào | UNMATCHED → SUGGESTED → MATCHED hoặc IGNORED |
| Thanh toán | PENDING → CONFIRMED hoặc REJECTED. CONFIRMED → PARTIALLY_REFUNDED, REFUNDED hoặc REVERSED |
| Liên kết phụ huynh | INVITED hoặc REQUESTED → ACTIVE, REJECTED hoặc EXPIRED. ACTIVE → REVOKED |

- PENDING là khoản lễ tân đã ghi nhưng chưa ai xác nhận. Trạng thái REPORTED của v1.1 trùng nghĩa nên bỏ (đề xuất).
- IN_PROGRESS của buổi học suy ra từ giờ học, không lưu riêng (đề xuất).
- Quá hạn cũng suy ra từ hạn đóng, không phải trạng thái lưu trong database.
- Hoàn tiền hoặc đảo bút toán làm khoản phải thu mở lại đúng phần tiền đã rút khỏi phân bổ.

## 8. Dữ liệu và kiến trúc

Hai yêu cầu mở rộng của Akagi được xử lý bằng cấu trúc dữ liệu ngay từ đầu, còn giao diện làm sau. Chi tiết trong mục này là đề xuất, trừ công nghệ và hạ tầng ở mục 8.4 đã được chốt.

### 8.1 Sẵn sàng nối API ngân hàng

```mermaid
flowchart LR
  a["Xác nhận tay"] --> t
  b["File sao kê"] --> t
  c["API ngân hàng, sau"] -.-> t
  t["Giao dịch tiền vào<br/>bank_transactions"] -->|người duyệt| p["Thanh toán<br/>payments"]
  m["Tiền mặt"] --> p
  p -->|phân bổ| r["Khoản phải thu<br/>receivables"]
```

- Mỗi giao dịch ghi nguồn (MANUAL, STATEMENT, API), tài khoản nhận, mã của ngân hàng, số tiền, thời điểm và nội dung.
- Cặp tài khoản nhận và mã giao dịch ngân hàng là duy nhất. Nếu sao kê không có mã, hệ thống dùng dấu vết nội dung và cảnh báo khi nghi trùng.
- Mỗi nguồn là một adapter trả về cùng một định dạng. Phần so khớp và công nợ không biết dữ liệu đến từ đâu.
- Tự xác nhận là một cấu hình của tổ chức, tắt trong MVP. Khi có API mới xét bật cho ca đúng mã và đúng số tiền.

### 8.2 Sẵn sàng cho trung tâm lớn và chuỗi

- Mọi bảng nghiệp vụ có organization_id. Lớp, buổi học, khoản phải thu, thanh toán và chi phí có thêm branch_id bắt buộc.
- MVP luôn ghi chi nhánh mặc định, nên sau này mở nhiều chi nhánh không phải chuyển dữ liệu.
- Học sinh thuộc tổ chức và có chi nhánh chính. Một em có thể học ở nhiều chi nhánh mà không cần tạo hồ sơ thứ hai.
- Phạm vi chi nhánh của nhân viên nằm ở bảng riêng gắn với tư cách thành viên. MVP chỉ dùng phạm vi toàn tổ chức.
- Chuỗi cùng một chủ là một tổ chức có nhiều chi nhánh. Chuỗi nhiều pháp nhân hoặc nhượng quyền sẽ cần thêm lớp nhóm tổ chức sau này.
- Tài khoản nhận tiền thuộc tổ chức và có thể gán cho từng chi nhánh.

### 8.3 Các nhóm bảng

| Nhóm | Bảng chính |
| --- | --- |
| Tổ chức và quyền | organizations, branches, users, memberships, membership_branch_scopes, permissions |
| Người học | students, guardians, guardian_links, consent_forms, consent_records |
| Lớp học | subjects, courses, classes, enrollments, class_sessions, session_teachers, attendance_records |
| Học phí | tuition_policies, tuition_policy_versions, billing_periods, session_packages, session_ledger_entries, tuition_statements, receivables, adjustments |
| Thu tiền | payment_accounts, payment_instructions, bank_transactions, payments, payment_allocations, refunds, student_credit_entries |
| Vận hành | expenses, plans, subscriptions, platform_staff, platform_roles, platform_role_permissions, platform_groups, platform_group_roles, platform_group_members, support_access_grants, reminder_logs, audit_logs, sync_operations, outbox_events |

MVP chưa tạo bảng lương. Dữ liệu cần để tính lương sau này là session_teachers, gồm vai trò và thời lượng thực dạy.

### 8.4 Codebase

- Một ứng dụng server chia module rõ ràng, chưa tách microservice. Ranh giới: tổ chức, lớp học, học phí, thu tiền, thông báo.
- Module học phí là hàm thuần: cùng dữ liệu đầu vào luôn ra cùng kết quả. Nhờ vậy có thể kiểm thử bằng bộ ca mẫu và để AI agent sửa an toàn hơn.
- Xác nhận tiền, phân bổ, nhật ký và sự kiện phát ra nằm trong một transaction.
- Mọi thứ người dùng làm trên web đi qua API, để app iOS và Android sau này dùng lại.
- **Công nghệ (Akagi đã chốt):** backend Go, cơ sở dữ liệu PostgreSQL. Ứng dụng web dùng React với Vite, trang giới thiệu dùng Astro, app Flutter làm sau bản dùng thử.
- Hạ tầng (Akagi đã chốt): máy chủ đặt tại Việt Nam, bắt đầu với 1 VM. Bản dùng thử không chạy Redis hay Kafka. Bản sao lưu đặt ở nhà cung cấp thứ hai, cũng tại Việt Nam.
- Chưa chọn nhà cung cấp cụ thể cho VM và kho sao lưu.

Chi tiết nằm trong [Thiết kế kỹ thuật và kế hoạch 4 tuần VietClass](thiet-ke-ky-thuat.md).

## 9. Yêu cầu phi chức năng và pháp lý

### 9.1 Vận hành và bảo mật

| Mặt | Yêu cầu |
| --- | --- |
| Tốc độ | P95 dưới 500 ms cho API thường. Chốt kỳ 300 học sinh dưới 30 giây (đề xuất) |
| Sẵn sàng | Mục tiêu 99,9% khi ra mắt rộng. Bản dùng thử chưa cam kết |
| Sao lưu | Khôi phục đến từng thời điểm, mất tối đa 5 phút dữ liệu, chạy lại trong 4 giờ (đề xuất). Phải diễn tập khôi phục trước khi có khách trả tiền |
| Cô lập dữ liệu | Có kiểm thử tự động chứng minh tổ chức A không đọc được dữ liệu tổ chức B, kể cả file xuất và tác vụ nền |
| Bảo mật | TLS, mã hóa khi lưu, giới hạn số lần đăng nhập, xác thực hai lớp cho chủ và kế toán trước khi ra mắt rộng (đề xuất) |
| Theo dõi | Log có cấu trúc, cảnh báo lỗi, lỗi đồng bộ và lỗi chốt kỳ |
| Thiết bị | Safari trên iPhone và Chrome trên Android. Ngôn ngữ tiếng Việt, tiền VND, giờ Việt Nam |

Lưu dữ liệu ngoại tuyến trên iPhone cần thử sớm. [MDN](https://developer.mozilla.org/docs/Web/API/Storage_API/Storage_quotas_and_eviction_criteria) ghi rằng Safari có thể xóa dữ liệu do script tạo sau 7 ngày không có tương tác. [WebKit](https://webkit.org/?p=14403) cho biết trang mở từ màn hình chính là một yếu tố để được cấp lưu trữ bền. Vì vậy ứng dụng cần hướng dẫn giáo viên thêm VietClass vào màn hình chính.

### 9.2 Pháp lý

Các điểm dưới đây dựa trên bản văn bản đăng công khai và chưa có luật sư xem. Điểm đầu tiên có thể ảnh hưởng đến thời điểm ra mắt rộng.

- **Dịch vụ xử lý dữ liệu cá nhân.** [Nghị định 356/2025/NĐ-CP](https://luatvietnam.vn/dan-su/nghi-dinh-356-2025-nd-cp-quy-dinh-chi-tiet-luat-bao-ve-du-lieu-ca-nhan-422896-d1.html), Điều 21, liệt kê phần mềm xử lý dữ liệu thay bên kiểm soát và ứng dụng giáo dục có theo dõi điểm danh. Điều 22 đòi hỏi doanh nghiệp thành lập theo luật Việt Nam và ít nhất 3 nhân sự đủ điều kiện về bằng cấp, kinh nghiệm và đào tạo. VietClass hiện chưa có pháp nhân, nên chưa đáp ứng điều kiện về doanh nghiệp nếu thuộc diện này. Cần luật sư kết luận, và tư vấn luôn loại hình nên lập.
- **Dữ liệu trẻ em.** [Luật 91/2025/QH15](https://thuvienphapluat.vn/van-ban/EN/Bo-may-hanh-chinh/Law-91-2025-QH15-Personal-Data-Protection/665440/tieng-anh.aspx), Điều 24, để người đại diện thực hiện quyền thay trẻ và đòi hỏi ngừng xử lý khi rút đồng ý. Điều 9 yêu cầu đồng ý rõ ràng cho từng mục đích, và im lặng không phải là đồng ý. Luồng sản phẩm nằm ở mục 6.11. Cần luật sư xem mẫu đồng ý, nhất là cho trẻ từ 7 tuổi.
- **Dữ liệu tài chính.** Nghị định 356 xếp thông tin tài khoản ngân hàng vào dữ liệu nhạy cảm. Vì vậy sao kê chỉ giữ giao dịch tiền vào, giới hạn người xem, và không lưu file gốc quá 30 ngày (đề xuất).
- **Yêu cầu của phụ huynh.** Cũng theo Nghị định 356, bên kiểm soát phải phản hồi trong 2 ngày làm việc. MVP cần xuất, sửa và xóa hoặc ẩn danh hồ sơ một học sinh. Chứng từ tiền giữ theo nghĩa vụ lưu trữ.
- **Lộ dữ liệu.** Luật đặt mốc báo cơ quan chức năng trong 72 giờ kể từ khi phát hiện, với vi phạm thuộc diện phải báo.
- **Nơi đặt dữ liệu.** Máy chủ và bản sao lưu đều đặt tại Việt Nam. Nếu dùng dịch vụ nước ngoài có nhận dữ liệu cá nhân, ví dụ dịch vụ gửi email, cần luật sư xem nghĩa vụ đánh giá chuyển dữ liệu ra nước ngoài.
- **Dạy thêm.** [Quy định hợp nhất 04/2026](https://luatvietnam.vn/giao-duc/van-ban-hop-nhat-04-vbhn-bgddt-2026-quy-dinh-ve-day-them-hoc-them-433095-d5.html) yêu cầu cơ sở thu tiền đăng ký kinh doanh và công khai lớp, người dạy, mức thu theo Mẫu 02. Giáo viên không được thu tiền học sinh mình đang dạy ở trường. Dạy thêm học sinh tiểu học bị cấm, trừ nghệ thuật, thể thao và kỹ năng sống.

Đề xuất cho sản phẩm: nhắc các quy định dạy thêm khi tạo tổ chức và lớp, không tự kết luận khách vi phạm. Xuất Mẫu 02 và sổ doanh thu làm sau khi vòng học phí đã ổn định.

## 10. Tiêu chí nghiệm thu

Cột “Bản” cho biết tiêu chí phải đạt ở bản dùng thử cho bạn bè (T) hay ở MVP ra mắt rộng (M), theo phạm vi ở mục 3. Các con số trong tiêu chí dùng công thức đề xuất ở mục 6.4.

| Mã | Điều kiện đạt | Bản |
| --- | --- | --- |
| ORG-01 | Người của tổ chức A không đọc được dữ liệu tổ chức B qua API, tìm kiếm, file xuất hoặc tác vụ nền | T |
| ORG-02 | Mọi bản ghi nghiệp vụ của tổ chức mới gắn đúng chi nhánh mặc định | T |
| ORG-03 | Thu hồi nhân viên có hiệu lực ngay ở yêu cầu kế tiếp | T |
| IMP-01 | File 300 học sinh có 10 dòng lỗi: hệ thống chỉ đúng 10 dòng và không ghi gì trước khi người dùng xác nhận | T |
| IMP-02 | Nhập lại cùng file không tạo học sinh trùng | T |
| ENR-01 | Lớp đặt chờ duyệt tạo ghi danh PENDING, kể cả khi tổ chức mặc định là có hiệu lực ngay | M |
| ENR-02 | Học sinh tạm nghỉ rồi học lại giữ nguyên lịch sử, không phát sinh phí cho thời gian nghỉ | M |
| ATT-01 | Buổi còn học sinh chưa điểm danh hiện trong danh sách ca lệch, không bị tính là vắng và không trừ buổi của gói | T |
| ATT-02 | Với học phí theo tháng, một buổi vắng chỉ được giảm tiền hoặc học bù. Với gói buổi, học bù có mặt trừ đúng 1 buổi | T |
| ATT-03 | Sửa điểm danh sau khi phát hành phiếu cho xem chênh lệch và chỉ tạo điều chỉnh khi được duyệt | T |
| TUI-01 | Chạy chốt kỳ hai lần liên tiếp vẫn chỉ có một khoản cho mỗi ghi danh và kỳ | T |
| TUI-02 | Phí 800.000đ, vào khi còn 5 trên 8 buổi, ra đúng 500.000đ | T |
| TUI-03 | Đăng ký gói 12 buổi, đơn giá 150.000đ, tạo ngay đúng một khoản 1.800.000đ có hạn trước buổi đầu tiên | T |
| PKG-01 | Gói 12 buổi, 5 lần có mặt, 1 đi muộn, 1 vắng có phép, 1 vắng không phép: còn đúng 6 buổi | T |
| PKG-02 | Sửa điểm danh từ có mặt sang vắng trả lại đúng 1 buổi, kể cả khi gửi lại yêu cầu | T |
| PKG-03 | Gói 1.800.000đ đã đóng đủ, học 5 trên 12 buổi rồi nghỉ hẳn: hệ thống đề nghị hoàn hoặc chuyển 1.050.000đ | T |
| PKG-04 | Học vượt gói 1 buổi rồi đóng gói 12 buổi mới: gói mới còn 11 buổi | T |
| PKG-05 | Gói còn đúng 2 buổi thì học sinh hiện trong danh sách nhắc đóng gói mới | T |
| CON-01 | Lưu được học sinh khi bỏ trống ngày sinh và địa chỉ | T |
| CON-02 | Không ghi được đồng ý nếu thiếu người đồng ý, thời điểm, mục đích hoặc phiên bản mẫu | T |
| CON-03 | Học sinh chưa có đồng ý hiện cảnh báo, nhưng vẫn điểm danh và phát hành phiếu được | T |
| CON-04 | Phụ huynh từ chối hoặc rút đồng ý: hệ thống ngừng tạo điểm danh và phiếu mới cho học sinh đó, và báo trung tâm | T |
| CON-05 | Xóa hồ sơ theo yêu cầu của phụ huynh: không bảng nào còn tên, ngày sinh, địa chỉ hay liên hệ của em, còn sổ tiền không đổi | T |
| TUI-04 | Khóa 3.000.000đ chia hai đợt tạo đúng hai khoản có hạn riêng, không tạo lại khi chạy lại | T |
| TUI-05 | Đổi giá không làm thay đổi phiếu đã phát hành | T |
| TUI-06 | Lớp theo tháng mở ngày 20/1 có kỳ đầu từ 20/1 đến 19/2, thu trọn phí tháng | T |
| TUI-07 | Trung tâm hủy một buổi: học phí tháng không đổi, buổi đó cần học bù | T |
| TUI-08 | Khóa 3.000.000đ có 24 buổi, vào khi đã học 6 buổi, ra đúng 2.250.000đ | T |
| TUI-09 | Khóa đó đã đóng đủ, nghỉ sau 10 buổi: mặc định không trả lại; chọn trả lại thì ra đúng 1.750.000đ; chọn bảo lưu thì giữ đúng 14 buổi | T |
| TUI-10 | Học sinh bảo lưu 14 buổi vào lại từ buổi 11 của khóa 24 buổi: không phải đóng thêm, số buổi bảo lưu về 0 | T |
| TUI-11 | Bảo lưu 14 buổi, vào lớp khi còn 18 buổi: không tự tạo khoản thu, 4 buổi chênh hiện trong danh sách chờ kế toán | T |
| PAY-01 | Quét QR trên các app ngân hàng đã chọn hiện đúng tài khoản, số tiền và mã tham chiếu | T |
| PAY-02 | Tạo QR, phụ huynh báo đã chuyển hoặc lễ tân ghi nhận đều không làm giảm công nợ | T |
| PAY-03 | Xác nhận tiền, phân bổ và nhật ký cùng thành công hoặc cùng thất bại | T |
| PAY-04 | Bấm xác nhận hai lần, hoặc hai người cùng xác nhận, chỉ tạo một thanh toán | T |
| PAY-05 | Phiếu 500.000đ nhận 600.000đ: phiếu PAID, số dư học sinh tăng 100.000đ | T |
| PAY-06 | Phiếu 500.000đ nhận 300.000đ: phiếu PARTIALLY_PAID, còn nợ 200.000đ | T |
| PAY-07 | Hủy xác nhận tạo bút toán đảo và mở lại đúng số nợ | T |
| STM-01 | Nhập lại một sao kê không tạo giao dịch trùng | M |
| STM-02 | Giao dịch sao kê của phiếu đã xác nhận tay gắn vào thanh toán cũ, không tạo thanh toán mới | M |
| STM-03 | Không giao dịch nào thành CONFIRMED nếu chưa có người duyệt | M |
| REM-01 | Tin nhắc có đúng số tiền còn nợ tại lúc soạn, không phải số tiền gốc của phiếu | T |
| PAR-01 | Link mời hết hạn hoặc đã dùng không tạo được liên kết | T |
| PAR-02 | Phụ huynh có hai con ở hai trung tâm thấy cả hai, không thấy học sinh khác | M |
| PAR-03 | Yêu cầu liên kết chưa duyệt không cho xem dữ liệu nào | M |
| PAR-04 | Thu hồi liên kết chặn quyền xem ngay ở yêu cầu kế tiếp | T |
| OFF-01 | Điểm danh khi mất mạng còn nguyên sau khi tắt và mở lại ứng dụng, trên iPhone và Android | M |
| OFF-02 | Gửi lại cùng một thao tác không ghi hai lần | M |
| OFF-03 | Hai người sửa cùng một học sinh: hệ thống báo xung đột, không ghi đè ngầm | M |
| OFF-04 | Người đã bị thu hồi quyền đồng bộ thì bị từ chối | M |
| TCH-01 | Bảng số buổi dạy khớp số buổi COMPLETED, không tính buổi hủy | M |
| EXP-01 | Sửa hoặc hủy chi phí cập nhật báo cáo và lưu nhật ký | M |
| RPT-01 | Tổng còn nợ trên báo cáo bằng tổng còn nợ của từng phiếu trong cùng bộ lọc | T |
| PLN-01 | Vượt giới hạn gói chỉ chặn thêm học sinh, không chặn chốt kỳ và xuất dữ liệu | M |
| ADM-01 | Nhân viên hỗ trợ không mở được dữ liệu trung tâm khi chưa nhập lý do, và mất quyền xem khi hết hạn | T |
| ADM-02 | Mọi lần truy cập hỗ trợ, kể cả của quản trị hệ thống, có trong nhật ký với người, lý do và thời gian | T |
| ADM-03 | Thêm người vào nhóm hoặc bỏ ra thì quyền đổi ngay ở yêu cầu kế tiếp. Mọi thay đổi nhóm, vai trò và permission có nhật ký | T |
| ADM-04 | Kế toán nội bộ và kinh doanh không đọc được hồ sơ, điểm danh hay học phí của học sinh | M |
| ADM-05 | Người thuộc hai nhóm có tổng quyền của cả hai nhóm. Đổi vai trò của nhóm thì mọi người trong nhóm đổi quyền | T |
| ADM-06 | Người có quyền gán không cấp được permission mà mình không có. Không thao tác nào làm mất quản trị hệ thống cuối cùng | T |

## 11. Lộ trình, chỉ số và rủi ro

### 11.1 Lộ trình

Bản dùng thử cho bạn bè nhắm Jan 24, 2027, tức khoảng một tháng từ ngày viết. Phạm vi từng giai đoạn đã chốt ở mục 3; mốc theo tuần dưới đây là đề xuất.

| Thời gian | Kết quả cần có |
| --- | --- |
| 24/12–31/12 | Tổ chức, đăng nhập, phân quyền cho trung tâm và nhân viên nội bộ, học sinh, đồng ý của phụ huynh, nhập Excel, lớp, ghi danh, lịch. Kiểm thử cô lập dữ liệu |
| 01/01–07/01 | Điểm danh, học bù. Ba kiểu học phí kèm bộ ca mẫu. Chốt kỳ |
| 08/01–14/01 | Phiếu, VietQR, xác nhận tay, công nợ, số dư, tin nhắc phí |
| 15/01–23/01 | Tài khoản phụ huynh bản gọn. Diễn tập khôi phục dữ liệu, sửa lỗi, chuẩn bị dữ liệu cho người dùng thử |
| Khoảng 24/01 | Mở cho vài bạn bè, thử với kỳ học phí cuối tháng 1 |
| Sau bản dùng thử | Thử lưu ngoại tuyến trên iPhone trước, rồi làm điểm danh ngoại tuyến, nhập sao kê, thu chi, báo cáo nâng cao, phụ huynh tự xin liên kết |
| Trước khi marketing rộng | Bạn bè đã dùng qua một kỳ học phí sau Tết. Có kết luận pháp lý và đã lập pháp nhân |

Tết Đinh Mùi rơi vào 06/02/2027, nên nhiều lớp nghỉ ngay sau khi bản dùng thử mở. Tháng 2 là ca thử tốt cho hủy buổi và học bù, nhưng không đại diện cho một tháng thường. Nên lấy kỳ tháng 3 làm căn cứ (đề xuất).

Nếu trễ, đề xuất cắt gợi ý dùng số dư trước, rồi để đội VietClass nhập Excel giúp khách. Không cắt chống thu trùng, nhật ký, phân quyền hay cô lập dữ liệu.

### 11.2 Phân công cho 3 người

| Mảng | Phụ trách |
| --- | --- |
| Khách hàng và sản phẩm | Phỏng vấn, tuyển người dùng thử, công thức học phí, hỗ trợ |
| Tiền và dữ liệu | Học phí, thu tiền, phân quyền, sao lưu |
| Ứng dụng và vận hành | Giao diện điện thoại, ngoại tuyến, triển khai, giám sát |

AI agent viết code, kiểm thử và tài liệu. Mọi thay đổi ở phần tiền và phân quyền cần một người đọc và duyệt (đề xuất).

### 11.3 Chỉ số

Thước đo chính là số tổ chức chốt xong một kỳ học phí. Các ngưỡng đều là đề xuất, lấy từ [tài liệu thị trường](https://claude.ai/artifact/GdmGNEzkvjsZME2PRx1N7u).

| Chỉ số | Ngưỡng đạt |
| --- | --- |
| Kích hoạt | 60% tổ chức có từ 10 học sinh và một buổi điểm danh trong 7 ngày |
| Giá trị đầu tiên | 50% tổ chức đã kích hoạt chốt được kỳ đầu |
| Giữ chân | 70% trong số đó chốt tiếp kỳ thứ hai |
| Độ đúng | Dưới 1% phiếu phải sửa do hệ thống tính sai |
| Trả tiền | Ít nhất 3 trong 5 trung tâm chạy thử trả tiền |

Với vài người bạn dùng thử, các tỷ lệ này chưa có ý nghĩa. Bản dùng thử chỉ cần trả lời: số tiền có đúng không, và chốt kỳ có nhanh hơn cách cũ không.

Giá để hỏi khách: miễn phí 3 tháng (thay cho mức miễn phí tới 50 học sinh), Giáo viên 79.000đ/tháng, Trung tâm 299.000đ/tháng, Trung tâm Plus 599.000đ/tháng. Akagi duyệt ngày 31/12/2026, chi tiết ở [Gói dịch vụ](goi-dich-vu.md).

### 11.4 Rủi ro

| Rủi ro | Cách giảm |
| --- | --- |
| Tính sai tiền làm mất lòng tin | Bộ ca mẫu, chạy song song với Excel ở kỳ đầu, người duyệt trước khi phát hành |
| Một tháng không đủ | Khóa phạm vi dùng thử, cắt theo thứ tự đã nêu |
| Dữ liệu học sinh thật khi pháp lý chưa rõ | Hỏi luật sư ngay. Trong lúc chờ, chỉ dùng dữ liệu giả |
| Bạn bè khen nhưng không đại diện cho khách | Có ít nhất một trung tâm 50–300 học sinh trong nhóm thử, và phỏng vấn người lạ song song |
| iPhone xóa dữ liệu ngoại tuyến | Thử trước khi viết phần ngoại tuyến. Nếu không ổn, làm app riêng sớm hơn |
| Đối soát tay bị chê | Đo thời gian đối soát. Khi cần, nối payOS hoặc SePay, cả hai nhận tài khoản cá nhân theo tài liệu thị trường |

## 12. Thay đổi so với v1.0 và v1.1

Bản này thay thế v1.0 và v1.1 làm nguồn chính cho MVP. Quy tắc lương và hybrid trong v1.1 mục 5 vẫn là tài liệu tham khảo cho giai đoạn sau.

| Chủ đề | v1.0 và v1.1 | v1.2 | Ai quyết định |
| --- | --- | --- | --- |
| Nền tảng | Web, iOS và Android | Web cài được lên điện thoại trước | Akagi |
| Ngoại tuyến | Toàn bộ nghiệp vụ | Xem lịch và điểm danh, sau bản dùng thử | Akagi |
| Học phí | Tháng, khóa, buổi và hybrid | Bỏ hybrid khỏi MVP | Akagi |
| Học phí theo buổi | Tính phí từ từng buổi đủ điều kiện | Gói trả trước, vắng không trừ buổi | Akagi |
| Đồng ý của phụ huynh | Mới nêu nguyên tắc | Có mẫu, bản ghi và cách rút đồng ý | Akagi |
| Nhân viên nội bộ | Một vai trò Platform Admin | Permission, vai trò, nhóm, người dùng; quản trị có toàn quyền | Akagi |
| Lương | Lương hybrid đầy đủ | Bảng đếm số buổi dạy | Akagi |
| Chi nhánh | Quản lý và báo cáo đầy đủ | Chỉ có trong database | Akagi |
| Phụ huynh | Tài khoản, hai cách liên kết | Giữ tài khoản. Trung tâm mời trước, phụ huynh xin liên kết sau | Akagi |
| Đối soát | Nhân viên xác nhận tay | Thêm gợi ý khớp từ sao kê sau bản dùng thử | Akagi |
| Nhập Excel | P1 trong v1.0 | Có trong bản dùng thử | Akagi |
| Học bù | Một trạng thái điểm danh | Lượt tham dự gắn với buổi gốc | Đề xuất |
| Số dư học sinh | Chưa mô tả | Sổ cộng trừ, xử lý chuyển thừa và hoàn tiền | Đề xuất |
| Gói dịch vụ | Mới có giả thuyết giá | Gói theo số học sinh, ngày hết hạn và tính năng; 3 tháng miễn phí; bật bằng tay | Akagi |
| Cổng học sinh | Có trong v1.1 | Để sau | Đề xuất |

### User story của v1.0

- **Trong MVP:** US-001 đến 006, 008 đến 037, 039, 040, 044 đến 048. US-041 làm bằng tin nhắn soạn sẵn, người dùng tự gửi.
- **Để sau:** US-007 (đăng nhập Google), US-038 (duyệt lương), US-042 và 043 (cổng học sinh), US-049 (lọc theo chi nhánh).
