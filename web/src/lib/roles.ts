import type { OrganizationKind, Role, StaffRole } from '../api/client'

export const roleNames: Record<Role, string> = {
  OWNER: 'Chủ',
  ADMIN: 'Quản trị',
  ACADEMIC: 'Quản lý học thuật',
  ACCOUNTANT: 'Kế toán',
  RECEPTIONIST: 'Lễ tân',
  TEACHER: 'Giáo viên',
}

export const roleHints: Record<StaffRole, string> = {
  ADMIN: 'Quản lý nhân viên, học sinh, lớp và chốt học phí. Không xác nhận tiền.',
  ACCOUNTANT: 'Chốt học phí, xác nhận tiền, hoàn tiền và xem báo cáo tài chính.',
  RECEPTIONIST: 'Quản lý học sinh, lớp, điểm danh và ghi tiền đã nhận.',
  TEACHER: 'Xem và điểm danh lớp mình dạy.',
}

export const kindNames: Record<OrganizationKind, string> = { CENTER: 'Trung tâm', INDIVIDUAL: 'Giáo viên tự do' }
