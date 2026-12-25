import type { Payment, PaymentMethod, PaymentStatus, StudentPayments } from '../api/client'
import { useOrganization } from './organization'
import { showDate, today } from './students'

export const paymentMethodNames: Record<PaymentMethod, string> = {
  BANK_TRANSFER: 'Chuyển khoản',
  CASH: 'Tiền mặt',
}

export const paymentStatusNames: Record<PaymentStatus, string> = {
  PENDING: 'Chờ xác nhận',
  CONFIRMED: 'Đã xác nhận',
  REJECTED: 'Đã bỏ',
  REVERSED: 'Đã hủy xác nhận',
}

export const describePayment = ({
  method,
  received_on,
  ref_code,
}: Pick<Payment, 'method' | 'received_on' | 'ref_code'>) =>
  `${paymentMethodNames[method]}, nhận ngày ${showDate(received_on)}${ref_code && `, phiếu ${ref_code}`}`

export const describeRefund = ({
  method,
  refunded_on,
}: Pick<StudentPayments['refunds'][number], 'method' | 'refunded_on'>) =>
  `${paymentMethodNames[method]}, hoàn ngày ${showDate(refunded_on)}`

/** Whether what someone records counts at once, or waits for a colleague. */
export const useCanConfirm = () => useOrganization().permissions.includes('payment.confirm')

/** Whether someone may record money handed back. */
export const useCanRefund = () => useOrganization().permissions.includes('payment.refund')

/** A moment as its day in Vietnam. */
export const dayOf = (time: string) =>
  showDate(new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Ho_Chi_Minh' }).format(new Date(time)))

const week = 7 * 24 * 60 * 60 * 1000

/** Within the next week, as dates that sort as text. */
export const dueSoon = (due: string) =>
  due >= today() && due <= new Date(Date.parse(`${today()}T00:00:00Z`) + week).toISOString().slice(0, 10)
