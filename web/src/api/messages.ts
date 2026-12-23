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
  organization_suspended: 'Nơi này đang bị tạm khóa. Hãy liên hệ VietEdu.',
  not_found: 'Không tìm thấy, hoặc bạn không còn quyền xem.',
  link_invalid: 'Link đã hết hạn hoặc đã được dùng.',
  email_taken: 'Email này đã có tài khoản. Hãy đăng nhập.',
  already_member: 'Người này đang làm việc ở đây rồi.',
  login_required: 'Email này đã có tài khoản. Hãy đăng nhập để nhận lời mời.',
  wrong_account: 'Link này dành cho tài khoản khác. Hãy đăng xuất rồi đăng nhập đúng tài khoản.',
  conflict: 'Không đổi được ở trạng thái hiện tại.',
  too_many_attempts: 'Bạn đã thử quá nhiều lần. Đợi một lúc rồi thử lại.',
  email_unavailable: 'Hệ thống chưa gửi được email. Hãy liên hệ VietEdu để được giúp.',
  internal: 'Máy chủ gặp lỗi. Thử lại sau ít phút.',
}

export function errorMessage(error: Error): string {
  if (!(error instanceof ApiError)) return 'Không kết nối được máy chủ. Kiểm tra mạng rồi thử lại.'
  return messages[error.code ?? 'internal'] ?? messages.internal
}
