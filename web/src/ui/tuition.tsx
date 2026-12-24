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
  const [confirming, setConfirming] = useState(false)
  const settle = useTuitionChange(
    (id) => settleEnrollment(id, of.enrollment_id, { amount: of.amount }),
    () => setConfirming(false),
  )
  const what = of.method === 'PACKAGE' ? 'gói' : 'khóa'
  return (
    <div className="space-y-3">
      <p>
        Đã học {of.had}/{of.sessions} buổi, phần chưa học là {money(of.amount)}.
        {of.reason === 'EXPIRED' && ` Gói hết hạn ngày ${showDate(of.expires_on)}.`}
      </p>
      {of.reason === 'KEPT' && (
        <p className="text-sm text-slate-600">
          Cách tính của khóa là không trả lại khi nghỉ giữa khóa. Nếu muốn, bạn vẫn trả lại riêng cho em được.
        </p>
      )}
      <ErrorNote error={settle.error} />
      {confirming ? (
        <>
          <p>
            {[
              of.off_debt > 0 && `Giảm ${money(of.off_debt)} vào khoản còn nợ.`,
              of.to_credit > 0 && `Chuyển ${money(of.to_credit)} đã đóng vào số dư của em.`,
              'Đóng rồi không mở lại được.',
            ]
              .filter(Boolean)
              .join(' ')}
          </p>
          <div className="grid grid-cols-2 gap-3">
            <Button busy={settle.isPending} onClick={() => settle.mutate(undefined)}>
              Đóng {what}
            </Button>
            <Button look="plain" onClick={() => setConfirming(false)}>
              Hủy
            </Button>
          </div>
        </>
      ) : (
        <Button
          look="plain"
          aria-label={`Đóng ${what} của ${of.full_name}, ${of.class_name}`}
          onClick={() => setConfirming(true)}
        >
          Đóng {what}, trả lại phần chưa học
        </Button>
      )}
    </div>
  )
}
