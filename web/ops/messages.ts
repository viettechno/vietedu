import { addMessages } from '../src/api/messages'
import type { ErrorCode, Permission, PlanHistory, PlanPeriod, Scope, StaffMember, SubscriptionState } from './client'

// A Record, so that a code added to ops.yaml does not compile until it has a sentence here.
const messages: Record<ErrorCode, string> = {
  invalid_request: 'Thông tin chưa hợp lệ. Kiểm tra lại nhé.',
  invalid_email: 'Email chưa đúng, ví dụ đúng: ten@gmail.com.',
  weak_password: 'Mật khẩu cần ít nhất 8 ký tự, không quá dễ đoán và khác email.',
  required: 'Bạn chưa điền mục này.',
  too_long: 'Nội dung quá dài.',
  unauthenticated: 'Phiên đăng nhập đã hết. Hãy đăng nhập lại.',
  wrong_credentials:
    'Email, mật khẩu hoặc mã 6 số chưa đúng. Mỗi mã chỉ dùng được một lần, hãy đợi mã mới nếu vừa dùng.',
  wrong_code: 'Mã chưa đúng. Hãy nhập mã đang hiện trong app, và xóa mục cũ nếu app có hai mục giống nhau.',
  forbidden: 'Bạn không có quyền làm việc này.',
  not_found: 'Không tìm thấy.',
  link_invalid: 'Link đã hết hạn hoặc đã được dùng. Hãy xin quản trị viên link mới.',
  email_taken: 'Email này đã có tài khoản nội bộ.',
  group_name_taken: 'Đã có nhóm khác dùng tên này.',
  conflict: 'Không đổi được ở trạng thái hiện tại. Hãy tải lại trang.',
  last_admin: 'Phải luôn còn ít nhất một quản trị hệ thống đã thiết lập tài khoản. Hãy thêm người khác trước.',
  access_closed: 'Lượt xem này đã đóng hoặc hết giờ.',
  reason_too_short: 'Lý do cần ít nhất 10 ký tự.',
  invalid_choice: 'Lựa chọn này chưa dùng được.',
  invalid_date: 'Ngày chưa đúng. Chọn từ hôm nay tới một năm sau.',
  plan_overlaps: 'Khoảng ngày này đã có gói khác. Chọn ngày sau khi gói đó hết, hoặc dừng gói đó trước.',
  too_many_attempts: 'Bạn đã thử quá nhiều lần. Đợi một lúc rồi thử lại.',
  internal: 'Máy chủ gặp lỗi. Thử lại sau ít phút.',
}

addMessages(messages)

export const permissionNames: Record<Permission, string> = {
  'staff.manage': 'Thêm và khóa nhân viên',
  'role.manage': 'Chỉnh quyền của vai trò',
  'group.manage': 'Quản lý nhóm',
  'organization.view': 'Xem danh sách trung tâm',
  'organization.suspend': 'Tạm khóa trung tâm',
  'support.view_learning': 'Mở lượt xem lớp và điểm danh',
  'support.view_finance': 'Mở lượt xem học phí',
  'subscription.manage': 'Quản lý gói dịch vụ',
  'lead.manage': 'Quản lý khách tiềm năng',
  'system.monitor': 'Theo dõi hệ thống',
  'audit.view': 'Xem nhật ký',
}

export const scopeNames: Record<Scope, string> = {
  LEARNING: 'Lớp, lịch và điểm danh',
  FINANCE: 'Học phí và thanh toán',
}

export const staffStatusNames: Record<StaffMember['status'], string> = {
  INVITED: 'Chưa thiết lập tài khoản',
  ACTIVE: 'Đang làm việc',
  DISABLED: 'Đã khóa',
}

export const planStatusNames: Record<PlanHistory['status'], string> = {
  ACTIVE: 'Còn hạn',
  GRACE: 'Đã hết hạn, đang trong 14 ngày dùng thêm',
  EXPIRED: 'Không có gói, đang bị giới hạn',
}

export const periodKindNames: Record<PlanPeriod['kind'], string> = {
  TRIAL: 'Dùng thử',
  PAID: 'Trả tiền',
  GRANT: 'Được tặng',
}

export const periodStateNames: Record<PlanPeriod['state'], string> = {
  PLANNED: 'Chưa bắt đầu',
  CURRENT: 'Đang dùng',
  ENDED: 'Đã hết hạn',
  STOPPED: 'Đã dừng sớm',
  CANCELED: 'Đã hủy trước khi bắt đầu',
}

export const subscriptionStateNames: Record<SubscriptionState, string> = {
  ENDING: 'Hết hạn trong 14 ngày tới',
  GRACE: 'Mới hết hạn, chưa bị giới hạn',
  EXPIRED: 'Đang bị giới hạn',
}

export const kindNames = { CENTER: 'Trung tâm', INDIVIDUAL: 'Giáo viên tự do' }
