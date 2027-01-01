---
title: Thiết kế kỹ thuật và kế hoạch 4 tuần VietClass
sidebar:
  label: Thiết kế kỹ thuật
---

# Thiết kế kỹ thuật và kế hoạch 4 tuần VietClass

Bản chép ngày 24/12/2026 từ [Claude Docs](https://claude.ai/artifact/SxTZFB4r3Qqkn8LYrLeUbT).

## 1. Tóm tắt

VietClass bắt đầu bằng một ứng dụng Go chia module rõ ràng, một database PostgreSQL và một máy chủ ảo (VM) tại Việt Nam. Cách chia này cho phép tách microservice và lên Kubernetes sau mà không phải viết lại. Yêu cầu nghiệp vụ lấy từ [PRD v1.2](prd-v1.2.md).

**Akagi đã chốt:** Go, PostgreSQL, dữ liệu đặt tại Việt Nam, bắt đầu với 1 VM, và phiên bản công nghệ theo các repo `vietgara`. Ứng dụng web dùng React với Vite, trang giới thiệu dùng Astro, mobile dùng Flutter. Bản dùng thử không chạy Redis hay Kafka, dự kiến khoảng 24/01/2027. Bản sao lưu đặt ở nhà cung cấp thứ hai, cũng tại Việt Nam. Code nằm ở repo `viettechno/vietedu`, nhánh mặc định `master`.

### Cần Akagi duyệt

| Đề xuất | Lý do | Nếu chọn khác |
| --- | --- | --- |
| Một ứng dụng Go chia module, chưa tách microservice | 3 người làm trong 4 tuần, xác nhận tiền gọn trong một transaction | Microservice ngay sẽ ăn vào thời gian làm học phí |
| Mỗi người giữ trọn một mảng (mục 5) | Cả 3 người đều làm được mọi phần, ít phải chờ nhau | Chia theo backend và frontend sẽ phải bàn giao nhiều hơn |

**Điều kiện trước 24/01:** chỉ nhập dữ liệu học sinh thật khi luật sư đã trả lời các câu hỏi ở PRD mục 9.2. Nếu chưa có câu trả lời, bạn bè dùng thử bằng dữ liệu giả.

## 2. Kiến trúc và công nghệ

Mọi thứ chạy trên một VM, nhưng mỗi module chỉ được nói chuyện với module khác qua interface Go hoặc sự kiện.

```mermaid
flowchart TB
  web["Ứng dụng web (React)<br/>cài được lên màn hình chính điện thoại"] --> caddy
  flutter["App Flutter<br/>sau bản dùng thử, dùng chung API"] -.-> caddy
  subgraph vm["VM tại Việt Nam"]
    caddy["Caddy: HTTPS và file tĩnh của ứng dụng web"] --> go
    subgraph go["Ứng dụng Go: API và tác vụ nền"]
      identity["Tài khoản<br/>tổ chức, phân quyền"]
      learning["Lớp học<br/>học sinh, lịch, điểm danh"]
      finance["Tài chính<br/>học phí, thu tiền, tách sau cùng"]
      bankfeed["Ngân hàng<br/>giao dịch tiền vào từ mọi nguồn"]
      notify["Thông báo<br/>email mời, tin nhắc phí"]
    end
    go --> pg[("PostgreSQL 19: chia schema theo module,<br/>cô lập dữ liệu theo tổ chức")]
  end
  pg -->|"nhật ký thay đổi, tối đa mỗi phút"| backup["Kho sao lưu tại nhà cung cấp thứ hai<br/>tại Việt Nam, mã hóa trước khi gửi"]
```

### Quy tắc ranh giới

- Mỗi module có một schema PostgreSQL riêng. Không module nào ghi vào bảng của module khác.
- Đọc dữ liệu của module khác phải qua interface Go của module đó. CI kiểm tra import để chặn vi phạm.
- Học phí và thu tiền là hai package Go nhưng chung một schema. Xác nhận tiền, phân bổ, công nợ và nhật ký phải cùng thành công hoặc cùng thất bại (PAY-03).
- Việc phát sinh sau một thay đổi, ví dụ gửi email mời, được ghi vào hàng đợi River trong cùng transaction. Transaction hỏng thì việc đó cũng không chạy. River đảm nhận vai trò của bảng `outbox_events` trong PRD.
- Công thức học phí là hàm thuần: không đọc database, không đọc đồng hồ. Mỗi khoản phải thu lưu lại đầu vào và từng bước tính.

### Công nghệ

| Phần | Chọn | Ghi chú |
| --- | --- | --- |
| Backend | Go 1.27.5, router `net/http` | Ít phụ thuộc, build ra một file chạy |
| Truy cập dữ liệu | pgx 5.13.0 và sqlc | Viết SQL thật, sinh code Go có kiểu |
| Migration | golang-migrate 4.20.1 | File SQL, chạy tuần tự |
| Tác vụ nền | River | Hàng đợi nằm ngay trong PostgreSQL, nên bản dùng thử không cần Redis hay Kafka |
| Database | PostgreSQL 19.0 | [Ra ngày 19/11/2026](https://postgresql.org/about/news/postgresql-19-released-3449). Cần cập nhật các bản vá 19.x ngay khi có |
| Máy chủ web | Caddy 2.11 | HTTPS tự động, phục vụ file tĩnh |
| Hợp đồng API | OpenAPI viết trước | Sinh code cho Go, TypeScript, và Dart khi làm Flutter |
| Ứng dụng web | React 19.3, Vite 8.4, TypeScript 6.0, Tailwind CSS 4.3, TanStack Query | Đóng gói thành file tĩnh, cài được lên điện thoại |
| Trang giới thiệu | Astro 7.4 | Làm trước đợt marketing rộng, không thuộc 4 tuần này. Không chứa dữ liệu học sinh |
| Mobile | Flutter 3.50, Riverpod, go_router | Sau bản dùng thử |
| Đọc file Excel | excelize | Đọc trên server, giới hạn kích thước file |
| Mã VietQR | Tự sinh trong Go | Không gửi tên hay số tiền của học sinh sang dịch vụ tạo ảnh QR bên ngoài |

Phiên bản Go, PostgreSQL, pgx, golang-migrate, Caddy, web và Flutter lấy theo `vietgara`; excelize cũng đang được dùng ở đó. sqlc và River là đề xuất thêm, chỉ đưa vào repo khi có truy vấn và tác vụ nền đầu tiên. `vietgara` dùng Kafka cho sự kiện, còn bản dùng thử của VietClass dùng River để bớt một hệ thống phải vận hành.

Chỉ thêm Redis khi chạy nhiều bản ứng dụng và cần cache hoặc giới hạn truy cập dùng chung. Chỉ thêm Kafka khi đã tách service và nhiều service cùng đọc một luồng sự kiện.

### Quy ước API

- Đường dẫn bắt đầu bằng `/v1`. Web và Flutter dùng chung API.
- Web đăng nhập bằng cookie `HttpOnly`. Flutter dùng token. Cả hai trỏ về cùng một bảng phiên đăng nhập, nên khóa tài khoản có hiệu lực ngay.
- Ghi tiền đã nhận gửi kèm `revision` của học sinh (số lần đã ghi tiền, số còn nợ, số dư) thay cho `Idempotency-Key`. Bấm hai lần, hoặc hai người cùng ghi, thì lần sau nhận `tuition_changed` và không ghi gì (PAY-04). Xác nhận một khoản chờ thì dựa vào trạng thái của chính khoản đó.
- Phát hành học phí không cần `Idempotency-Key`: người dùng gửi lại con số đang xem (tiền, số gói hoặc `revision` của tháng). Con số đã khác, ví dụ vì bấm hai lần, thì server trả `tuition_changed` và không ghi gì. Khóa nguồn duy nhất trong database là lớp chặn cuối.
- Điểm danh dùng số phiên bản của từng học sinh thay cho `Idempotency-Key`: gửi lại cùng trạng thái thì không ghi thêm gì, còn sửa dựa trên bản cũ thì bị từ chối. Khi làm ngoại tuyến, server cũng nhờ đó phát hiện được hai người sửa cùng một học sinh.

## 3. Database

Bản nháp có 43 bảng và đã chạy được trên PostgreSQL 19.0. Bộ kiểm thử kèm theo đạt các ca ORG-01, PKG-01 đến PKG-04, PAY-05, PAY-07 và phần chống trùng khoản của TUI-01 ở mức dữ liệu. Trong repo, schema là `backend/migrations/000001_initial_schema.up.sql`, kiểm thử là `backend/migrations/testdata/schema_checks.sql`. Ứng dụng kết nối bằng role `vietedu_app`, không phải chủ bảng.

| Schema | Bảng chính | Giữ vai trò |
| --- | --- | --- |
| identity | organizations, branches, users, memberships, role_permissions, auth_sessions | Ai được làm gì, ở tổ chức nào |
| learning | students, guardians, guardian_links, consent_records, classes, enrollments, class_sessions, attendance_records | Lớp học và điểm danh |
| finance | tuition_policy_versions, session_packages, session_ledger_entries, receivables, adjustments, tuition_statements, payments, payment_allocations, student_credit_entries, refunds | Phải thu, đã thu, số buổi và số dư |
| subscription | features, plans, plan_features, periods | Gói dịch vụ của từng tổ chức, xem [Gói dịch vụ](goi-dich-vu.md) |
| bankfeed | bank_transactions | Giao dịch tiền vào từ nhập tay, sao kê hoặc API |
| platform | audit_logs, idempotency_keys, import_batches, reminder_logs | Nhật ký, chống gửi trùng, nhập file |

### Cô lập dữ liệu giữa các tổ chức

Có ba lớp chặn, nên một lỗi code đơn lẻ không đủ làm lộ dữ liệu.

1. Code kiểm tra quyền và phạm vi ở mỗi API.
2. PostgreSQL lọc theo tổ chức bằng row-level security. Mỗi transaction khai báo tổ chức đang làm việc; quên khai báo thì không thấy dòng nào.
3. Khóa ngoại luôn ghép `organization_id`. Không thể gắn lớp của tổ chức A vào chi nhánh của tổ chức B.

Lớp 2 và 3 không phân biệt người dùng trong cùng một tổ chức. Phụ huynh chỉ xem con mình và giáo viên chỉ xem lớp mình vẫn do code đảm nhận, nên cần kiểm thử riêng (PAR-04, PAR-02).

### Phân quyền cho nhân viên nội bộ VietClass

Quyền đi theo chuỗi **quyền → vai trò → nhóm → nhân viên**, do Akagi chốt. Nhân viên nội bộ có tài khoản, trang quản trị và role database riêng (`vietedu_ops`), tách hẳn khỏi tài khoản của trung tâm.

| Bảng trong schema `ops` | Vai trò |
| --- | --- |
| permissions | Danh mục quyền, ví dụ `support.view_finance`. Chỉ migration được sửa |
| roles, role_permissions | Vai trò gồm nhiều quyền. Quản trị hệ thống tạo và sửa được |
| groups, group_roles, group_members | Nhóm nhận vai trò, nhân viên vào nhóm. Một người có thể ở nhiều nhóm |
| staff_users, staff_sessions | Tài khoản nội bộ, có xác thực hai lớp |
| staff_links | Link dùng một lần để đặt mật khẩu và mã hai lớp |
| support_access | Phiên xem dữ liệu một trung tâm: ai, lý do, phạm vi, hạn 60 phút |
| audit_logs | Nhật ký chỉ thêm, quản trị hệ thống cũng không sửa hay xóa được từ trang quản trị |

Năm vai trò có sẵn trong dữ liệu. Bản dùng thử chỉ dùng hai vai trò đầu.

| Vai trò | Quyền ban đầu |
| --- | --- |
| Quản trị hệ thống | Mọi quyền, kể cả quyền thêm sau này |
| Hỗ trợ khách hàng | Danh sách trung tâm, mở phiên xem lớp học hoặc học phí |
| Kế toán nội bộ | Danh sách trung tâm, gói dịch vụ |
| Kinh doanh và marketing | Danh sách trung tâm, khách tiềm năng |
| Kỹ thuật | Danh sách trung tâm, tình trạng hệ thống |

Database tự chặn các trường hợp sau, kể cả khi code có lỗi:

- **Leo quyền:** không ai gán, gỡ hoặc đặt lại mật khẩu cho người có quyền cao hơn mình. Quyền từ nhiều nhóm cộng dồn, không có quyền “cấm”.
- **Mất quản trị:** không gỡ hoặc khóa được quản trị hệ thống cuối cùng. Người còn chờ link thiết lập chưa vào được nên không tính.
- **Xem dữ liệu trung tâm khi chưa mở phiên:** áp dụng cả với quản trị hệ thống. Hết 60 phút, đóng phiên hoặc khóa nhân viên thì mất quyền xem ngay ở truy vấn kế tiếp.
- **Sửa dữ liệu trung tâm:** phiên hỗ trợ chỉ được đọc. Nhân viên VietClass không xác nhận tiền, hoàn tiền hay chốt kỳ thay trung tâm.

Phiên hỗ trợ chỉ thấy mã và tên học sinh, không thấy ngày sinh, địa chỉ, liên hệ phụ huynh, tài khoản ngân hàng hay sao kê. Chủ trung tâm xem được lịch sử VietClass đã mở dữ liệu của mình và lý do (đề xuất).

Database ghi lại mỗi phiên. Việc ghi từng màn hình đã xem do code đảm nhận, nên cần kiểm thử riêng. Người có quyền quản trị máy chủ database vẫn đọc được dữ liệu trực tiếp, vì vậy quyền này chỉ cấp cho rất ít người.

**Phía trung tâm** dùng cùng mô hình nhưng dữ liệu quyền tách theo từng trung tâm. Bản dùng thử giữ một vai trò có sẵn trên `memberships`. Khi cần nhóm và vai trò tự tạo, một migration thêm các bảng có `organization_id` và chuyển mỗi vai trò cũ thành một nhóm. Code không phải đổi vì chỉ kiểm tra quyền, không kiểm tra tên vai trò.

Schema của phần này nằm ở migration 2 và 11.

**Trang quản trị nội bộ** có trong bản dùng thử, gồm tìm trung tâm, tạm khóa và mở lại, xem dữ liệu để hỗ trợ, nhân viên, nhóm và nhật ký. Các lựa chọn dưới đây do Claude đề xuất:

- **Tách hẳn khỏi app của trung tâm.** Cùng chương trình nhưng chạy tiến trình riêng (`server ops`), địa chỉ riêng, cookie riêng và hợp đồng API riêng (`api/ops.yaml`). Server mà mọi người vào được không có đường nào tới bảng của nhân viên nội bộ, và ngược lại không dùng nhầm được tài khoản database của nhau.
- **Bắt buộc mã hai lớp (TOTP).** Đăng nhập cần email, mật khẩu và mã 6 số cùng lúc. Sai phần nào cũng nhận một câu trả lời. Mỗi mã dùng một lần. Đúng mật khẩu mà sai mã 10 lần trong một giờ thì tài khoản phải chờ, và nhật ký ghi rõ có người biết mật khẩu. Phiên đăng nhập kéo dài 12 giờ, không tự gia hạn.
- **Không gửi email.** Người thêm nhân viên nhận một link dùng trong 3 ngày và tự gửi. Quên mật khẩu hoặc mất điện thoại cũng xin link mới. Mỗi lần mở link sinh một mã hai lớp khác. Link hết dùng được khi người tạo không còn đủ quyền với tài khoản đó.
- **Quản trị viên đầu tiên** được tạo bằng lệnh `server create-admin` trên máy chủ. Lệnh này cũng là đường quay lại khi quản trị viên duy nhất mất điện thoại.
- **Bí mật của mã hai lớp** được mã hóa bằng AES-256-GCM với khóa `STAFF_TOTP_KEY`, gắn với từng tài khoản. Lộ bản sao lưu database thì chưa đủ để tạo mã.
- **Xem dữ liệu:** lớp học và học phí là hai lượt riêng, mỗi lượt cần lý do. Mỗi màn hình được ghi nhật ký trong cùng transaction đọc dữ liệu: không ghi được thì không trả dữ liệu. Lượt học phí không thấy tên lớp.
- **Tạm khóa trung tâm** cần lý do. Nhân viên và phụ huynh của trung tâm bị chặn ngay ở yêu cầu kế tiếp, dữ liệu giữ nguyên. Nhân viên hỗ trợ vẫn mở lượt xem được.
- **Chưa có trên giao diện:** tạo và sửa vai trò, xóa nhóm, và màn hình cho chủ trung tâm xem lịch sử VietClass đã mở dữ liệu.

### Đăng nhập, tổ chức và lời mời

Đã có trong module `identity` và migration `000003_accounts`. Các điểm dưới đây là đề xuất, trừ mô hình quyền đã chốt.

- **Đăng nhập** bằng email và mật khẩu. Phiên kéo dài 30 ngày và tự gia hạn khi còn dùng. Đặt lại mật khẩu thì mọi thiết bị bị đăng xuất. Muốn xác minh email phải đang đăng nhập đúng tài khoản đó, để chủ hộp thư không vô tình xác nhận tài khoản do người khác lập bằng email của mình.
- **Quyền** của từng vai trò nằm trong `identity.role_permissions`, theo bảng ở PRD mục 4. Mỗi transaction của tổ chức gọi `identity.Authorize` trước tiên, nên thu hồi nhân viên, đổi vai trò hoặc tạm khóa trung tâm có hiệu lực ngay ở yêu cầu kế tiếp.
- **Không cấp quyền cao hơn quyền của mình.** Quản trị chưa được ủy quyền tài chính thì không mời, đổi hay ngừng được kế toán; việc đó do chủ làm (đã duyệt 2026-12-24). Không ai tự đổi quyền của mình, và không ai đổi được chủ. Chưa có màn hình ủy quyền và chuyển quyền sở hữu.
- **Lời mời** là link dùng một lần, hạn 7 ngày, gắn với một email, và chỉ trung tâm mới mời được. Người mời thấy link một lần để tự gửi qua Zalo; hệ thống chỉ gửi kèm email khi người mời đã xác minh email của mình. Ngừng hoặc đổi vai trò một người thì lời mời họ đã tạo, và lời mời đang chờ gửi cho họ, hết tác dụng.
- **Token** trong link nằm sau dấu `#`, nên không vào log máy chủ. Database chỉ lưu dạng băm.
- **Gửi email** đi qua interface `notify.Mailer`, chọn bằng `MAIL_PROVIDER` như VietGara: `smtp` cho hộp thư giả ở máy dev, `mailjet` để gửi thật. Tắt theo dõi mở thư và bấm link của Mailjet, vì link chứa token dùng một lần. Email được gửi ngay sau transaction, chưa qua River: nếu backend tắt đúng lúc thì email có thể mất và người dùng bấm gửi lại. Đưa River vào khi có việc nền không được phép mất.
- **Giới hạn số lần thử** đếm trong bộ nhớ của một tiến trình. Chạy nhiều bản backend thì phải chuyển sang nơi dùng chung.
- Truy vấn viết trực tiếp bằng pgx, chưa dùng sqlc.

### Học sinh, phụ huynh, đồng ý và nhập Excel

Đã có trong module `learning` và migration `000004_students`. Các điểm dưới đây là đề xuất, trừ phần đã chốt ở PRD mục 6.11.

- **Bắt buộc** tên học sinh và một liên hệ phụ huynh có số điện thoại hoặc email. Mã học sinh để trống thì hệ thống đặt `HS0001`, `HS0002`…
- **Ai thấy ai:** người có `student.view` thấy mọi học sinh. Người chỉ có `student.view_own` (giáo viên) thấy học sinh đang ghi danh ở lớp mình dạy, kể cả liên hệ phụ huynh. Mọi truy vấn đi qua `visibleStudents`.
- **Hồ sơ có thể trùng** là cùng tên không dấu, và cùng ngày sinh hoặc cùng liên hệ. Hai ngày sinh khác nhau và tên khác dấu (An, Ân) thì tính là hai em. Hệ thống chỉ cảnh báo, người dùng quyết định.
- **Phụ huynh có nhiều con:** nhập cùng tên, số điện thoại và email thì các em dùng chung một liên hệ. Sửa liên hệ sẽ đổi cho mọi em, màn hình có báo trước.
- **Đồng ý** chỉ thêm dòng, giữ tên và quan hệ của người trả lời lúc đó, và trỏ tới đúng phiên bản mẫu. Câu trả lời gần nhất là trạng thái hiện tại. Chỉ cha, mẹ hoặc người giám hộ đồng ý được. Nội dung mẫu ở `backend/internal/learning/consent_form_v1.txt` là **bản nháp, cần luật sư xem**; đổi nội dung thì thêm phiên bản mới.
- **Từ chối hoặc rút đồng ý** (CON-04, Akagi chốt ngày 24/12/2026): hệ thống ngừng tạo điểm danh và phiếu học phí mới cho em đó. Khoản và phiếu đã phát hành vẫn còn và vẫn điều chỉnh được. Code đọc câu trả lời gần nhất qua `consentOf`; cột `processing_stopped_at` không dùng.
- **Nhập Excel** gồm hai lần gửi cùng một file: xem trước, rồi nhập. Server không giữ file hay nội dung xem trước, nên không có bản sao dữ liệu cá nhân bị bỏ quên. Lần nhập đọc và kiểm tra lại từ đầu, bỏ qua dòng lỗi và dòng có thể trùng mà người dùng không chọn. Sau khi nhập chỉ lưu dạng băm của file và dòng nào thành học sinh nào.
- **Giới hạn file:** `.xlsx`, 2 MB, 1000 học sinh, 16 MB sau khi giải nén. Hai file được đọc cùng lúc.

### Xuất và xóa hồ sơ một học sinh

Làm theo yêu cầu của phụ huynh (PRD mục 9.2), migration `000017_erase_students`. Các điểm dưới đây là đề xuất, cần luật sư xem phần được giữ lại.

- **Ai làm:** chỉ chủ (`organization.manage`), kể cả khi gói dịch vụ đã hết hạn. Phụ huynh yêu cầu với trung tâm, chưa tự bấm được.
- **Xuất** (`GET /students/{id}/export`): một file Excel gồm hồ sơ, liên hệ, đồng ý, ghi danh, điểm danh và mọi sổ tiền của em. Module `learning` gọi `finance` qua `learning.Billing.ExportStudent`. File có cả ghi chú nội bộ, nên chủ xem lại trước khi gửi.
- **Xóa hẳn** khi em chưa từng ghi danh và chưa có dòng tiền nào. **Ẩn danh** trong mọi trường hợp khác. Server tự chọn, `GET /students/{id}/erasure` cho biết trước.
- **Ẩn danh bỏ:** tên, ngày sinh, địa chỉ, liên hệ (liên hệ dùng chung với anh chị em thì còn ở các em đó), quyền xem của tài khoản phụ huynh, lý do giảm giá của ghi danh, lý do sửa điểm danh, và tên người trả lời cùng ghi chú bằng chứng trong bản ghi đồng ý.
- **Ẩn danh giữ:** mã học sinh để đối chiếu sổ, ghi danh, điểm danh, ngày và nội dung câu trả lời đồng ý, và toàn bộ `finance`, kể cả các lý do. Không sửa sổ tiền, nên tên người gõ trong lý do điều chỉnh, hoàn tiền, hủy khoản thu, trong lý do hủy buổi học của cả lớp hoặc trong mã học sinh thì vẫn còn; màn hình có nhắc. Tài khoản đăng nhập là của phụ huynh nên không bị xóa.
- **Phải xong trước:** em đã nghỉ mọi lớp và ngày học cuối đã qua, không còn nợ, số dư, khoản chờ xác nhận, buổi chưa học đang chờ quyết định hay học phí tháng bị lệch chưa quyết định. Sau khi xóa thì không còn biết liên hệ với ai. Buổi bảo lưu, và buổi đã học ở lớp đã nghỉ mà chưa điểm danh hoặc chưa tính tiền, thì chỉ cảnh báo: chủ được quyền bỏ phần đó. Gia đình đã rút đồng ý thì không cảnh báo buổi chưa tính tiền, vì đằng nào cũng không tạo khoản thu mới được (CON-04).
- **Không lấy lại được:** phải gõ lại mã học sinh. Hồ sơ có `students.erased_at` thì không sửa, không cho học lại, và `consentOf` trả về WITHDRAWN nên không có điểm danh hay khoản thu mới (CON-04). `finance` từ chối ghi tiền mới và tăng khoản cũ (`student_erased`), không cho sửa mức giảm và điểm danh cũ vì lý do gõ mới có thể lại có tên, nhưng vẫn cho đảo khoản ghi nhầm và giảm nợ để sổ đúng.
- **Bảng chỉ thêm dòng** (`consent_records`, `attendance_changes`) vẫn chỉ thêm dòng: policy RESTRICTIVE chỉ mở vài cột cho học sinh đã có `erased_at`. Một lý do sửa điểm danh được chép cho mọi em sửa cùng lúc, nên policy của `attendance_changes` mở theo buổi, và lý do giống hệt ở các bạn cùng lần sửa cũng thành "Đã xóa".
- **Nhật ký** ghi ai xuất, ai xóa, lúc nào và `id` của hồ sơ. Không ghi mã học sinh, vì mã có thể chứa tên mà nhật ký thì không sửa được. **Bản sao lưu** còn dữ liệu cũ cho tới khi hết hạn; khôi phục thì phải xóa lại, xem [Vận hành](van-hanh.md#sau-khi-khôi-phục).

### Lớp, lịch học và ghi danh

Đã có trong module `learning` và migration `000005_classes`. Các điểm dưới đây là đề xuất, trừ phần đã chốt ở PRD.

- **Môn và khóa** tạo ngay khi gõ tên lúc tạo lớp; khác nhau chữ hoa, chữ thường vẫn là một, khác dấu là hai. Khóa để trống thì lấy tên môn. Hai lớp đang mở không được trùng tên trong một chi nhánh.
- **Ai thấy gì:** người chỉ có `class.view_own` thấy lớp mình dạy, và trong đó chỉ thấy học sinh đang học, kể cả em đã báo nghỉ nhưng chưa tới ngày học cuối. Mọi truy vấn đi qua `visibleClasses` và `visibleStudents`. Xếp ai dạy một lớp là cho người đó xem học sinh của lớp. Ghi danh cần `student.manage`, lớp và lịch cần `class.manage`.
- **Buổi học được sinh khi có người xem lịch**, tới ngày cuối của khoảng đang xem, nên không cần tác vụ nền. `classes.generated_to` ghi đã sinh tới đâu. Phần code khác cần các buổi của một khoảng thời gian, ví dụ chốt kỳ, phải gọi `extendSessions` trước khi đếm. Buổi nào còn thiếu do hàm thuần `missingLessons` quyết định. Mọi thay đổi về lớp, lịch và ghi danh của một trung tâm lần lượt chờ một khóa chung (`lockTeaching`).
- **Đổi lịch** áp dụng từ một ngày. Buổi của lịch cũ từ ngày đó bị bỏ, trừ buổi đã dời, đã hủy, thêm lẻ hoặc đã điểm danh. Giờ học không đổi thì giữ nguyên mã buổi. Mỗi buổi đã dời, đã hủy hoặc đã điểm danh của lịch cũ thay cho một buổi của lịch mới trong cùng ngày gốc, là buổi gần giờ nhất, nên lịch mới không sinh lại buổi đó, và không sinh buổi chồng giờ với buổi khác của lớp; buổi kia được dời hoặc hủy thì buổi theo lịch hiện ra. Buổi hôm nay đã bắt đầu thì không bị bỏ. Database không cho ứng dụng xóa buổi đã hủy hoặc đã dạy.
- **Dời và hủy** chỉ làm được với buổi SCHEDULED. Hủy thì không lấy lại được, chỉ thêm buổi khác. Một lớp không có hai buổi chồng giờ khi dời hoặc thêm lẻ; trùng giờ giữa các lớp của một giáo viên chỉ được cảnh báo khi xếp dạy thay.
- **Cho nghỉ nhiều ngày** (`POST /session-cancellations`, màn hình “Cho nghỉ nhiều ngày”): chọn khoảng ngày và các lớp nghỉ, rồi hủy một lần, tối đa 1000 buổi. Web gửi mã các buổi người dùng đang thấy, nên buổi mới phát sinh không bị hủy lây; có buổi vừa được điểm danh hoặc hủy thì server trả `sessions_changed` và không hủy buổi nào. Kết quả giống hủy từng buổi: các em còn nợ buổi bù, học phí không giảm. Buổi thêm lẻ đang che một buổi theo lịch thì sau khi hủy buổi theo lịch hiện ra, và màn hình đưa vào danh sách để hủy tiếp.
- **Người dạy** gắn với lớp. Buổi có dòng trong `session_teachers` thì người dạy lấy từ đó, không thì theo lớp. Dòng được chép từ lớp khi buổi được điểm danh, hoặc ghi khi đổi người dạy riêng một buổi.
- **Dạy thay** (`PUT /sessions/{id}/teachers`, cần `class.manage`): thay người dạy của một buổi chưa hủy, kể cả buổi đã điểm danh. Người không dạy lớp đó được đánh dấu `substitute`; họ xem và điểm danh được đúng buổi này (`teachesSession`), còn trang lớp, hồ sơ, liên hệ phụ huynh và xếp học bù thì không (`teachesClass`). Bỏ dạy thay hoặc hủy buổi là mất quyền ngay. Người của lớp được chép vào buổi không có thêm quyền gì. Danh sách rỗng, hoặc đúng người của lớp, cho buổi chưa tới thì buổi theo lớp như cũ. Dời buổi, hoặc đổi lịch làm buổi đổi giờ, thì bỏ dạy thay. Đổi người dạy của lớp thì ở các buổi sắp tới có dạy thay, người mới vào chỗ người vừa rời lớp (`followClass`); buổi mà người đó đã được thay thì giữ nguyên người dạy thay. Trùng giờ chỉ cảnh báo trên màn hình, không chặn.
- **Ghi danh:** trạng thái đổi ngay khi bấm, còn ngày quyết định buổi nào được tính. Học sinh thuộc một buổi ngày `d` khi `starts_on <= d`, không trong khoảng tạm nghỉ, và ghi danh đang ACTIVE, SUSPENDED, hoặc đã COMPLETED, WITHDRAWN với `ends_on >= d`. COMPLETED hoặc WITHDRAWN mà không có `ends_on` là chưa học buổi nào.
- **Chuyển lớp** kết thúc ghi danh cũ vào ngày hôm trước và mở ghi danh mới; lớp mới cần duyệt thì ghi danh mới là PENDING. Học phí riêng của ghi danh cũ không tự chuyển theo.
- **Kết thúc lớp** không mở lại được: ghi danh thành COMPLETED, ghi danh chờ duyệt bị từ chối, các buổi sau ngày cuối bị bỏ.
- **Học sinh còn ở trong lớp** (kể cả đã báo nghỉ nhưng ngày học cuối còn ở phía trước) thì chưa chuyển sang “đã ngừng” được, phải cho nghỉ lớp trước.
- **Đồng ý của phụ huynh** chỉ hiện nhãn cảnh báo trong lớp, không chặn ghi danh. Từ chối hoặc rút đồng ý thì ngừng điểm danh mới (CON-04).
- **Nhập lớp từ Excel** (`/class-imports`, cần `class.manage`): mỗi dòng một lớp, bắt buộc tên lớp và môn. Xem trước rồi nhập như nhập học sinh, dùng chung phần đọc file (`importList`), không có bảng mới. Mỗi file tối đa 200 lớp.
  - Trùng tên với lớp đang mở thì bỏ qua. Vì vậy không cần nhớ file nào đã nhập: chọn lại đúng file cũ, ví dụ sau khi giáo viên đã nhận lời mời, chỉ tạo thêm lớp chưa có. Hai dòng cùng tên thì dòng sau là lỗi, không tự gộp lịch.
  - Ô **Lịch học** là chữ tự do như `T2, T4 18:00-19:30; T7 8h-9h30` hoặc `2-4-6 18h-19h30` (`readSchedule`). Chỗ nào không hiểu chắc chắn thì báo lỗi thay vì đoán: `T2-T6` có thể là hai buổi hoặc năm buổi nên bị từ chối. Màn hình xem trước hiện lại từng buổi đã đọc được.
  - Có lịch thì phải có ngày bắt đầu, giới hạn như ở form tạo lớp: trong vòng một năm.
  - Giáo viên tìm theo tên nhân viên đang làm, ưu tiên tên viết giống hẳn, rồi mới bỏ chữ cô, thầy ở đầu; "thầy Minh" không khớp "Cô Minh". Khác dấu chỉ khớp khi một bên gõ không dấu. Không tìm thấy hoặc có nhiều người trùng tên thì lớp vẫn được tạo, để trống người đó và báo ở phần xem trước. Giáo viên tự do thì luôn là chính họ.
- **Chưa có:** nhập ghi danh và cách tính học phí của lớp từ Excel, màn hình đặt mặc định chờ duyệt cho cả tổ chức.

### Điểm danh

Đã có trong module `learning`. Các điểm dưới đây là đề xuất, trừ CON-04 và các quy tắc ở PRD mục 6.3.

- **Ai điểm danh:** người có `attendance.mark` điểm danh mọi lớp, người chỉ có `attendance.mark_own` (giáo viên) điểm danh lớp mình dạy và buổi mình dạy thay, người có `attendance.view` (kế toán) chỉ xem. Giáo viên thấy tên, mã và trạng thái đồng ý của các em trong danh sách của buổi, kể cả em đã nghỉ lớp sau buổi đó, vì vẫn phải điểm danh bù được. Liên hệ phụ huynh thì không.
- **Danh sách của một buổi** tính theo ngày ghi danh như ở mục trên (`attendsOn`), cộng với em đã được điểm danh. Cho nghỉ lớp lùi ngày không xóa điểm danh đã có.
- **Khi nào:** từ ngày học trở đi, trước giờ học cũng được, và không giới hạn lùi bao xa. Buổi đã hủy thì không. Khóa sửa theo kỳ học phí sẽ làm cùng phần chốt kỳ (ATT-03).
- **Lưu** nhiều em một lần, được hết hoặc không lưu gì. Mỗi em gửi kèm số phiên bản đang xem; ai đó đã sửa sau bản đó thì server trả `attendance_changed` và màn hình tải lại.
- **Sửa** một trạng thái đã ghi khi buổi đã hết giờ thì phải có lý do. Mọi thay đổi vào `attendance_changes`, chỉ thêm dòng. Nhật ký chung chỉ ghi số em, không ghi lý do.
- **Trạng thái buổi:** điểm danh em đầu tiên thì buổi thành COMPLETED, không dời hay hủy được nữa, và người dạy của lớp được chép vào `session_teachers`, số phút bằng thời lượng buổi. Khi đổi người dạy của lớp, các buổi đã qua chưa điểm danh giữ người dạy cũ, nên điểm danh trễ vẫn tính đúng người. Bỏ hết điểm danh, ví dụ vì chọn nhầm buổi, thì buổi về lại SCHEDULED; buổi chưa bắt đầu mà lịch đã đổi, hoặc lớp đã kết thúc và không còn em nào học, thì chuyển thành đã hủy. Lịch sử điểm danh không xóa được, nên khi đổi lịch hoặc kết thúc lớp, buổi như vậy chuyển thành đã hủy thay vì bị bỏ.
- **Chưa điểm danh** (ATT-01) không phải là vắng. `unmarked` của một buổi đếm các em còn phải điểm danh khi buổi đã bắt đầu hoặc đã điểm danh em đầu tiên; lịch học hiện số này và phần chốt kỳ sẽ dùng lại.
- **Đồng ý:** chưa trả lời thì chỉ hiện nhãn. Phụ huynh từ chối hoặc rút thì em đó không được điểm danh mới ở bất kỳ buổi nào, kể cả buổi trước ngày từ chối, và không tính vào `unmarked`. Điểm danh đã có vẫn sửa hoặc bỏ được để số buổi đúng. Ghi đồng ý và điểm danh cùng khóa dòng học sinh, nên hai việc xảy ra cùng lúc vẫn đúng thứ tự.
- **Học bù:** em vắng, có phép hoặc không, hay có buổi bị trung tâm hủy, được xếp vào một buổi khác, kể cả buổi đã qua. Lượt xếp là một dòng `attendance_records` ở buổi bù, trạng thái NOT_MARKED, `makeup_for_session_id` trỏ tới buổi vắng, `enrollment_id` là ghi danh gốc nên số buổi tính cho lớp gốc. Index ở migration `000006_makeups`.
  - Người xếp phải điểm danh được cả hai buổi: giáo viên chỉ xếp giữa các lớp mình dạy. Bỏ lượt xếp thì chỉ cần quyền ở buổi vắng.
  - Mỗi buổi vắng có một lượt bù được tính. Vắng cả buổi bù thì xếp lượt khác được. Đang có lượt bù thì không sửa buổi vắng thành có mặt được. Lượt đã điểm danh thì phải bỏ điểm danh mới hủy được.
  - Buổi hủy vì lịch đổi hoặc lớp kết thúc (`retired`) không tính là em vắng. Vắng ở buổi bù thì xếp lại từ buổi vắng ban đầu.
  - Yêu cầu gửi kèm buổi bù đang thấy; đồng nghiệp vừa xếp khác thì server trả `attendance_changed`.
  - Phụ huynh đã từ chối hoặc rút đồng ý thì không xếp mới (CON-04).
  - Lượt chưa điểm danh tự được bỏ khi buổi bù bị hủy, khi em ghi danh vào chính lớp của buổi bù, khi hồ sơ em ngừng học, hoặc khi em nghỉ hay bảo lưu trước buổi bị hủy. Các lượt này được báo như ở mục dưới.
- **Nhắc học phí quá hạn:** danh sách của buổi có nhãn ở em đang quá hạn, tính mọi khoản của em kể cả lớp khác. Chỉ nhắc, không chặn điểm danh. `learning` hỏi `finance` qua `learning.Billing.Overdue`.
  - Quá hạn là qua ngày hạn đóng, như ở công nợ; chưa tới hạn thì không nhắc. Số dư cộng tiền chờ xác nhận đủ trả phần quá hạn thì cũng không nhắc (tiền chờ được tính vào đúng khoản mà nó sẽ trả khi xác nhận, nên tiền của phiếu khác chưa tới hạn không che nợ quá hạn), vì việc còn lại là của trung tâm, không phải của phụ huynh. Buổi đã hủy thì không hiện.
  - Hết gói buổi mà chưa phát hành gói mới thì không phải quá hạn. Việc này nằm trong danh sách việc của kế toán.
  - Người có `payment.record` thấy số tiền và đường dẫn tới trang thu tiền của em. Người khác xem được điểm danh, như giáo viên, chỉ thấy nhãn (`overdue_amount` là null).
- **Còn nợ buổi bù** (`GET /owed-makeups`, màn hình “Học sinh còn nợ buổi bù”): các buổi trong 180 ngày gần nhất mà trung tâm hủy hoặc em vắng có phép, chưa có lượt bù được tính. Ai xem được điểm danh của buổi nào thì thấy em ở buổi đó; giáo viên chỉ thấy lớp mình dạy.
  - Không tính là nợ: vắng không phép (vẫn xếp bù được từ màn hình điểm danh), gói buổi (vắng thì không trừ buổi), buổi có phép mà cách tính học phí tháng đã giảm tiền (tháng đã phát hành thì theo phiếu, không theo cách tính mới), em đã nghỉ hoặc chuyển khỏi lớp mà chưa vào lại, em đã lưu trữ. Kế toán từ chối giảm tiền cho một buổi có phép thì buổi đó lại tính là nợ. `learning` hỏi `finance` qua `learning.Billing.Settled`.
  - Lớp có buổi thêm lẻ thì mỗi buổi thêm thay cho một buổi đã hủy, cũ nhất trước, miễn buổi thêm không sớm hơn buổi hủy quá 31 ngày. Hủy chính buổi thêm lẻ thì không tính thêm nợ, giống cách đếm buổi của kỳ học phí.
  - Lượt bù tự bị bỏ mà em vẫn còn thiếu buổi đó thì dòng ở buổi bù giữ `attendance_records.dropped_makeup_for` (migration `000010_dropped_makeups`). Trang chính của nơi dạy và lịch học hiện số lượt bị bỏ; danh sách nêu lý do và luôn có em đó, kể cả vắng không phép hay học theo gói, vì phụ huynh đang chờ buổi ấy. Thông báo mất khi xếp lượt khác hoặc khi có người bấm “Đã báo phụ huynh”. Em đã nghỉ lớp nhưng vẫn giữ lượt bù thì cũng được báo. Nhân viên tự bấm bỏ lượt bù thì không có thông báo. Hệ thống không tự nhắn phụ huynh.
- **Chưa có:** điểm danh ngoại tuyến, báo có phép trước ngày học.

### Học phí và công nợ

Module `finance`, migration `000007_tuition`. Công thức ở PRD mục 6.4; các điểm dưới đây là đề xuất, trừ phần PRD ghi là đã chốt.

- **Ai làm:** mọi màn hình học phí cần `tuition.manage` (chủ, quản trị, kế toán). Lễ tân ghi danh thì hệ thống vẫn tự tạo gói buổi hoặc học phí khóa theo cách tính của lớp, nhưng lễ tân không xem được số tiền.
- **Hai module gọi nhau:** `learning` báo cho `finance` qua interface `learning.Billing` khi có ghi danh mới hoặc điểm danh thay đổi, trong cùng transaction. `finance` đọc lớp và buổi học qua các hàm ở `learning/tuition.go`, không đọc bảng của `learning`. Mọi thao tác ghi học phí giữ chung khóa `lockTeaching` với lớp và điểm danh.
- **Công thức** là hàm thuần ở `finance/formula.go` và `finance/sessions.go`. Đầu vào và kết quả được lưu trong `receivables.calculation`, nên giải thích được số tiền và tính lại được mà không dính giá mới (TUI-05).
- **Cách tính** có nhiều phiên bản theo ngày hiệu lực; không đổi được kiểu tính. Lớp hoặc em đã có khoản phải thu thì không chuyển sang kiểu khác được, phải mở lớp mới.
- **Kỳ theo tháng** của mỗi lớp bắt đầu từ `classes.tuition_day`. Màn hình gợi ý ngày của buổi đầu tiên nếu lớp mở sau ngày 7, còn lại là ngày 1. Tháng ngắn hơn thì lấy ngày cuối tháng. Phát hành tháng đầu tiên rồi thì không đổi được ngày này.
- **Số buổi của kỳ** đếm theo ngày gốc trong lịch, dời sang tháng khác không đổi. Buổi trung tâm hủy vẫn được đếm cho tới khi lớp có buổi thêm lẻ để bù, nên hủy buổi không làm ai được giảm tiền.
- **Chốt kỳ:** xem bản nháp rồi phát hành, mỗi em một phiếu gồm mọi lớp và nợ cũ đến hạn. Chạy lại chỉ thêm em còn thiếu (TUI-01). Buổi chưa điểm danh chỉ cảnh báo (ATT-01).
- **Lệch sau khi phát hành** (ATT-03): hệ thống tính lại các tháng của 12 tháng gần nhất mỗi khi mở danh sách việc, không ghi gì cho tới khi người dùng đổi hoặc giữ nguyên.
- **Gói buổi:** gói đầu tạo khi ghi danh có hiệu lực, các gói sau do người dùng bấm khi còn ít buổi (`package_low_threshold`, mặc định 2). Hạn đóng là hôm trước buổi mà gói mới bắt đầu trả. Gói quá hạn chỉ được nhắc, không tự mất buổi. Em nghỉ khi đang học vượt gói thì chỉ thu đúng số buổi vượt.
- **Nghỉ giữa khóa:** cách tính chọn trả lại hoặc bảo lưu thì em hiện trong danh sách việc; chọn không trả lại (mặc định) thì chỉ có nút ở trang học phí của em. Kế toán đổi được cách xử lý cho từng em. Chuyển sang lớp khác luôn được nhắc trả phần chưa học, vì lớp mới đã thu số buổi còn lại (`enrollments.transferred_to`, chỉ tính khi lớp mới đã nhận). Lớp kết thúc khi khóa chưa đủ buổi thì trang học phí của em có nút trả lại hoặc bảo lưu, hệ thống không nhắc vì lớp có thể chỉ thiếu một hai buổi.
- **Bảo lưu:** sổ `course_reserve_entries` giữ số buổi, chỉ thêm dòng, không giữ tiền và không có hạn. Buổi bảo lưu tự trừ khi tính học phí một lớp cùng khóa (`classes.course_id`), hoặc trừ ngay vào lớp cùng khóa mà em đang học đã bị tính đủ. Khi ghi danh lại mà lớp còn nhiều buổi hơn số bảo lưu, hệ thống không tự thu phần chênh: khoản đó nằm trong danh sách việc để kế toán xem, vì có thể ngày bắt đầu chưa đúng. Em vào lớp đã học đủ số buổi của khóa cũng chờ kế toán xem như vậy. Nghỉ lần nữa thì buổi bảo lưu coi như dùng trước, phần chưa dùng quay lại sổ. Buổi bảo lưu đi theo khóa hiện nay của lớp đã nghỉ, nên đặt lại tên khóa cho lớp thì buổi bảo lưu theo khóa mới. Lớp bỏ trống tên khóa thì khóa là tên môn, nên trung tâm có nhiều khóa cùng môn cần đặt tên khóa; giao diện ghi rõ tên khóa trước khi bảo lưu.
- **Giảm giá** đặt sau khi ghi danh không áp dụng cho gói đầu hoặc học phí khóa đã tạo lúc ghi danh; kế toán giảm khoản đó bằng điều chỉnh có lý do.
- **Giảm và trả lại tiền:** trừ vào phần còn nợ trước bằng dòng điều chỉnh, phần đã đóng thì vào số dư (`student_credit_entries`), trỏ về khoản cũ và có lý do. Không sửa thanh toán đã có.
- **Nợ cũ** (`/opening-debts`, màn hình “Nhập nợ cũ”): số tiền em còn nợ từ trước khi dùng phần mềm. Mỗi em một khoản `kind = 'OPENING'`, không gắn ghi danh, `source_key = opening:<student>` nên nhập lại cùng danh sách không ghi hai lần. Khoản này có phiếu thu ngay nên nhắc phí, QR, thu tiền, công nợ và trang phụ huynh dùng chung đường với khoản khác; phiếu tháng sau gộp vào như mọi nợ cũ đến hạn. Ghi chú nằm trong `calculation.note` và phụ huynh thấy. Sửa bằng điều chỉnh có lý do. Phụ huynh đã từ chối hoặc rút đồng ý thì không nhập được (CON-04).
- **Gói mang sang** (`/classes/{id}/opening-sessions`): số buổi em còn lại từ gói mua trước khi dùng phần mềm. Là một dòng `session_packages` có `seq` nhỏ hơn 1 nên được dùng trước mọi gói khác, và một dòng `OPENING` trong sổ buổi. Không có khoản phải thu, vì tiền đã thu ở nơi cũ; phần còn thiếu nhập ở nợ cũ. Con số là số buổi trước buổi đầu tiên điểm danh trên phần mềm: các buổi đã điểm danh được chuyển sang trừ vào gói này. Gói đầu tự tạo lúc ghi danh bị hủy nếu chưa đóng đồng nào, còn đã đóng, được miễn phí hoặc có tiền chờ xác nhận thì giữ và dùng sau. Mỗi ghi danh có một gói mang sang còn hiệu lực. Nhập nhầm thì hủy rồi nhập lại, gói tự tạo đã hủy không trở lại mà em hiện trong danh sách việc. Khi em nghỉ, phần chưa học được trả vào số dư theo giá đã nhập. Em đã nghỉ mà chưa trả lại phần chưa học thì vẫn hủy và nhập lại được, để sửa giá sai. Lớp đang có gói mang sang, kể cả đã học hết, thì không đổi được sang cách thu khác, như với gói thường.
- **Chưa có:** chuyển buổi còn lại sang lớp khác.

### Thu tiền và nhắc phí

Module `finance` (tài khoản nhận tiền, thanh toán) và `notify` (soạn tin, nhật ký nhắc), migration `000008_payments`. Các điểm dưới đây là đề xuất, trừ phần PRD ghi là đã chốt.

- **Ai làm:** `payment.record` (chủ, quản trị, kế toán, lễ tân) xem phiếu còn phải thu, soạn tin nhắc và ghi khoản chờ xác nhận. `payment.confirm` (chủ, kế toán, quản trị được ủy quyền) xác nhận, bỏ, hủy xác nhận và dùng số dư. Người ghi tự bỏ được khoản chờ của mình. Vì vậy lễ tân nay xem được số tiền còn nợ, nhưng vẫn không vào được các màn hình học phí.
- **Tài khoản nhận tiền:** mỗi tổ chức dùng một tài khoản một lúc, chỉ chủ đổi được. Tài khoản cũ được giữ lại vì thanh toán trỏ tới nó, và mã QR đã gửi vẫn chuyển vào đó. Tổ chức từng đổi tài khoản, hoặc nhận tiền trước ngày khai báo tài khoản, thì khoản chuyển tiền không ghi vào tài khoản nào, chờ sao kê xác định. Nhật ký chỉ ghi mã dòng, không ghi số tài khoản.
- **Mã VietQR** tự sinh ở `platform/vietqr` theo chuẩn EMVCo của NAPAS, gồm ngân hàng, số tài khoản, số tiền còn nợ và mã phiếu. Không gọi dịch vụ bên ngoài. Danh sách ngân hàng nằm trong code; ngân hàng đổi mã thì sửa ở đó. Cần quét thử bằng app thật trước khi dùng (PAY-01).
- **Phiếu còn phải thu:** một khoản nằm trên nhiều phiếu thì chỉ tính ở phiếu mới nhất, để không đòi hai lần. Phiếu cũ đã được thay hoặc đã đóng đủ thì trả `tuition_changed`. Khoản từng miễn phí mà sau đó tăng tiền thì tự có phiếu, trừ khi phụ huynh đã từ chối hoặc rút đồng ý (CON-04).
- **Tin nhắc** lấy số còn nợ lúc soạn (REM-01) và chỉ có tên gọi của em. Bấm sao chép, chia sẻ hoặc tải ảnh QR thì ghi “đã mở để gửi” vào `platform.reminder_logs`; hệ thống không biết tin đã gửi hay chưa.
- **Khoản chờ xác nhận** không làm giảm nợ (PAY-02). Mọi khoản tiền, kể cả từ API ngân hàng sau này, đi qua một hàm `payment.confirm`.
- **Hủy xác nhận** (PAY-07) thêm dòng đảo cho từng phân bổ, lấy lại phần dư đã vào số dư, và nếu số dư đó đã trả khoản khác thì mở lại khoản đó, mới nhất trước. Nếu khoản thu đã được giảm tiền sau khi đóng, phần giảm từng vào số dư chuyển thành dòng điều chỉnh.
- **Số dư** không tự trừ. Màn hình của em có nút dùng số dư để trả các khoản còn nợ.
- **Hoàn tiền** (migration `000013_refunds`, `payment.refund`: chủ, kế toán, quản trị được ủy quyền) chỉ lấy từ số dư, không quá số dư. Muốn hoàn phần đã trừ vào một khoản thu thì giảm khoản đó hoặc kết thúc gói, khóa trước, phần đã đóng sẽ vào số dư. Mỗi lần hoàn là một dòng `finance.refunds` và một dòng trừ trong sổ số dư; ghi nhầm thì thêm hai dòng đảo. Khoản đóng mà số dư của nó đã hoàn cho phụ huynh thì không hủy xác nhận được (`credit_refunded`) cho tới khi hủy lần hoàn tiền. Phụ huynh thấy ngày, số tiền và hình thức hoàn, không thấy lý do hay tên nhân viên.
- **Chưa có:** nhập sao kê, gửi tin tự động.

### Tài khoản phụ huynh

Module `learning` (mời, quyền xem, lịch, điểm danh) và `finance` (học phí), migration `000009_parents`. Các điểm dưới đây là đề xuất, trừ phần PRD ghi là đã chốt.

- **Tài khoản:** phụ huynh dùng tài khoản như mọi người, đăng nhập và lấy lại mật khẩu bằng email, và không thuộc trung tâm nào. Quyền xem nằm ở từng dòng `learning.guardian_links` có `access_status = 'ACTIVE'`, tức là theo từng em. Một người vừa là giáo viên vừa là phụ huynh thì dùng chung một tài khoản.
- **Mời:** người có `student.manage` (chủ, quản trị, lễ tân) tạo link dùng một lần, hạn 7 ngày, rồi tự gửi qua Zalo. Hệ thống không gửi email. Link chỉ hiện một lần; tạo link mới thì link cũ hết tác dụng.
- **Anh chị em** dùng chung một liên hệ thì chung một link, và màn hình nêu tên các em. Link không kèm em đã lưu trữ hoặc em từng bị thu hồi quyền xem; muốn mời lại thì mời từ hồ sơ em đó.
- **Nhận link:** phải đăng nhập và nhập đúng số điện thoại hoặc email trung tâm đang lưu, vì link có thể bị chuyển tiếp. Đây là so khớp, chưa phải gửi mã xác minh. Mỗi tài khoản và mỗi link được thử 10 lần một giờ. Người mở link chỉ biết tên trung tâm, chưa thấy gì về học sinh.
- **Thu hồi** chỉ áp dụng cho em đang mở, và cho cả tài khoản: nếu tài khoản đó đã nhận link của nhiều liên hệ của em thì mất hết. Hủy một link đang chờ là thao tác riêng, hủy cho mọi em trên link đó; nếu vừa có người nhận thì báo `invitation_accepted` để nhân viên thu hồi ở từng em. Lưu trữ một em thì em đó rời khỏi link đang chờ. Khi hủy link, em từng bị thu hồi trở lại trạng thái đã thu hồi (`access_revoked_at`). Xóa liên hệ thì mất luôn quyền xem. Sửa tên hay số điện thoại không làm mất quyền xem, màn hình có báo trước. Mỗi yêu cầu của phụ huynh gọi `learning.AuthorizeGuardian` trước tiên, nên thu hồi có hiệu lực ngay (PAR-04). Người không có quyền nhận `not_found`, không biết em đó có tồn tại hay không.
- **Phụ huynh xem được:** lịch, buổi nghỉ, điểm danh, học bù; phiếu còn phải đóng kèm mã QR, số dư, khoản chờ xác nhận, số buổi còn lại của gói và các lần đóng tiền. Kiểu dữ liệu trả về được khai báo riêng, không dùng lại kiểu của nhân viên.
- **Phụ huynh không thấy:** lý do nghỉ hay điều chỉnh, tên nhân viên và giáo viên, nhật ký nhắc phí, trạng thái đồng ý, học sinh khác, và khoản ghi nhầm đã bỏ.
- **Em đã lưu trữ** vẫn xem được cho tới khi trung tâm thu hồi. Trung tâm bị tạm khóa thì phụ huynh cũng không xem được.
- **Giới hạn đã biết:** nhân viên có quyền mời và biết liên hệ thì có thể tự nhận link. Nhật ký ghi ai mời, ai nhận; hồ sơ hiện tên tài khoản đang xem.
- **Chưa có:** phụ huynh tự xin liên kết, xem lại phiếu đã đóng đủ, đồng ý ngay trong tài khoản, gửi lời mời tự động, xem số buổi bảo lưu.

### Tiền và số buổi

- Tiền là số nguyên VND.
- Sổ buổi, sổ số dư, phân bổ, điều chỉnh và nhật ký chỉ được thêm dòng. Tài khoản database của ứng dụng không có quyền sửa hay xóa các bảng này.
- Mỗi khoản phải thu có khóa nguồn duy nhất, ví dụ ghi danh cộng tháng. Chốt kỳ hai lần thì database từ chối khoản thứ hai.
- Số đã đóng được lưu sẵn trên khoản phải thu để đọc nhanh. Một view đối chiếu so số này với các sổ; view có dòng nào là có lỗi và phải cảnh báo.
- Buổi học vượt gói ghi vào sổ mà không gắn gói. Khi mua gói mới, hai dòng bù trừ chuyển phần nợ sang gói đó.

Khi xác nhận tiền, mọi bước dưới đây nằm trong một transaction:

1. Khóa học sinh, rồi khóa các khoản còn nợ theo thứ tự cố định.
2. Tạo thanh toán, hoặc lấy khoản đang chờ, rồi chuyển sang CONFIRMED.
3. Phân bổ vào các khoản mà phiếu đang đòi, rồi khoản khác trên phiếu đó, rồi các khoản nợ khác; trong mỗi nhóm, khoản đến hạn sớm nhất trước. Phần dư vào số dư của học sinh.
4. Cập nhật số đã đóng và trạng thái, rồi ghi nhật ký.

### Chỗ để mở rộng

- **API ngân hàng:** thêm một adapter ghi vào `bank_transactions` với nguồn API. Mã trên phiếu là duy nhất toàn hệ thống. Phần công nợ không phải sửa.
- **Chuỗi trung tâm:** lớp, buổi học, khoản phải thu và thanh toán đã có `branch_id`. MVP ghi chi nhánh mặc định.
- **Tính lương:** `session_teachers` lưu vai trò và số phút dạy.
- **Dữ liệu lớn:** khóa chính bắt đầu bằng `organization_id`, nên có thể chia bảng hoặc chuyển một tổ chức lớn sang database riêng.

Bảng chi phí và đồng bộ ngoại tuyến sẽ thêm sau bản dùng thử. Gói dịch vụ có thiết kế riêng ở [Gói dịch vụ](goi-dich-vu.md).

## 4. Hạ tầng, sao lưu và bảo mật

Cách cài, cập nhật, theo dõi và khôi phục nằm ở [Triển khai, sao lưu và khôi phục](van-hanh.md), kèm bảng giá các nhà cung cấp. Đề xuất hiện tại, chờ Akagi chọn: máy chủ ở Bizfly Cloud và kho sao lưu ở GreenNode, khoảng 490.000đ mỗi tháng, chưa tính VAT, tên miền và email.

Trước khi ký, cần nhà cung cấp xác nhận bằng văn bản nơi đặt dữ liệu và bản sao.

### Sao lưu

Mục tiêu theo PRD là mất tối đa 5 phút dữ liệu và chạy lại trong 4 giờ.

- pgBackRest đẩy nhật ký thay đổi của PostgreSQL sang kho thứ hai, chậm nhất mỗi phút, và sao lưu đầy đủ mỗi tuần, phần thay đổi mỗi ngày.
- Bản sao được mã hóa trước khi rời VM. Khóa giải mã cất ngoài cả hai nhà cung cấp, ít nhất hai người giữ.
- Tài khoản cloud của kho sao lưu tách khỏi tài khoản của VM.
- Kho bật khóa xóa, nên người chiếm được VM cũng không xóa hẳn được bản sao lưu.
- Diễn tập khôi phục lên VM trống ở tuần 4, có đo thời gian. Sau đó máy chủ tự diễn tập mỗi tháng.
- Cứ 5 phút kiểm tra một lần nhật ký mới có tới kho không, không tới thì cảnh báo.

pgBackRest từng có giai đoạn không chắc được duy trì, sau đó [được cộng đồng hỗ trợ trở lại](https://www.percona.com/blog/keeping-pgbackrest-open-healthy-and-community-driven/). Dự án vẫn ra bản mới, [gần nhất là 2.60.2 ngày 21/12/2026](https://github.com/pgbackrest/pgbackrest).

[Thông báo phát hành](https://www.postgresql.org/about/news/pgbackrest-2600-3416/) ghi hỗ trợ PostgreSQL 19 RC1 từ bản 2.59.2. Đã thử sao lưu và khôi phục bằng pgBackRest 2.60.2 với PostgreSQL 19.0; `make test-deploy` lặp lại việc này trong CI.

Một VM vẫn là một điểm hỏng: VM chết thì dịch vụ ngừng cho đến khi khôi phục xong. Mức này chấp nhận được cho bạn bè dùng thử, chưa đủ cho mục tiêu 99,9% khi ra mắt rộng.

### Bảo mật

- PostgreSQL không mở ra internet. SSH chỉ dùng khóa, giới hạn địa chỉ IP.
- Mật khẩu băm bằng argon2id. Token phiên và link mời chỉ lưu dạng băm.
- Log và báo lỗi không chứa tên, số điện thoại hay số tài khoản.
- AI agent chỉ làm việc với dữ liệu giả, không có quyền vào VM thật hay bản sao lưu.
- Email, theo dõi lỗi và CDN cũng có thể đưa dữ liệu ra nước ngoài. Bản dùng thử tự đặt phần theo dõi lỗi, chưa dùng CDN. Email gửi qua Mailjet, lưu ở Đức và Bỉ; cần hỏi luật sư về chuyển dữ liệu ra nước ngoài trước khi gửi cho người dùng thật.

## 5. Kế hoạch 4 tuần

Cả 3 người đều làm được backend, frontend, cloud và marketing, nên mỗi người giữ trọn một mảng từ database đến giao diện. Tên A, B, C dưới đây do nhóm tự gán.

| Tuần | A: Tiền | B: Nền tảng và dữ liệu | C: Lớp học và người dùng thử |
| --- | --- | --- | --- |
| 1 (24/12–31/12) | Hỏi cách tính của trung tâm thật, viết bộ ca mẫu học phí. Hàm tính theo tháng, gói buổi, khóa | Repo, CI, VM, triển khai tự động. Đăng nhập, phân quyền, cô lập tổ chức. Bật sao lưu | Khung giao diện điện thoại. Học sinh, đồng ý của phụ huynh, lớp, ghi danh, lịch lặp |
| 2 (01/01–07/01) | Chính sách học phí, gói và sổ buổi, khoản phải thu, chốt kỳ và ca lệch | Nhập Excel có xem trước. Nhật ký, chống gửi trùng, mời nhân viên | Điểm danh, sửa điểm danh, dời và hủy buổi, học bù. Tuyển người dùng thử |
| 3 (08/01–14/01) | Phiếu, xác nhận tay, phân bổ, số dư, hoàn tiền, hủy xác nhận | VietQR và thử trên app ngân hàng. Báo cáo còn nợ. Kiểm thử phân quyền toàn hệ thống | Màn hình chốt kỳ và công nợ. Tin nhắc phí. Cho 1–2 người bấm thử bằng dữ liệu giả |
| 4 (15/01–23/01) | Chạy song song với Excel, đối chiếu từng đồng. Sửa lỗi tiền | Tài khoản phụ huynh: mời, xác minh, thu hồi. Diễn tập khôi phục | Màn hình phụ huynh. Hướng dẫn dùng, nhập dữ liệu giúp người thử, kênh nhận lỗi |

Phân quyền nội bộ thuộc mảng B: bảng và lệnh tạo quản trị đầu tiên ở tuần 1, trang quản trị tối giản ở tuần 4. Trang này chỉ gồm nhân viên, nhóm, danh sách trung tâm và phiên hỗ trợ. Nếu trễ, làm trang này sau 24/01; trong lúc đó không ai của VietClass mở dữ liệu trung tâm.

### Điều kiện qua mỗi tuần

- [ ] **31/12:** tạo được tổ chức, học sinh, lớp và lịch trên VM thật. Kiểm thử cô lập tổ chức đạt.
- [ ] **07/01:** điểm danh một tháng giả rồi chốt kỳ, cả ba kiểu học phí đúng bộ ca mẫu.
- [ ] **14/01:** đi trọn vòng từ điểm danh đến hết nợ trên điện thoại.
- [ ] **20/01:** khóa tính năng, chỉ sửa lỗi.
- [ ] **23/01:** mọi tiêu chí mức T trong PRD mục 10 đạt, khôi phục xong trong 4 giờ.

Nếu trễ ở mốc 14/01, cắt theo thứ tự: gợi ý dùng số dư, rồi màn hình tự nhập Excel (nhóm nhập giúp). Nếu vẫn trễ, dời tài khoản phụ huynh, và việc này cần Akagi quyết định.

### Làm việc với AI agent

1. Người giữ mảng viết OpenAPI, migration và ca kiểm thử trước. Agent viết code theo đó.
2. Mỗi agent làm trên một nhánh riêng, trong một module, với pull request nhỏ.
3. Chỉ B gộp migration, để tránh hai agent cùng đổi schema.
4. CI chạy kiểm thử trên PostgreSQL thật, ranh giới module và cô lập tổ chức. Đỏ thì không gộp.
5. Thay đổi ở tiền, phân quyền và migration phải có một người khác đọc và duyệt: A và B duyệt chéo cho nhau.
6. Agent không được sửa bộ ca mẫu học phí. Chỉ A đổi, sau khi có lý do nghiệp vụ.

Số agent chạy cùng lúc nên theo tốc độ đọc và duyệt của 3 người, không theo số việc còn lại.

### Cấu trúc repo

Một repo chung để đổi API, backend và web trong cùng một pull request.

```
api/openapi.yaml        hợp đồng API
api/ops.yaml            hợp đồng API của trang quản trị nội bộ
backend/cmd/server      một file chạy, bật API, worker hoặc cả hai
backend/internal/       identity, learning, finance, bankfeed, notify, ops, subscription, platform
backend/migrations/     file SQL cho golang-migrate
backend/testdata/       bộ ca mẫu học phí
web/                    React với Vite
landing/                Astro, thêm trước đợt marketing rộng
mobile/                 Flutter, thêm sau bản dùng thử
deploy/                 Docker Compose, Caddy, sao lưu
docs/                   tài liệu thiết kế, quyết định kỹ thuật, hướng dẫn khôi phục
AGENTS.md               quy tắc cho AI agent
```

## 6. Lộ trình tách service và rủi ro

Tách khi có dấu hiệu cụ thể, không tách theo lịch.

| Bước | Khi nào làm | Việc cần làm |
| --- | --- | --- |
| 1. Tách database sang máy riêng | Trước khi có khách trả tiền | Thêm một bản sao dự phòng, chạy hai bản ứng dụng |
| 2. Tách worker khỏi API | Chốt kỳ hoặc nhập file làm chậm API | Chạy cùng file đó ở chế độ worker, không đổi code |
| 3. Tách nhận giao dịch ngân hàng và thông báo | Khi nối API ngân hàng hoặc gửi Zalo tự động | Hai phần này ít phụ thuộc nhất và cần chạy độc lập khi bên ngoài lỗi |
| 4. Lên Kubernetes | Có nhiều service, hoặc cần tự tăng giảm máy | Container đã có sẵn; database vẫn để ngoài cụm |
| 5. Tách tài khoản và lớp học | Nhiều nhóm phát triển cản nhau khi phát hành | Thay khóa ngoại giữa các schema bằng sự kiện và đối chiếu |
| 6. Tách tài chính | Sau cùng, và chỉ khi thật cần | Giữ học phí và thu tiền chung một service, để vẫn xác nhận tiền trong một transaction |

### Rủi ro

| Rủi ro | Cách giảm |
| --- | --- |
| Công thức học phí khác cách trung tâm thật đang tính | A hỏi ít nhất 2 trung tâm ở tuần 1, trước khi viết phần chốt kỳ |
| Code do agent viết nhiều hơn sức duyệt | Ưu tiên duyệt tiền và phân quyền, giới hạn số pull request mở |
| Tết Dương lịch và việc riêng làm hụt ngày công | Mốc 14/01 là lúc quyết định cắt phạm vi |
| Luật sư chưa trả lời kịp 24/01 | Bạn bè dùng thử bằng dữ liệu giả, dời dữ liệu thật |
| VM hỏng trong lúc dùng thử | Khôi phục từ kho thứ hai theo hướng dẫn đã diễn tập |

### Còn cần chốt

- [ ] Ai giữ mảng A, B, C?
- [ ] Nhà cung cấp VM và kho sao lưu nào, và ai đứng tên hợp đồng khi chưa có pháp nhân?
- [x] Dịch vụ email: Mailjet, như VietGara (2026-12-24). Còn cần tên miền gửi, khóa API và ý kiến luật sư.
- [ ] Tên sản phẩm.
