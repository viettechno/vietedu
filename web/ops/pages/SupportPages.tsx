import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useState, type ReactNode } from 'react'
import { Link, Outlet, useNavigate, useOutletContext, useParams } from 'react-router-dom'
import { ApiError } from '../../src/api/client'
import { statusNames } from '../../src/lib/attendance'
import { describeEnrollment, isCurrent, showSlot } from '../../src/lib/classes'
import { showTime, weekdayNames, weekdayOf } from '../../src/lib/dates'
import { dayOf, describePayment, paymentStatusNames } from '../../src/lib/payments'
import { showDate } from '../../src/lib/students'
import { chargeName, describeSessionsLeft, dueText, explain, money } from '../../src/lib/tuition'
import { Button, Card, ErrorNote, Loading, LoadError, More, Page, TextLink } from '../../src/ui'
import {
  closeAccess,
  getAccess,
  look,
  type SupportAccess,
  type SupportCharge,
  type SupportClass,
  type SupportClassDetail,
  type SupportSession,
  type SupportSheet,
  type SupportStudent,
  type SupportTuition,
} from '../client'
import { scopeNames } from '../messages'
import { Section } from '../ui'

/** Minutes left, counted anew every few seconds, of what the server said at a moment on this device's clock. */
function useMinutesLeft(seconds: number | undefined, saidAt: number) {
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 5_000)
    return () => clearInterval(timer)
  }, [])
  // The clock is read less often than answers come in.
  return seconds === undefined ? 0 : Math.ceil((seconds - Math.max(0, now - saidAt) / 1000) / 60)
}

/** Shows how long a look into an organization's data still lasts, and hides the data once it is over. */
export function SupportLayout() {
  const { accessId: id = '' } = useParams()
  const client = useQueryClient()
  const navigate = useNavigate()
  const access = useQuery({ queryKey: ['access', id], queryFn: ({ signal }) => getAccess(id, signal) })
  const minutes = useMinutesLeft(access.data?.seconds_left, access.dataUpdatedAt)
  const close = useMutation({
    mutationFn: () => closeAccess(id),
    onSuccess: async () => {
      const organization = access.data?.organization_id
      await navigate(organization ? `/trung-tam/${organization}` : '/', { replace: true })
      client.removeQueries({ queryKey: ['support', id] })
      client.removeQueries({ queryKey: ['access', id] })
      void client.invalidateQueries({ queryKey: ['me'] })
      void client.invalidateQueries({ queryKey: ['organization', organization] })
    },
  })

  if (access.isPending) return <Loading />
  const refused = access.error instanceof ApiError && access.error.status < 500
  if (!access.data && !refused) return <LoadError error={access.error} retry={() => void access.refetch()} />
  if (!access.data || refused || minutes <= 0)
    return (
      <Page title="Lượt xem đã kết thúc">
        <p>Lượt xem này đã đóng hoặc hết giờ. Cần xem tiếp thì mở lượt mới và ghi lý do.</p>
        <TextLink to={access.data ? `/trung-tam/${access.data.organization_id}` : '/'}>Mở lượt mới</TextLink>
      </Page>
    )

  return (
    <div className="space-y-5">
      <aside aria-label="Lượt xem" className="space-y-3 rounded-xl border border-amber-300 bg-amber-50 p-4">
        <div>
          <p className="font-semibold break-words">Đang xem dữ liệu của {access.data.organization_name}</p>
          <p className="text-sm">
            {scopeNames[access.data.scope]}. Chỉ xem, còn {minutes} phút. Mỗi màn hình đều được ghi nhật ký.
          </p>
        </div>
        <ErrorNote error={close.error} />
        <Button look="plain" busy={close.isPending} onClick={() => close.mutate()}>
          Xem xong, đóng lại
        </Button>
      </aside>
      <Outlet context={access.data} />
    </div>
  )
}

const useAccess = () => useOutletContext<SupportAccess>()

/** Reads one screen when it is opened, not again by itself: each time is a line in the log. */
function Screen<T>({ of, children }: { of: string; children: (data: T) => ReactNode }) {
  const { id } = useAccess()
  const client = useQueryClient()
  const screen = useQuery({
    queryKey: ['support', id, of],
    queryFn: async ({ signal }) => {
      try {
        return await look<T>(id, of, signal)
      } catch (error) {
        if (error instanceof ApiError && error.status === 403)
          void client.invalidateQueries({ queryKey: ['access', id] })
        throw error
      }
    },
    staleTime: Infinity,
    gcTime: 0,
  })
  if (screen.isPending) return <Loading />
  if (screen.isError) return <LoadError error={screen.error} retry={() => void screen.refetch()} />
  return children(screen.data)
}

const row = 'flex min-h-14 items-center justify-between gap-3 py-2'
const rows = 'divide-y divide-slate-200'

