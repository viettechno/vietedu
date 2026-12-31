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

/** Tuition that is overdue, with the amount for those who may see it. */
export function OverdueBadge({ children }: { children?: string }) {
  return (
    <span className="inline-block rounded-full bg-red-100 px-2.5 py-0.5 text-sm font-medium text-red-900">
      Quá hạn học phí{children && ` ${children}`}
    </span>
  )
}

/** The name of a student, leading to their tuition or what they paid. */
export function StudentLine({
  student,
  to = 'hoc-phi',
  children,
}: {
  to?: 'hoc-phi' | 'thu-tien'
  student: { student_id: string; code: string; full_name: string; consent: ConsentStatus }
  children?: string
}) {
  const { organization_id: id } = useOrganization()
  return (
    <div>
      <Link
        to={`/noi-day/${id}/hoc-sinh/${student.student_id}/${to}`}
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
type Leaving = 'NONE' | 'REFUND' | 'RESERVE'

export function Settle({ of }: { of: Settlement }) {
  const [chosen, setChosen] = useState<Leaving | null>(null)
  const settle = useTuitionChange(
    (id, leaving: Leaving) => settleEnrollment(id, of.enrollment_id, { amount: of.amount, leaving }),
    () => setChosen(null),
  )
  const what = of.method === 'PACKAGE' ? 'gói' : 'khóa'
  const free = of.method === 'COURSE' && of.reason !== 'TRANSFERRED'
  const kept = of.reserved > 0 && `Giữ lại ${of.reserved} buổi bảo lưu từ trước mà em chưa học.`
  const ways: { leaving: Leaving; label: string; effects: (string | false)[] }[] = [
    {
      leaving: 'RESERVE',
      label: `Bảo lưu ${of.unused} buổi`,
      effects: [
        `Giữ ${of.unused} buổi, tự trừ khi em học lớp khác của khóa ${of.course_name}.`,
        'Không trả lại tiền, khoản còn nợ giữ nguyên.',
      ],
    },
    {
      leaving: 'REFUND',
      label: `Đóng ${what}, trả lại phần chưa học`,
      effects: [
        of.off_debt > 0 && `Giảm ${money(of.off_debt)} vào khoản còn nợ.`,
        of.to_credit > 0 && `Chuyển ${money(of.to_credit)} đã đóng vào số dư của em.`,
        kept,
      ],
    },
    {
      leaving: 'NONE',
      label: `Đóng ${what}, không trả lại`,
      effects: ['Không trả lại tiền, khoản còn nợ giữ nguyên.', kept],
    },
  ]
  const offered = ways.filter(({ leaving }) =>
    leaving === 'REFUND' ? of.amount > 0 || !free : free && (leaving === 'NONE' || of.unused > 0),
  )
  const way = ways.find(({ leaving }) => leaving === chosen)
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
      {way ? (
        <>
          <p>{[...way.effects, 'Đóng rồi không mở lại được.'].filter(Boolean).join(' ')}</p>
          <div className="grid grid-cols-2 gap-3">
            <Button busy={settle.isPending} onClick={() => settle.mutate(way.leaving)}>
              {way.leaving === 'RESERVE' ? 'Bảo lưu' : `Đóng ${what}`}
            </Button>
            <Button look="plain" onClick={() => setChosen(null)}>
              Hủy
            </Button>
          </div>
        </>
      ) : (
        <div className="flex flex-wrap gap-3">
          {offered.map(({ leaving, label }) => (
            <Button
              key={leaving}
              look={leaving === of.on_leaving && leaving !== 'NONE' ? undefined : 'plain'}
              aria-label={`${label}, ${of.full_name}, ${of.class_name}`}
              onClick={() => setChosen(leaving)}
            >
              {label}
            </Button>
          ))}
        </div>
      )}
    </div>
  )
}
