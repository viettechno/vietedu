import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { NavLink, Outlet, useOutletContext, useParams, useSearchParams } from 'react-router-dom'
import {
  getChildTuition,
  listChildren,
  listChildSessions,
  type AttendanceStatus,
  type ChildSession,
  type ChildStatement,
  type ChildTuition,
} from '../api/client'
import { addDays, isDate, mondayOf, showTime, weekdayNames, weekdayOf } from '../lib/dates'
import { describePayment, describeRefund, paymentStatusNames } from '../lib/payments'
import { showDate, today } from '../lib/students'
import { describeSessionsLeft, dueText, money } from '../lib/tuition'
import { Card, Loading, LoadError, Page, TextLink } from '../ui'
import { WeekPicker } from '../ui/WeekPicker'

interface Child {
  organizationId: string
  studentId: string
}
const useChild = () => useOutletContext<Child>()

export function ChildLayout() {
  const { organizationId = '', studentId = '' } = useParams()
  const places = useQuery({ queryKey: ['children'], queryFn: ({ signal }) => listChildren(signal) })
  const home = <TextLink to="/">Về trang chủ</TextLink>

  if (places.isPending) return <Loading />
  if (!places.data) return <LoadError error={places.error} retry={() => void places.refetch()} />

  const place = places.data.find((found) => found.organization_id === organizationId)
  const child = place?.students.find((found) => found.student_id === studentId)
  if (!place || !child) {
    return (
      <Page title="Không mở được">
        <p>
          {place?.suspended
            ? `${place.organization_name} đang tạm khóa nên chưa xem được.`
            : 'Bạn không còn quyền xem em này. Hãy hỏi trung tâm nếu cần xem lại.'}
        </p>
        {home}
      </Page>
    )
  }
  return (
    <Page title={child.full_name}>
      <p className="break-words text-slate-600">{place.organization_name}</p>
      <nav className="grid grid-cols-2 gap-1 rounded-xl bg-slate-100 p-1">
        <Tab to="." name="Lịch học" />
        <Tab to="hoc-phi" name="Học phí" />
      </nav>
      <Outlet context={{ organizationId, studentId } satisfies Child} />
      {home}
    </Page>
  )
}

const Tab = ({ to, name }: { to: string; name: string }) => (
  <NavLink
    to={to}
    end
    replace
    className="inline-flex min-h-11 items-center justify-center rounded-lg font-medium aria-[current=page]:bg-white aria-[current=page]:text-brand aria-[current=page]:shadow-sm"
  >
    {name}
  </NavLink>
)

export function ChildCalendarPage() {
  const { organizationId: id, studentId } = useChild()
  const [search, setSearch] = useSearchParams()
  const asked = search.get('tuan') ?? ''
  const monday = mondayOf(isDate(asked) ? asked : today())
  const sessions = useQuery({
    queryKey: ['child-sessions', id, studentId, monday],
    queryFn: ({ signal }) => listChildSessions(id, studentId, monday, addDays(monday, 6), signal),
    placeholderData: keepPreviousData,
  })
  const days = [...new Set(sessions.data?.map((session) => session.date))]
  return (
    <>
      <WeekPicker
        monday={monday}
        go={(week) => setSearch(week === mondayOf(today()) ? {} : { tuan: week }, { replace: true })}
      />
      {sessions.isPending && <Loading />}
      {sessions.error && <LoadError error={sessions.error} retry={() => void sessions.refetch()} />}
      {sessions.data && !sessions.error && (
        <div className={sessions.isPlaceholderData ? 'space-y-5 opacity-60' : 'space-y-5'}>
          {sessions.data.length === 0 && <p>Tuần này em không có buổi học.</p>}
          {days.map((date) => (
            <section key={date} className="space-y-3">
              <h2 className="text-lg font-semibold">
                {weekdayNames[weekdayOf(date) - 1]}, {showDate(date).slice(0, 5)}
                {date === today() && <span className="text-brand"> · Hôm nay</span>}
              </h2>
              <ul className="space-y-3">
                {sessions.data
                  .filter((session) => session.date === date)
                  .map((session) => (
                    <li key={session.id}>
                      <Lesson session={session} />
                    </li>
                  ))}
              </ul>
            </section>
          ))}
        </div>
      )}
    </>
  )
}

const attendanceNames: Record<AttendanceStatus, string> = {
  PRESENT: 'Có mặt',
  LATE: 'Đi muộn',
  ABSENT: 'Vắng không phép',
  EXCUSED: 'Vắng có phép',
  NOT_MARKED: 'Chưa điểm danh',
}
const attendanceLooks: Record<AttendanceStatus, string> = {
  PRESENT: 'text-teal-800',
  LATE: 'text-amber-800',
  ABSENT: 'text-red-700',
  EXCUSED: 'text-amber-800',
  NOT_MARKED: 'text-slate-600',
}

function Lesson({ session }: { session: ChildSession }) {
  const { canceled, attendance, makeup, makeup_for: missed } = session
  const isMarked = attendance !== 'NOT_MARKED'
  return (
    <Card>
      <div>
        <p className={canceled ? 'text-slate-600 line-through' : 'font-semibold'}>
          {showTime(session.start_time, session.duration_minutes)}
        </p>
        <p className="font-medium break-words">{session.class_name}</p>
      </div>
      {canceled ? (
        <p className="rounded-lg bg-red-50 p-3 text-red-900">Buổi này được nghỉ</p>
      ) : (
        <>
          {session.planned_date !== session.date && <p className="text-sm">Dời từ {showDate(session.planned_date)}</p>}
          {(isMarked || session.date < today()) && (
            <p className={`font-medium ${attendanceLooks[attendance]}`}>{attendanceNames[attendance]}</p>
          )}
        </>
      )}
      {missed && (
        <p className="text-sm break-words">
          Học bù cho buổi {showDate(missed.date)}, {missed.class_name}
        </p>
      )}
      {makeup && makeup.status !== 'ABSENT' && makeup.status !== 'EXCUSED' && (
        <p className="text-sm break-words">
          Học bù {makeup.start_time} ngày {showDate(makeup.date)}, {makeup.class_name}
        </p>
      )}
    </Card>
  )
}

