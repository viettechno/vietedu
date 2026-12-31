import { productName } from '../product'
import { ApiError, type ErrorCode } from './client'

// A Record, so that a code added to openapi.yaml does not compile until it has a sentence here.
const messages: Record<ErrorCode, string> = {
  invalid_request: 'Thông tin chưa hợp lệ. Kiểm tra lại giúp mình nhé.',
  invalid_email: 'Email chưa đúng, ví dụ đúng: ten@gmail.com.',
  weak_password: 'Mật khẩu cần ít nhất 8 ký tự, không quá dễ đoán và khác email.',
  required: 'Bạn chưa điền mục này.',
  too_long: 'Nội dung quá dài.',
  unauthenticated: 'Phiên đăng nhập đã hết. Hãy đăng nhập lại.',
  wrong_credentials: 'Email hoặc mật khẩu chưa đúng.',
  forbidden: 'Bạn không có quyền làm việc này.',
  organization_suspended: `Nơi này đang bị tạm khóa. Hãy liên hệ ${productName}.`,
  not_found: 'Không tìm thấy, hoặc bạn không còn quyền xem.',
  link_invalid: 'Link đã hết hạn hoặc đã được dùng.',
  email_taken: 'Email này đã có tài khoản. Hãy đăng nhập.',
  already_member: 'Người này đang làm việc ở đây rồi.',
  login_required: 'Email này đã có tài khoản. Hãy đăng nhập để nhận lời mời.',
  wrong_account: 'Link này dành cho tài khoản khác. Hãy đăng xuất rồi đăng nhập đúng tài khoản.',
  conflict: 'Không đổi được ở trạng thái hiện tại.',
  too_many_attempts: 'Bạn đã thử quá nhiều lần. Đợi một lúc rồi thử lại.',
  email_unavailable: `Hệ thống chưa gửi được email. Hãy liên hệ ${productName} để được giúp.`,
  invalid_phone: 'Số điện thoại chưa đúng, ví dụ đúng: 0912345678.',
  invalid_date: 'Ngày chưa đúng, hoặc nằm ngoài khoảng cho phép.',
  invalid_choice: 'Chỉ nhận các lựa chọn có trong file mẫu.',
  contact_required: 'Cần số điện thoại hoặc email của phụ huynh.',
  code_taken: 'Mã này đã có học sinh khác dùng.',
  possible_duplicate: 'Có thể em này đã có hồ sơ: trùng tên, và trùng ngày sinh hoặc liên hệ phụ huynh.',
  consent_needs_parent: 'Chỉ cha, mẹ hoặc người giám hộ mới đồng ý thay cho học sinh được.',
  consent_out_of_order: 'Ngày này trước câu trả lời gần nhất của phụ huynh.',
  last_guardian: 'Học sinh cần ít nhất một liên hệ. Hãy thêm liên hệ mới trước khi bỏ liên hệ này.',
  guardian_has_consent: 'Không bỏ được, vì người này đã có câu trả lời về việc dùng dữ liệu.',
  file_too_large: 'File quá lớn, tối đa 2 MB.',
  unreadable_file: 'Không đọc được file. Hãy lưu lại thành file Excel .xlsx, không đặt mật khẩu.',
  missing_columns: 'File thiếu cột bắt buộc.',
  too_many_rows: 'File có quá nhiều dòng, tối đa 1000 học sinh hoặc 200 lớp. Hãy chia thành nhiều file.',
  several_sheets: 'File có nhiều sheet danh sách. Hãy tách mỗi danh sách thành một file.',
  repeated_column: 'File có hai cột cùng nội dung. Hãy giữ lại một cột, hoặc đổi tên cột kia.',
  already_imported: 'Đúng file này đã được nhập rồi.',
  nothing_to_import: 'Không còn dòng nào để nhập từ file này.',
  invalid_schedule: 'Chưa đọc được. Ghi thứ rồi giờ bắt đầu và kết thúc, ví dụ: T2, T4 18:00-19:30; T7 8:00-9:30.',
  repeated_class: 'Trùng tên với lớp ở dòng trên. Mỗi lớp ghi một dòng, gộp mọi buổi vào ô Lịch học.',
  class_name_taken: 'Đang có lớp khác dùng tên này.',
  class_ended: 'Lớp này đã kết thúc.',
  overlapping_slots: 'Có hai buổi trong tuần trùng giờ nhau.',
  session_overlap: 'Lớp đã có buổi khác vào giờ này.',
  sessions_changed: 'Lịch học vừa có thay đổi và đã được tải lại. Kiểm tra lại rồi hủy nhé.',
  already_enrolled: 'Có em đang ở trong lớp này rồi. Tải lại trang để xem danh sách mới.',
  student_archived: 'Có em đã ngừng học. Hãy cho em học lại ở hồ sơ trước.',
  still_enrolled: 'Em còn đang ở trong lớp. Hãy cho em nghỉ các lớp đó trước.',
  date_out_of_order: 'Ngày này trước lần thay đổi gần nhất của em ở lớp.',
  session_not_today: 'Chưa tới ngày học nên chưa điểm danh được.',
  attendance_changed: 'Danh sách vừa có thay đổi và đã được tải lại. Kiểm tra lại rồi lưu nhé.',
  consent_refused: 'Có em mà phụ huynh không cho dùng dữ liệu nên không làm được việc này. Danh sách đã được tải lại.',
  policy_name_taken: 'Đã có cách tính khác dùng tên này.',
  policy_in_use:
    'Đã phát hành học phí theo cách cũ nên không đổi được. Hãy mở lớp mới với cách tính mới rồi chuyển các em sang.',
  invalid_amount: 'Số tiền chưa đúng, hoặc nằm ngoài khoảng cho phép.',
  installments_mismatch: 'Các đợt đóng phải theo thứ tự ngày và cộng lại đúng bằng phí cả khóa.',
  credit_refunded: 'Một phần tiền này đã hoàn cho phụ huynh. Nếu lần hoàn tiền đó ghi nhầm thì hủy nó trước.',
  tuition_changed: 'Số liệu vừa có thay đổi và đã được tải lại. Kiểm tra lại rồi làm tiếp nhé.',
  invalid_account_number: 'Số tài khoản gồm 4 đến 19 chữ số hoặc chữ cái không dấu.',
  not_missed: 'Có em không còn vắng buổi gốc nên không cần học bù. Xem lại điểm danh của buổi đó nhé.',
  already_made_up: 'Buổi vắng này đã có một lượt học bù khác được tính. Xem lại các lượt học bù của em nhé.',
  has_makeup: 'Có em đang được xếp học bù cho buổi này. Bỏ lượt học bù trước rồi mới sửa thành có mặt.',
  already_in_session: 'Em đã có trong danh sách của buổi đó. Chọn buổi khác nhé.',
  contact_mismatch: 'Không khớp với liên hệ trung tâm đang lưu. Thử số điện thoại hoặc email khác, hoặc hỏi trung tâm.',
  invitation_accepted: 'Đã có người nhận link này. Nếu gửi nhầm người, hãy thu hồi quyền xem ở hồ sơ từng em.',
  student_erased: 'Hồ sơ này đã được xóa thông tin nên không làm được việc này.',
  erasure_blocked: 'Còn việc phải xong trước khi xóa. Danh sách đã được tải lại.',
  wrong_code: 'Chưa đúng mã của em này.',
  student_limit_reached: 'Đã đủ số học sinh của gói dịch vụ.',
  subscription_expired: 'Gói dịch vụ đã hết hạn hoặc chưa được bật. Việc điểm danh và thu học phí vẫn làm được.',
  feature_not_included: 'Gói dịch vụ đang dùng không có tính năng này.',
  internal: 'Máy chủ gặp lỗi. Thử lại sau ít phút.',
}

let sentences: Record<string, string | undefined> = messages

/** For the admin site in ops/, whose server has some codes of its own. */
export function addMessages(more: Record<string, string>) {
  sentences = { ...messages, ...more }
}

function studentLimitMessage(limit: number, used: number): string {
  const left = Math.max(limit - used, 0)
  const room =
    left > 0
      ? `chỉ còn chỗ cho ${left} em. Hãy chọn bớt học sinh`
      : 'nên không thêm được. Hãy cho em không còn học ngừng học'
  return `Gói dịch vụ cho tối đa ${limit} học sinh, trung tâm đang có ${used}, ${room}, hoặc đổi gói lớn hơn.`
}

export function errorMessage(error: Error): string {
  if (!(error instanceof ApiError)) return 'Không kết nối được máy chủ. Kiểm tra mạng rồi thử lại.'
  if (error.code === 'student_limit_reached' && error.limit !== undefined)
    return studentLimitMessage(error.limit, error.used)
  return sentences[error.code ?? 'internal'] ?? messages.internal
}

/** The sentence for a code outside of a refused request, such as a cell of an imported file. */
export const codeMessage = (code: ErrorCode) => messages[code]