export function SupportHomePage() {
  const { scope } = useAccess()
  return scope === 'LEARNING' ? <Classes /> : <Students />
}

function Classes() {
  return (
    <Screen<{ classes: SupportClass[] }> of="classes">
      {({ classes }) => (
        <Page title={`Lớp (${classes.length})`}>
          {classes.length === 0 && <p>Nơi này chưa có lớp nào.</p>}
          <ul className={rows}>
            {classes.map((one) => (
              <li key={one.id}>
                <Link to={`lop/${one.id}`} className={`${row} hover:bg-slate-50`}>
                  <span className="min-w-0">
                    <span className="block font-semibold break-words">{one.name}</span>
                    <span className="block text-sm text-slate-600">
                      {one.subject}, {one.students} học sinh{one.status === 'ENDED' && ', đã kết thúc'}
                    </span>
                  </span>
                </Link>
              </li>
            ))}
          </ul>
        </Page>
      )}
    </Screen>
  )
}

const describeSession = ({ status, marked, cancel_reason }: SupportSession) =>
  status === 'CANCELLED'
    ? `Đã hủy${cancel_reason && `: ${cancel_reason}`}`
    : marked > 0
      ? `Đã điểm danh ${marked} em`
      : 'Chưa điểm danh'

const sessionTime = ({ date, start_time, duration_minutes }: SupportSession) =>
  `${weekdayNames[weekdayOf(date) - 1]} ${showDate(date)}, ${showTime(start_time, duration_minutes)}`

export function SupportClassPage() {
  const { id } = useAccess()
  const { classId = '' } = useParams()
  return (
    <Screen<SupportClassDetail> of={`classes/${classId}`}>
      {(one) => {
        const current = one.enrollments.filter(isCurrent)
        const left = one.enrollments.filter((enrollment) => !isCurrent(enrollment))
        return (
          <Page title={one.name}>
            <div className="text-slate-600">
              <p>
                {one.subject}, {one.course}
                {one.status === 'ENDED' && '. Lớp đã kết thúc'}
              </p>
              {one.schedule.map((slot, at) => (
                <p key={at}>
                  {showSlot(slot)}, từ {showDate(slot.valid_from)}
                  {slot.valid_to && ` đến ${showDate(slot.valid_to)}`}
                </p>
              ))}
            </div>
            <Section title={`Đang học (${current.length})`}>
              <Enrollments list={current} />
            </Section>
            {left.length > 0 && (
              <More title={`Đã nghỉ hoặc học xong (${left.length})`}>
                <Enrollments list={left} />
              </More>
            )}
            <Section title="Buổi học">
              <p className="text-sm text-slate-600">
                Từ 60 ngày trước đến 30 ngày tới, chỉ gồm các buổi mà lịch của nơi này đã tạo.
              </p>
              {one.sessions.length === 0 && <p>Chưa có buổi nào.</p>}
              <ul className={rows}>
                {one.sessions.map((session) => (
                  <li key={session.id}>
                    <Link to={`/xem/${id}/buoi/${session.id}`} className={`${row} hover:bg-slate-50`}>
                      <span>
                        <span className="block font-medium">{sessionTime(session)}</span>
                        <span className="block text-sm break-words text-slate-600">{describeSession(session)}</span>
                      </span>
                    </Link>
                  </li>
                ))}
              </ul>
            </Section>
            <TextLink to={`/xem/${id}`}>Tất cả lớp</TextLink>
          </Page>
        )
      }}
    </Screen>
  )
}

function Enrollments({ list }: { list: SupportClassDetail['enrollments'] }) {
  return (
    <ul className={rows}>
      {list.map((one) => (
        <li key={one.id} className={row}>
          <span className="min-w-0">
            <span className="block font-medium break-words">
              {one.full_name} <span className="text-slate-600">({one.code})</span>
            </span>
            <span className="block text-sm text-slate-600">{describeEnrollment(one)}</span>
          </span>
        </li>
      ))}
    </ul>
  )
}

export function SupportSessionPage() {
  const { id } = useAccess()
  const { sessionId = '' } = useParams()
  return (
    <Screen<SupportSheet> of={`sessions/${sessionId}`}>
      {(sheet) => (
        <Page title={sheet.class_name}>
          <p className="text-slate-600">
            {sessionTime(sheet.session)}. {describeSession(sheet.session)}
          </p>
          {sheet.students.length === 0 && <p>Buổi này không có em nào.</p>}
          <ul className={rows}>
            {sheet.students.map((student) => (
              <li key={student.student_id} className={row}>
                <span className="min-w-0 font-medium break-words">
                  {student.full_name} <span className="text-slate-600">({student.code})</span>
                  {student.makeup && <span className="block text-sm font-normal text-slate-600">Học bù</span>}
                </span>
                <span className="shrink-0">{statusNames[student.status]}</span>
              </li>
            ))}
          </ul>
          <TextLink to={`/xem/${id}/lop/${sheet.class_id}`}>Về lớp</TextLink>
        </Page>
      )}
    </Screen>
  )
}

