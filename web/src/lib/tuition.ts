import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  ApiError,
  type Calculation,
  type Charge,
  type OpeningSessions,
  type TuitionMethod,
  type TuitionTerms,
} from '../api/client'
import { useOrganization } from './organization'
import { showDate } from './students'

const digits = new Intl.NumberFormat('vi-VN')

/** 800000 becomes 800.000đ. */
export const money = (amount: number) => `${digits.format(amount)}đ`

export const groupDigits = (text: string) => {
  const number = text.replace(/\D/g, '').slice(0, 10)
  return number && digits.format(Number(number))
}
/** Reads back what MoneyField holds. */
export const readMoney = (text: string) => Number(text.replace(/\D/g, ''))

export const tuitionMethodNames: Record<TuitionMethod, string> = {
  MONTHLY: 'Theo tháng',
  PACKAGE: 'Gói buổi trả trước',
  COURSE: 'Theo khóa',
}

/** 2027-01 becomes tháng 1/2027. */
export const showMonth = (month: string) => `tháng ${Number(month.slice(5))}/${month.slice(0, 4)}`

export function addMonths(month: string, count: number) {
  const moved = new Date(`${month}-01T00:00:00Z`)
  moved.setUTCMonth(moved.getUTCMonth() + count)
  return moved.toISOString().slice(0, 7)
}

const list = (parts: (string | false | undefined | 0)[]) => parts.filter(Boolean).join(', ')

/** What a center does with the lessons that someone who leaves a course did not have. */
export const leavingNames = {
  NONE: 'Không trả lại',
  REFUND: 'Trả lại tiền phần chưa học',
  RESERVE: 'Bảo lưu buổi chưa học',
}

export function describeTerms(method: TuitionMethod, terms: TuitionTerms) {
  switch (method) {
    case 'MONTHLY':
      return list([
        `${money(terms.amount)} một tháng`,
        terms.monthly_due === 'END' ? 'thu cuối tháng' : 'thu đầu tháng',
        terms.excused_absence_reduces ? 'giảm tiền khi vắng có phép' : 'không giảm khi vắng',
      ])
    case 'PACKAGE':
      return list([
        `Gói ${terms.package_sessions} buổi, ${money(terms.amount)} một buổi`,
        terms.package_valid_days ? `dùng trong ${terms.package_valid_days} ngày` : 'không hết hạn',
      ])
    case 'COURSE':
      return list([
        `${money(terms.amount)} cả khóa ${terms.course_sessions} buổi`,
        (terms.installments?.length ?? 0) > 1 ? `đóng ${terms.installments?.length} đợt` : 'đóng một lần',
        `nghỉ giữa khóa ${leavingNames[terms.on_leaving || 'NONE'].toLowerCase()}`,
      ])
  }
}

/** When the months of a class begin, unless the center chooses otherwise. */
export function suggestPeriodDay(firstLesson: string) {
  const day = Number(firstLesson.slice(8))
  // In the first week the whole month is as good as charged.
  return day > 7 ? day : 1
}

export const describePeriod = (day: number) =>
  day === 1 ? 'từ ngày 1 đến cuối tháng' : `từ ngày ${day} đến ngày ${day - 1} tháng sau`

const describeDiscount = ({ discount_percent: percent, discount_amount: amount }: Omit<Calculation, 'method'>) =>
  percent ? `giảm ${percent}%` : amount ? `giảm ${money(amount)}` : ''

/** Where an amount comes from, in one line. */
export function explain(of: Calculation) {
  switch (of.method) {
    case 'MONTHLY': {
      const taken = of.reduces_excused ? of.excused : 0
      return list([
        `${money(of.price)} × ${of.attends - taken}/${of.lessons} buổi`,
        describeDiscount(of),
        taken && `đã trừ ${taken} buổi vắng có phép`,
        // A calendar month needs no dates.
        !of.from.endsWith('-01') && `kỳ ${showDate(of.from)} đến ${showDate(of.to)}`,
      ])
    }
    case 'PACKAGE':
      return list([`${of.sessions} buổi × ${money(of.price)}`, describeDiscount(of)])
    case 'COURSE':
      return list([
        `Khóa ${of.sessions} buổi, ${money(of.price)}`,
        of.missed && `trừ ${of.missed} buổi em không học`,
        of.reserved && `dùng ${of.reserved} buổi bảo lưu`,
        describeDiscount(of),
      ])
    case 'OPENING':
      return of.note || 'Từ trước khi dùng phần mềm'
  }
}

export function chargeName({ month, calculation: of }: Pick<Charge, 'month' | 'calculation'>) {
  if (month) return `Học phí ${showMonth(month)}`
  if (of.method === 'OPENING') return 'Nợ cũ'
  if (of.method === 'PACKAGE') return `Gói ${of.sessions} buổi`
  return of.installments > 1 ? `Học phí khóa, đợt ${of.installment}/${of.installments}` : 'Học phí khóa'
}

/** What a charge is for: the class, or the note of an old debt. */
export const chargeOf = ({ class_name, calculation: of }: Pick<Charge, 'class_name' | 'calculation'>) =>
  of.method === 'OPENING' ? explain(of) : class_name

export const describeSessionsLeft = (left: number) => (left < 0 ? `Học vượt gói ${-left} buổi` : `Còn ${left} buổi`)

export const describeOpening = ({ sessions, left, unit_price: price }: OpeningSessions) =>
  `Gói mang sang ${sessions} buổi, ${price > 0 ? `${money(price)} một buổi` : 'không ghi giá'}, còn ${left} buổi`

export const dueText = (due: string) => `Hạn ${showDate(due)}`

/** A query about tuition. All of them are read again after any change of tuition. */
export function useTuition<T>(
  key: (string | boolean)[],
  read: (id: string, signal: AbortSignal) => Promise<T>,
  options: { gcTime?: number } = {},
) {
  const { organization_id: id } = useOrganization()
  return useQuery({ queryKey: ['tuition', id, ...key], queryFn: ({ signal }) => read(id, signal), ...options })
}

const reloads = ['tuition_changed', 'consent_refused', 'policy_in_use']

/** Runs change and stays busy until the pages show what it did, so that nobody presses twice. */
export function useTuitionChange<T>(change: (id: string, input: T) => Promise<unknown>, done?: () => void) {
  const { organization_id: id } = useOrganization()
  const client = useQueryClient()
  const refresh = () => client.invalidateQueries({ queryKey: ['tuition', id] })
  return useMutation({
    mutationFn: (input: T) => change(id, input),
    onSuccess: async () => {
      await refresh()
      done?.()
    },
    onError: async (error) => {
      if (error instanceof ApiError && reloads.includes(error.code ?? '')) await refresh()
    },
  })
}
