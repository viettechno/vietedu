---
title: Triển khai, sao lưu và khôi phục
sidebar:
  label: Vận hành máy chủ
---

# Triển khai, sao lưu và khôi phục

Hệ thống chạy trên một máy chủ ở Việt Nam bằng Docker Compose. Bản sao lưu được mã hóa rồi gửi sang kho lưu trữ của nhà cung cấp thứ hai, cũng ở Việt Nam. Mọi lệnh dưới đây chạy trên máy chủ, trong thư mục `deploy/` của repo.

**Khi có sự cố, mở thẳng [mục Khôi phục](#khôi-phục).**

## Cần chuẩn bị

| Việc | Chi tiết |
| --- | --- |
| Máy chủ | Ubuntu 24.04, 4 vCPU, 8 GB RAM, ổ SSD từ 60 GB, một địa chỉ IPv4, cổng 80 và 443 mở |
| Kho sao lưu | Kho chuẩn S3 ở **nhà cung cấp khác** với máy chủ, có versioning và Object Lock |
| Tên miền | Ứng dụng: `app-edu.viettechno.com`. Trang quản trị nội bộ: `admin-edu.viettechno.com`. Mỗi tên một bản ghi A trỏ về IP máy chủ. Nếu DNS ở Cloudflare thì chọn **DNS only**: bật proxy sẽ đưa dữ liệu qua máy chủ nước ngoài và làm sai giới hạn số lần thử theo IP |
| Email | Tên miền gửi `mail-edu.viettechno.com` đã xác minh trong Mailjet và cặp khóa riêng, xem README |
| Cảnh báo | Một địa chỉ nhận tín hiệu kiểu Healthchecks, báo về email hoặc Telegram của nhóm |
| Nơi cất khóa | Kho mật khẩu của nhóm, ít nhất hai người mở được, nằm ngoài cả hai nhà cung cấp |

### Nhà cung cấp và giá

Giá niêm yết trên trang của từng hãng, xem ngày 24/12/2026, mỗi tháng, chưa VAT. Cần hỏi lại trước khi mua.

| Máy chủ 4 vCPU, 8 GB RAM | Ổ đĩa | Giá | Ghi chú |
| --- | --- | --- | --- |
| [Bizfly Cloud VPS, gói 8](https://bizflycloud.vn/cloud-vps) | 60 GB SSD | 460.000đ | Đề xuất. Lưu lượng không giới hạn, 100 Mbps |
| [CloudFly](https://dexuat.com/danh-gia-cloudfly) | 120 GB | 760.000đ | Theo một bài đánh giá ngày 01/09/2026 |
| [Vietnix VPS NVMe 4](https://vietnix.vn/vps/) | 50 GB NVMe | 800.000đ | Bản trang lưu tháng 10/2026. Ổ hơi nhỏ |
| [GreenNode (VNG Cloud) 4×8 AMD](https://greennode.ai/pricing) | Trang giá không ghi | 953.568đ | Cần hỏi giá ổ đĩa và IP |
| [Viettel IDC](https://www.whtop.com/plans/viettelidc.com.vn/147281) | 80 GB SSD | 1.200.000đ | Trang so sánh giá, ghi nhận 20/04/2026 |

| Kho sao lưu | Giá mỗi GB | Tối thiểu | Khóa xóa (Object Lock) |
| --- | --- | --- | --- |
| [GreenNode vStorage, Gold](https://greennode.ai/pricing) | 1.000đ | 30 GB, tức 30.000đ | [Có tài liệu, chế độ Compliance](https://docs.greennode.ai/vstorage/object-storage/object-storage-han02/features-of-object-storage/working-with-bucket/working-with-buckets-via-vstorage-portal/object-lock). Đề xuất |
| [Bizfly Simple Storage](https://bizflycloud.vn/s3-simple-storage/pricing) | 864đ | 50.000đ | [Có ghi trên trang sản phẩm](https://bizflycloud.vn/s3-simple-storage), chưa thấy hướng dẫn |
| [Vietnix](https://vietnix.vn/s3-object-storage/) | 800đ đến 1.000đ | 50.000đ | Không thấy nhắc tới |
| [CloudFly](https://cloudfly.vn/en/object-storage) | 230đ | Không ghi | Không thấy nhắc tới, có versioning |

**Đề xuất:** máy chủ ở Bizfly Cloud và kho sao lưu ở GreenNode, khoảng 490.000đ mỗi tháng chưa VAT. Đổi máy chủ về sau chỉ là một lần khôi phục, nên không bị buộc vào lựa chọn này.

Hỏi cả hai hãng trước khi ký: dữ liệu và bản sao nằm ở thành phố nào, ổ đĩa có mã hóa không, cá nhân chưa có công ty có đứng tên hợp đồng được không.

## Cài lần đầu

1. **Tạo kho sao lưu.** Bật Object Lock ngay khi tạo bucket vì sau đó không bật được. Đặt thời gian giữ mặc định 30 ngày, chế độ Compliance, và quy tắc tự xóa phiên bản cũ sau 35 ngày. Tạo một khóa S3 chỉ dùng được bucket này. Tài khoản của kho phải khác tài khoản của máy chủ.
2. **Chuẩn bị máy.** Đăng nhập bằng một tài khoản thường có quyền `sudo` và khóa SSH. Tạo deploy key chỉ đọc cho repo (GitHub → Settings → Deploy keys), rồi:

   ```sh
   git clone git@github.com:viettechno/vietedu.git && cd vietedu
   git checkout v1.0.0                 # phiên bản muốn chạy
   sudo deploy/scripts/setup-vm.sh     # thêm SSH_ALLOW_FROM=<IP> trước deploy/… nếu nhóm có IP cố định
   ```

   Script cài Docker, tường lửa, tự vá bảo mật, tắt đăng nhập SSH bằng mật khẩu và hẹn giờ sao lưu. Mở một cửa sổ SSH mới để thử trước khi đóng cửa sổ cũ.
3. **Đăng nhập kho image.** `docker login ghcr.io` bằng token GitHub chỉ có quyền `read:packages`.
4. **Điền cấu hình.** `cd deploy && make init`, rồi điền các chỗ `<điền>` trong `.env`.
5. **Cất `.env`** vào kho mật khẩu của nhóm. Mất `BACKUP_CIPHER_PASS` là mất mọi bản sao lưu, không ai lấy lại được. Mất `STAFF_TOTP_KEY` thì mọi nhân viên phải thiết lập lại mã hai lớp.
6. **Chạy.** `make deploy`, rồi `make health` phải báo `✓ Ổn`. Chứng chỉ HTTPS được cấp trong khoảng một phút đầu, khi tên miền đã trỏ đúng.
7. **Tạo quản trị viên đầu tiên** của trang quản trị nội bộ: `make create-admin EMAIL=… NAME='…'`, rồi mở link được in ra để đặt mật khẩu và mã hai lớp. Link dùng một lần trong 3 ngày, chỉ gửi cho đúng người đó.
8. **Diễn tập ngay.** `make restore-drill`, trước khi nhập dữ liệu thật.

## Cập nhật phiên bản

1. Tạo tag `v1.2.3` trên `master`. Workflow **Publish images** build và đẩy ba image. Khi GitHub Actions không chạy được, dùng `make image-push TAG=v1.2.3` từ máy của một thành viên.
2. Trên máy chủ: `git fetch --tags && git checkout v1.2.3 && cd deploy && make deploy`.

Lệnh này sao lưu trước, chạy migration, rồi thay ứng dụng. Trang web gián đoạn vài giây. Nếu `.env.example` có cài đặt mới, lệnh dừng và nói tên cài đặt còn thiếu.

**Quay lại bản cũ:** `git checkout v1.2.2 && make deploy`. Database giữ nguyên ở phiên bản mới, nên migration phải luôn chạy được với bản ứng dụng ngay trước đó. Khi bản mới làm hỏng dữ liệu, checkout bản cũ **trước**, rồi mới `make restore TIME=…` về lúc trước khi cập nhật; nếu không, migration hỏng sẽ chạy lại.

## Sao lưu

| Phần | Cách làm |
| --- | --- |
| Mất tối đa | Khoảng 1 phút dữ liệu: PostgreSQL gửi nhật ký thay đổi ít nhất mỗi phút khi có ghi |
| Lịch | 2 giờ sáng mỗi ngày; Chủ nhật bản đầy đủ, ngày khác phần thay đổi |
| Giữ | Quay về được bất kỳ lúc nào trong 28 ngày gần nhất |
| Mã hóa | AES-256 trên máy chủ trước khi gửi, nhà cung cấp kho không đọc được |
| Chống xóa | Object Lock: người chiếm được máy chủ cũng không xóa hẳn được bản cũ trong thời gian giữ |
| Không nằm trong bản sao lưu | `.env` (nhóm tự cất) và chứng chỉ HTTPS (tự xin lại) |

Dữ liệu cá nhân đã xóa khỏi ứng dụng vẫn còn trong bản sao lưu cho tới khi bản đó hết hạn, khoảng 5 đến 10 tuần tính cả thời gian khóa. Cần nói điều này khi hỏi luật sư.

`make backup` sao lưu ngay, `make backup-info` xem các bản đang có.

## Theo dõi

Mỗi 5 phút, máy chủ tự kiểm tra trang web, trang quản trị nội bộ, database, đường gửi sao lưu, tuổi bản sao lưu, dung lượng đĩa và kết quả lần diễn tập gần nhất. Ổn thì gửi tín hiệu tới `HEARTBEAT_URL`, có lỗi thì gửi tên lỗi, không kèm dữ liệu của trung tâm. Đặt dịch vụ nhận tín hiệu báo động khi quá 10 phút không thấy gì: đó là cách biết máy chủ đã chết.

| Lỗi | Việc cần làm |
| --- | --- |
| Trang web hoặc database không trả lời | `make ps`, `make logs SERVICE=backend`, rồi `make deploy` |
| Trang quản trị nội bộ không trả lời | `make logs SERVICE=ops`. Các trung tâm không bị ảnh hưởng |
| Nhật ký không tới được kho sao lưu | Kiểm tra kho và khóa S3. Trang web vẫn chạy. Khi hàng chờ vượt 10 GB, hệ thống bỏ bớt nhật ký để không đầy đĩa: sửa xong phải chạy `make backup TYPE=full` |
| 26 giờ chưa có bản sao lưu mới | `journalctl -u vietedu-backup`, rồi `make backup TYPE=full` |
| Đĩa đã dùng trên 85% | `docker image prune -a`, rồi xem dữ liệu cũ còn giữ sau lần khôi phục |
| Lần diễn tập khôi phục gần nhất bị lỗi | `make restore-drill` và đọc lỗi: bản sao lưu có thể không dùng được. Đạt thì cảnh báo tự hết |

## Khôi phục

Trước tiên ghi lại giờ xảy ra sự cố. `make restore` kiểm tra kho trước, hỏi xác nhận, đổi tên dữ liệu cũ thay vì xóa, rồi tự chạy lại hệ thống.

### Xóa nhầm hoặc dữ liệu hỏng

```sh
make restore TIME='2027-01-20 14:05:00+07'
```

Chọn ngay trước lúc xảy ra lỗi. **Mọi trung tâm** cùng quay về lúc đó và mất những gì ghi sau đó. Nếu chỉ một trung tâm bị ảnh hưởng thì nên sửa bằng tay trong ứng dụng.

### Mất máy chủ

1. Chắc chắn máy cũ đã tắt hẳn. Hai máy cùng ghi vào một kho sẽ làm hỏng kho.
2. Tạo máy mới, làm bước 2 và 3 của mục [Cài lần đầu](#cài-lần-đầu), checkout đúng phiên bản đang chạy trước sự cố.
3. Chép `.env` đã cất vào `deploy/`. Không chạy `make init`.
4. `make restore`, trỏ tên miền về IP mới, rồi `make health`.

### Máy chủ bị chiếm và kho bị xóa

Dùng máy mới như trên, đổi khóa S3, rồi đọc kho như lúc chưa bị phá:

```sh
make restore REPO_TIME='2027-01-20 14:05:00+07'
```

Hệ thống sao lưu tiếp vào một thư mục mới và để nguyên chỗ cũ, nên phải cất lại `.env`. Sau đó đổi các mật khẩu và khóa còn lại trong `.env` rồi `make deploy`. Đừng đổi `STAFF_TOTP_KEY` nếu chưa sẵn sàng để mọi nhân viên thiết lập lại mã hai lớp. Riêng `BACKUP_CIPHER_PASS` chỉ đổi cùng lúc với một `BACKUP_S3_PATH` mới, vì khóa mới không mở được bản sao lưu cũ; vẫn phải cất khóa cũ.

### Sau khi khôi phục

- Đăng nhập, mở một trung tâm và đối chiếu khoản thu gần nhất.
- Hồ sơ học sinh mà trung tâm đã xóa sau thời điểm khôi phục sẽ trở lại. Nếu còn đọc được dữ liệu cũ, lấy danh sách từ nhật ký (`platform.audit_logs`, `action` là `student.anonymize` hoặc `student.delete`) rồi nhờ chủ các trung tâm đó xóa lại. Không còn thì báo mọi trung tâm kiểm tra các yêu cầu xóa trong khoảng thời gian bị mất.
- Dữ liệu cũ nằm trong volume `pgdata`, thư mục `docker.before-…`. Xóa sau khi chắc chắn không cần, vì nó chứa dữ liệu cá nhân.

## Diễn tập

`make restore-drill` khôi phục bản mới nhất vào một bản sao riêng, chạy backend trên đó, in số trung tâm và học sinh, rồi xóa. Máy chủ tự chạy vào ngày 2 hằng tháng. Mỗi quý, nhóm nên thử thêm một lần dựng trên máy trống và ghi vào bảng này.

| Ngày | Tình huống | Dữ liệu | Kết quả |
| --- | --- | --- | --- |
| 25/12/2026 | Kho S3 giả trên máy thử: quay về trước lúc xóa nhầm, mất trắng máy chủ, kho bị xóa | Gần như trống | Đạt. Mất máy: 26 giây từ lúc chạy `make restore`, chưa tính thời gian tạo máy |

Chưa thử với nhà cung cấp thật và dữ liệu lớn. `make test-deploy` chạy lại toàn bộ các tình huống trên và cũng chạy trong CI.
