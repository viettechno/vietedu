import { useState, type ComponentProps } from 'react'
import { Link } from 'react-router-dom'
import { settleEnrollment, type ConsentStatus, type Settlement } from '../api/client'
import { useOrganization } from '../lib/organization'
import { showDate } from '../lib/students'
import { groupDigits, money, useTuitionChange } from '../lib/tuition'
import { Button, ErrorNote, Field } from '.'
import { ConsentBadge } from './students'

/** An amount with its thousands apart. Read it back with readMoney. */
export function MoneyField({
  defaultAmount,
  ...props
}: Omit<ComponentProps<typeof Field>, 'type' | 'value' | 'defaultValue' | 'onChange'> & { defaultAmount?: number }) {
  const [text, setText] = useState(defaultAmount ? groupDigits(String(defaultAmount)) : '')
  return (
    <Field
      inputMode="numeric"
      autoComplete="off"
      {...props}
      value={text}
      onChange={(event) => setText(groupDigits(event.target.value))}
    />
  )
}

/** The name of a student, leading to their tuition. */
export function StudentLine({
  student,
  children,
}: {
  student: { student_id: string; code: string; full_name: string; consent: ConsentStatus }
  children?: string
}) {
  const { organization_id: id } = useOrganization()
  return (
    <div>
      <Link
        to={`/noi-day/${id}/hoc-sinh/${student.student_id}/hoc-phi`}
        className="flex min-h-11 items-center font-semibold break-words text-brand underline"
      >
        {student.full_name}
      </Link>
      <p className="text-sm text-slate-600">
        {student.code}
        {children && `, ${children}`}
      </p>
      {(student.consent === 'DECLINED' || student.consent === 'WITHDRAWN') && <ConsentBadge status={student.consent} />}
    </div>
  )
}

/** Closes the packages or the course of someone and gives back what they did not use. */
export function Settle({ of }: { of: Settlement }) {
  const [confirming, setConfirming] = useState<'refund' | 'reserve' | null>(null)
  const settle = useTuitionChange(
    (id, reserve: boolean) => settleEnrollment(id, of.enrollment_id, { amount: of.amount, reserve }),
    () => setConfirming(null),
  )
  const what = of.method === 'PACKAGE' ? 'gói' : 'khóa'
  const whose = `của ${of.full_name}, ${of.class_name}`
  const canReserve = of.method === 'COURSE' && of.reason !== 'TRANSFERRED' && of.unused > 0
  const reserve = canReserve && (
    <Button
      look={of.on_leaving === 'RESERVE' ? undefined : 'plain'}
      aria-label={`Bảo lưu ${of.unused} buổi ${whose}`}
      onClick={() => setConfirming('reserve')}
    >
      Bảo lưu {of.unused} buổi
    </Button>
  )
  return (
    <div className="space-y-3">
      <p>
        Đã học {of.had}/{of.sessions} buổi, phần chưa học là {money(of.amount)}.
        {of.reason === 'EXPIRED' && ` Gói hết hạn ngày ${showDate(of.expires_on)}.`}
      </p>
      {of.reason === 'KEPT' && (
        <p className="text-sm text-slate-600">
          Cách tính của khóa là không trả lại khi nghỉ giữa khóa. Nếu muốn, bạn vẫn bảo lưu hoặc trả lại riêng cho em
          được.
        </p>
      )}
      {of.reason === 'ENDED' && (
        <p className="text-sm text-slate-600">
          Lớp đã kết thúc khi chưa đủ số buổi của khóa. Nếu muốn, bạn trả lại hoặc bảo lưu phần còn thiếu.
        </p>
      )}
      {of.reason === 'TRANSFERRED' && (
        <p className="text-sm text-slate-600">Em đã chuyển lớp, và lớp mới đã tính học phí các buổi còn lại.</p>
      )}
      <ErrorNote error={settle.error} />
      {confirming ? (
        <>
          <p>
            {(confirming === 'reserve'
              ? [
                  `Giữ ${of.unused} buổi, tự trừ khi em học lớp khác của khóa ${of.course_name}.`,
                  'Không trả lại tiền, khoản còn nợ giữ nguyên.',
                ]
              : [
                  of.off_debt > 0 && `Giảm ${money(of.off_debt)} vào khoản còn nợ.`,
                  of.to_credit > 0 && `Chuyển ${money(of.to_credit)} đã đóng vào số dư của em.`,
                ]
            )
              .concat('Đóng rồi không mở lại được.')
              .filter(Boolean)
              .join(' ')}
          </p>
          <div className="grid grid-cols-2 gap-3">
            <Button busy={settle.isPending} onClick={() => settle.mutate(confirming === 'reserve')}>
              {confirming === 'reserve' ? 'Bảo lưu' : `Đóng ${what}`}
            </Button>
            <Button look="plain" onClick={() => setConfirming(null)}>
              Hủy
            </Button>
          </div>
        </>
      ) : (
        <div className="flex flex-wrap gap-3">
          {reserve}
          {(of.amount > 0 || !canReserve) && (
            <Button look="plain" aria-label={`Đóng ${what} ${whose}`} onClick={() => setConfirming('refund')}>
              Đóng {what}, trả lại phần chưa học
            </Button>
          )}
        </div>
      )}
    </div>
  )
}