export function ChildTuitionPage() {
  const { organizationId: id, studentId } = useChild()
  const tuition = useQuery({
    queryKey: ['child-tuition', id, studentId],
    queryFn: ({ signal }) => getChildTuition(id, studentId, signal),
    // Not kept after leaving: nobody may pay by an old code while a new one loads.
    gcTime: 0,
  })
  if (tuition.isPending) return <Loading />
  // Nor next to an error.
  if (tuition.isError) return <LoadError error={tuition.error} retry={() => void tuition.refetch()} />

  const { owed, overdue, credit, pending, account, statements, packages, payments, refunds } = tuition.data
  return (
    <>
      <section className="space-y-1">
        <p className="text-xl font-bold">
          {owed > 0 ? `Còn phải đóng ${money(owed)}` : 'Không còn khoản nào phải đóng'}
        </p>
        {overdue > 0 && <p className="font-medium text-red-700">Quá hạn {money(overdue)}</p>}
        {credit > 0 && <p>Số dư của em ở trung tâm: {money(credit)}</p>}
      </section>
      {pending > 0 && (
        <p className="rounded-lg bg-amber-50 p-3 text-amber-950">
          Trung tâm đã ghi {money(pending)} và đang chờ xác nhận, nên chưa trừ vào số phải đóng.
        </p>
      )}
      {statements.length > 0 && (
        <ul className="space-y-3">
          {statements.map((statement) => (
            <li key={statement.id}>
              <Statement statement={statement} account={account} />
            </li>
          ))}
        </ul>
      )}
      {packages.length > 0 && (
        <section className="space-y-3">
          <h2 className="text-lg font-semibold">Gói buổi</h2>
          <ul className="space-y-3">
            {packages.map((found, at) => (
              <li key={at}>
                <Card>
                  <p className="font-semibold break-words">{found.class_name}</p>
                  <p>{describeSessionsLeft(found.sessions_left)}</p>
                </Card>
              </li>
            ))}
          </ul>
        </section>
      )}
      <section className="space-y-3">
        <h2 className="text-lg font-semibold">Các lần đóng tiền</h2>
        {payments.length === 0 && <p>Chưa có lần đóng nào.</p>}
        <ul className="space-y-3">
          {payments.map((payment) => (
            <li key={payment.id}>
              <Card>
                <div>
                  <p className="flex flex-wrap justify-between gap-x-3 font-semibold">
                    <span className={payment.status === 'REVERSED' ? 'line-through' : ''}>{money(payment.amount)}</span>
                    <span className={payment.status === 'CONFIRMED' ? 'text-brand' : 'text-amber-800'}>
                      {paymentStatusNames[payment.status]}
                    </span>
                  </p>
                  <p className="text-sm break-words text-slate-600">{describePayment(payment)}</p>
                </div>
              </Card>
            </li>
          ))}
        </ul>
      </section>
      {refunds.length > 0 && (
        <section className="space-y-3">
          <h2 className="text-lg font-semibold">Tiền trung tâm đã hoàn</h2>
          <ul className="space-y-3">
            {refunds.map((refund) => (
              <li key={refund.id}>
                <Card>
                  <div>
                    <p className="font-semibold">{money(refund.amount)}</p>
                    <p className="text-sm text-slate-600">{describeRefund(refund)}</p>
                  </div>
                </Card>
              </li>
            ))}
          </ul>
        </section>
      )}
    </>
  )
}

function Statement({ statement, account }: { statement: ChildStatement; account: ChildTuition['account'] }) {
  const { ref_code: code, owed, overdue, items, qr_png } = statement
  const image = `data:image/png;base64,${qr_png}`
  return (
    <Card>
      <div>
        <p className="font-semibold">Phiếu {code}</p>
        <p className={overdue > 0 ? 'font-medium text-red-700' : 'text-sm text-slate-600'}>
          {dueText(statement.due_on)}
          {overdue > 0 && `, quá hạn ${money(overdue)}`}
        </p>
      </div>
      <ul className="text-sm break-words text-slate-600">
        {items.map((item, at) => (
          <li key={at}>
            {item.name}: {money(item.amount)}
          </li>
        ))}
      </ul>
      {account ? (
        <>
          <figure className="space-y-1 text-center">
            <img
              src={image}
              alt={`Mã VietQR chuyển ${money(owed)}, nội dung ${code}`}
              className="mx-auto w-64 max-w-full"
            />
            <figcaption className="break-words">
              <span className="block text-xl font-bold">{money(owed)}</span>
              {account.bank_name} {account.account_number}, {account.account_holder}. Nội dung: {code}
            </figcaption>
          </figure>
          <a
            href={image}
            download={`hoc-phi-${code}.png`}
            className="inline-flex min-h-11 w-full items-center justify-center rounded-lg border border-slate-300 px-4 font-medium"
          >
            Tải ảnh QR
          </a>
          <p className="text-sm text-slate-600">
            Trả bằng điện thoại này: tải ảnh, rồi chọn ảnh trong phần quét QR của app ngân hàng. Trung tâm xác nhận xong
            thì số phải đóng mới giảm.
          </p>
        </>
      ) : (
        <p>Trung tâm chưa có mã chuyển khoản ở đây. Hãy hỏi trung tâm cách đóng.</p>
      )}
    </Card>
  )
}