const owes = ({ owed, credit }: SupportStudent) =>
  owed > 0 ? `Còn nợ ${money(owed)}` : credit > 0 ? `Dư ${money(credit)}` : 'Không nợ'

function Students() {
  return (
    <Screen<{ students: SupportStudent[] }> of="students">
      {({ students }) => (
        <Page title={`Học phí của học sinh (${students.length})`}>
          {students.length === 0 && <p>Nơi này chưa có học sinh nào.</p>}
          <ul className={rows}>
            {students.map((student) => (
              <li key={student.student_id}>
                <Link to={`hoc-sinh/${student.student_id}`} className={`${row} hover:bg-slate-50`}>
                  <span className="min-w-0 font-medium break-words">
                    {student.full_name} <span className="text-slate-600">({student.code})</span>
                    {student.archived && <span className="block text-sm font-normal text-slate-600">Đã ngừng học</span>}
                  </span>
                  <span className={student.overdue > 0 ? 'shrink-0 font-medium text-red-700' : 'shrink-0'}>
                    {owes(student)}
                  </span>
                </Link>
              </li>
            ))}
          </ul>
        </Page>
      )}
    </Screen>
  )
}

export function SupportStudentPage() {
  const { id } = useAccess()
  const { studentId = '' } = useParams()
  return (
    <Screen<SupportTuition> of={`students/${studentId}`}>
      {(student) => (
        <Page title={student.full_name}>
          <p>
            {student.code}. {owes(student)}
            {student.overdue > 0 && `, quá hạn ${money(student.overdue)}`}
          </p>
          <Section title="Các khoản">
            {student.charges.length === 0 && <p>Chưa có khoản nào.</p>}
            <ul className="space-y-3">
              {student.charges.map((charge) => (
                <li key={charge.id}>
                  <ChargeCard charge={charge} />
                </li>
              ))}
            </ul>
          </Section>
          <Section title="Phiếu thu tiền">
            {student.statements.length === 0 && <p>Chưa có phiếu nào.</p>}
            <ul className={rows}>
              {student.statements.map((one) => (
                <li key={one.id} className={row}>
                  <span>
                    <span className="block font-medium">{one.ref_code}</span>
                    <span className="block text-sm text-slate-600">
                      Phát hành {showDate(one.issued_on)}, {dueText(one.due_on).toLowerCase()}
                    </span>
                  </span>
                  <span className="shrink-0 text-right">
                    {money(one.amount)}
                    <span className="block text-sm text-slate-600">
                      {one.owed > 0 ? `còn ${money(one.owed)}` : 'đã đủ'}
                    </span>
                  </span>
                </li>
              ))}
            </ul>
          </Section>
          <Section title="Thanh toán">
            {student.payments.length === 0 && <p>Chưa có khoản thu nào.</p>}
            <ul className={rows}>
              {student.payments.map((payment) => (
                <li key={payment.id} className={row}>
                  <span className="min-w-0">
                    <span className="block font-medium">{paymentStatusNames[payment.status]}</span>
                    <span className="block text-sm break-words text-slate-600">
                      {describePayment(payment)}
                      {payment.closed_reason && `. Lý do: ${payment.closed_reason}`}
                    </span>
                  </span>
                  <span className="shrink-0">{money(payment.amount)}</span>
                </li>
              ))}
            </ul>
          </Section>
          <TextLink to={`/xem/${id}`}>Tất cả học sinh</TextLink>
        </Page>
      )}
    </Screen>
  )
}

function ChargeCard({ charge }: { charge: SupportCharge }) {
  return (
    <Card>
      <div className="flex justify-between gap-3">
        <p className="font-semibold">{chargeName(charge)}</p>
        <p className="shrink-0 font-semibold">{money(charge.cost)}</p>
      </div>
      <div className="text-sm text-slate-600">
        <p>{explain(charge.calculation)}</p>
        {charge.adjustments.map((one, at) => (
          <p key={at} className="break-words">
            {one.amount > 0 ? 'Thêm' : 'Bớt'} {money(Math.abs(one.amount))} ngày {dayOf(one.at)}: {one.reason}
          </p>
        ))}
        {charge.sessions_left !== null && <p>{describeSessionsLeft(charge.sessions_left)}</p>}
        <p className={charge.overdue ? 'font-medium text-red-700' : undefined}>
          {charge.owed > 0 ? `Còn ${money(charge.owed)}. ${dueText(charge.due_on)}` : 'Đã đóng đủ'}
        </p>
      </div>
    </Card>
  )
}
