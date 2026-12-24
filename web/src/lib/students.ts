import type { ConsentMethod, ConsentStatus, GuardianInput, ImportColumn, Relation } from '../api/client'

export const relationNames: Record<Relation, string> = {
  MOTHER: 'Mẹ',
  FATHER: 'Bố',
  GUARDIAN: 'Người giám hộ',
  OTHER: 'Khác',
}

export const consentNames: Record<ConsentStatus, string> = {
  PENDING: 'Chưa có đồng ý',
  GRANTED: 'Đã đồng ý',
  DECLINED: 'Không đồng ý',
  WITHDRAWN: 'Đã rút đồng ý',
}

export const methodNames: Record<ConsentMethod, string> = {
  PAPER: 'Bản giấy',
  MESSAGE: 'Tin nhắn',
  ACCOUNT: 'Tài khoản phụ huynh',
}

export const columnNames: Record<ImportColumn, string> = {
  full_name: 'Họ và tên học sinh',
  guardian_name: 'Tên phụ huynh',
  phone: 'Số điện thoại phụ huynh',
  email: 'Email phụ huynh',
  relation: 'Quan hệ với học sinh',
  consent: 'Phụ huynh đã đồng ý',
  consent_method: 'Hình thức đồng ý',
  consent_date: 'Ngày đồng ý',
  consent_evidence: 'Bằng chứng đồng ý',
  birth_date: 'Ngày sinh',
  address: 'Địa chỉ',
  code: 'Mã học sinh',
}

/** 2015-09-30 becomes 30/09/2015; anything else stays as it is. */
export const showDate = (date: string) => date.replace(/^(\d{4})-(\d{2})-(\d{2})$/, '$3/$2/$1')

/** Today in Vietnam, as a date input takes it. */
export const today = () => new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Ho_Chi_Minh' }).format(new Date())

export const readGuardian = (value: (name: string) => string): GuardianInput => ({
  full_name: value('guardian_name'),
  relation: value('relation') as Relation,
  phone: value('phone'),
  email: value('email'),
})

/** The fields of StudentFields and GuardianFields, which show their own errors. */
export const studentFields = ['full_name', 'code', 'birth_date', 'address']
export const guardianFields = ['guardian_name', 'phone', 'email']
