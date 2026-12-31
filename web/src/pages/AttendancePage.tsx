import { useEffect, useState, type ReactNode } from 'react'
import { useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { ApiError, type Attendance, type AttendanceSheet, type AttendanceStatus, type Session } from '../api/client'
import { choices, statusNames, useAttendance, useMakeup } from '../lib/attendance'
import { mondayOf, showTime, weekdayNames, weekdayOf } from '../lib/dates'
import { onSubmit } from '../lib/forms'
import { useOrganization } from '../lib/organization'
import { showDate, today } from '../lib/students'
import { money } from '../lib/tuition'
import { Button, ErrorNote, Field, Loading, LoadError, More, Notice, Page, TextLink } from '../ui'
import { ConsentBadge } from '../ui/students'
import { OverdueBadge } from '../ui/tuition'
import { MakeupPicker } from './MakeupPicker'

const chosenLooks: Record<(typeof choices)[number], string> = {
  PRESENT: 'aria-pressed:border-teal-700 aria-pressed:bg-teal-700 aria-pressed:text-white',
  LATE: 'aria-pressed:border-amber-300 aria-pressed:bg-amber-300 aria-pressed:text-amber-950',
  ABSENT: 'aria-pressed:border-red-700 aria-pressed:bg-red-700 aria-pressed:text-white',
  EXCUSED: 'aria-pressed:border-slate-700 aria-pressed:bg-slate-700 aria-pressed:text-white',
}

export function AttendancePage() {
  const { organization_id: id } = useOrganization()
  const { sessionId = '' } = useParams()
  const { sheet, save, mark, changed, statusOf, needsReason } = useAttendance(sessionId)
  const navigate = useNavigate()
  // From the list of who is owed a makeup, straight to choosing one and back.
  const asked = useSearchParams()[0].get('bu') ?? ''
  const [booking, setBooking] = useState(asked)
  const unsaved = changed.length > 0

  useEffect(() => {
    if (!unsaved) return
    const warn = (event: BeforeUnloadEvent) => event.preventDefault()
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [unsaved])

  if (sheet.isPending) return <Loading />
  if (!sheet.data) return <LoadError error={sheet.error} retry={() => void sheet.refetch()} />

  const { session, students, can_mark: canMark, can_make_up: canMakeUp, corrections } = sheet.data
  const chosen = students.find((student) => student.student_id === booking)
  const close = () => (asked ? void navigate(`/noi-day/${id}/hoc-bu`, { replace: true }) : setBooking(''))
  if (chosen) return <MakeupPicker missed={session} student={chosen} close={close} />

  const canceled = session.status === 'CANCELLED'
  const unmarked = students.filter((student) => student.markable && statusOf(student) === 'NOT_MARKED')
  const overdue = students.filter((student) => student.overdue).length
  const back = `/noi-day/${id}/lich?tuan=${mondayOf(session.date)}`
  return (
    <Page title={`Điểm danh ${session.class_name}`}>
      <p>
        {weekdayNames[weekdayOf(session.date) - 1]} {showDate(session.date)},{' '}
        {showTime(session.start_time, session.duration_minutes)}
      </p>
      {canceled && (
        <p>
          Buổi này đã hủy nên không điểm danh.
          {canMakeUp && !session.retired && ' Bạn xếp các em học bù ở buổi của lớp khác được.'}
        </p>
      )}
      {!canceled && session.date > today() && <p>Tới ngày học mới điểm danh được.</p>}
      {overdue > 0 && <p>{overdue} em có học phí quá hạn. Vẫn điểm danh bình thường.</p>}
      {students.length === 0 && <p>Buổi này chưa có học sinh nào.</p>}
      {canMark && unmarked.length > 0 && (
        <Button look="plain" className="w-full" disabled={save.isPending} onClick={() => mark(unmarked, 'PRESENT')}>
          {unmarked.length === students.length ? 'Tất cả có mặt' : `${unmarked.length} em còn lại có mặt`}
        </Button>
      )}
      <ul className="space-y-3">
        {students.map((student) => (
          <li key={student.student_id}>
            <StudentRow
              student={student}
              status={statusOf(student)}
              mark={canMark && !save.isPending ? (status) => mark([student], status) : undefined}
              readOnly={!canMark}
              canceled={canceled}
            >
              <Makeup
                missed={session}
                student={student}
                canChange={canMakeUp}
                // What was tapped has to be saved first.
                book={statusOf(student) === student.status ? () => setBooking(student.student_id) : undefined}
              />
            </StudentRow>
          </li>
        ))}
      </ul>
      {canMark && (
        <form
          // Always in reach, however long the class is.
          className={unsaved || save.isSuccess ? 'sticky bottom-0 space-y-3 bg-white py-3' : 'space-y-3'}
          onSubmit={onSubmit((value) => save.mutate(value('reason')))}
        >
          {(needsReason || (save.error instanceof ApiError && save.error.field === 'reason')) && (
            <Field
              label="Lý do sửa"
              name="reason"
              autoComplete="off"
              required
              maxLength={200}
              hint="Buổi học đã xong, nên sửa điểm danh cần có lý do."
              error={save.error}
            />
          )}
          <ErrorNote error={save.error} fields={['reason']} />
          {save.isSuccess && !unsaved && <Notice>Đã lưu điểm danh.</Notice>}
          {unsaved && (
            <Button type="submit" className="w-full" busy={save.isPending}>
              Lưu điểm danh {changed.length} em
            </Button>
          )}
        </form>
      )}
      {corrections.length > 0 && <Corrections sheet={sheet.data} />}
      <TextLink to={back}>Về lịch học</TextLink>
    </Page>
  )
}

function StudentRow({
  student,
  status,
  mark,
  readOnly,
  canceled,
  children,
}: {
  student: Attendance
  status: AttendanceStatus
  mark?: (status: AttendanceStatus) => void
  readOnly: boolean
  canceled: boolean
  children: ReactNode
}) {
  const nameId = `student-${student.student_id}`
  return (
    <div className="space-y-3 rounded-xl border border-slate-300 p-4">
      <div className="space-y-1">
        <p id={nameId} className="font-semibold break-words">
          {student.full_name}
        </p>
        <p className="text-sm text-slate-600">
          {student.code}
          {student.marked_by && `, ${student.marked_by} điểm danh`}
        </p>
        {student.makeup_for && (
          <p className="text-sm break-words">
            Học bù cho buổi {showDate(student.makeup_for.date)} của lớp {student.makeup_for.class_name}
          </p>
        )}
        {student.consent !== 'GRANTED' && <ConsentBadge status={student.consent} />}
        {student.overdue && <Overdue student={student} />}
      </div>
      {canceled ? null : !student.markable && status === 'NOT_MARKED' ? (
        <p className="text-sm">Phụ huynh không cho dùng dữ liệu của em nên không điểm danh.</p>
      ) : readOnly || !student.markable ? (
        <p>{statusNames[status]}</p>
      ) : (
        <div role="group" aria-labelledby={nameId} className="grid grid-cols-4 gap-2">
          {choices.map((choice) => (
            <button
              key={choice}
              type="button"
              aria-pressed={status === choice}
              disabled={!mark}
              // A second tap takes the mark back.
              onClick={() => mark?.(status === choice ? 'NOT_MARKED' : choice)}
              className={`min-h-12 rounded-lg border border-slate-400 bg-white px-1 text-sm font-medium ${chosenLooks[choice]}`}
            >
              {statusNames[choice]}
            </button>
          ))}
        </div>
      )}
      {children}
    </div>
  )
}

/** A reminder only. Whoever may not see what is owed gets no amount and no link. */
function Overdue({ student }: { student: Attendance }) {
  const { organization_id: id } = useOrganization()
  if (student.overdue_amount === null) return <OverdueBadge />
  return (
    <div className="flex flex-wrap items-center gap-x-3">
      <OverdueBadge>{money(student.overdue_amount)}</OverdueBadge>
      <TextLink
        to={`/noi-day/${id}/hoc-sinh/${student.student_id}/thu-tien`}
        aria-label={`Xem khoản cần thu: ${student.full_name}`}
      >
        Xem khoản cần thu
      </TextLink>
    </div>
  )
}

/** Where a student makes up for the missed lesson, and the buttons to change that. */
function Makeup({
  missed,
  student,
  canChange,
  book,
}: {
  missed: Session
  student: Attendance
  canChange: boolean
  book?: () => void
}) {
  const cancel = useMakeup(missed.id, student)
  const { makeup } = student
  if (!student.missed) return null
  const waiting = makeup?.status === 'NOT_MARKED'
  const again = makeup?.status === 'ABSENT' || makeup?.status === 'EXCUSED'
  const refused = student.consent === 'DECLINED' || student.consent === 'WITHDRAWN'
  return (
    <div className="space-y-3">
      {makeup && (
        <p className="rounded-lg bg-slate-100 p-3 break-words">
          Học bù ở lớp {makeup.class_name}, {showDate(makeup.date)} lúc {makeup.start_time}
          {!waiting && `: ${statusNames[makeup.status].toLowerCase()}`}
        </p>
      )}
      <ErrorNote error={cancel.error} />
      {canChange && (
        <div className="flex flex-wrap gap-2">
          {book && !refused && (!makeup || waiting || again) && (
            <Button
              look="plain"
              aria-label={`${waiting ? 'Đổi buổi bù' : 'Xếp học bù'}: ${student.full_name}`}
              disabled={cancel.isPending}
              onClick={book}
            >
              {waiting ? 'Đổi buổi bù' : 'Xếp học bù'}
            </Button>
          )}
          {waiting && (
            <Button
              look="plain"
              aria-label={`Bỏ học bù: ${student.full_name}`}
              busy={cancel.isPending}
              onClick={() => cancel.mutate(null)}
            >
              Bỏ học bù
            </Button>
          )}
        </div>
      )}
    </div>
  )
}

const showMoment = new Intl.DateTimeFormat('vi-VN', {
  timeZone: 'Asia/Ho_Chi_Minh',
  hour: '2-digit',
  minute: '2-digit',
  day: '2-digit',
  month: '2-digit',
  year: 'numeric',
})

function Corrections({ sheet }: { sheet: AttendanceSheet }) {
  const names = new Map(sheet.students.map((student) => [student.student_id, student.full_name]))
  return (
    <More title={`Các lần sửa (${sheet.corrections.length})`}>
      <ul className="space-y-3">
        {sheet.corrections.map((change) => (
          <li key={`${change.student_id} ${change.changed_at}`} className="break-words">
            <p>
              {names.get(change.student_id) ?? 'Em không còn trong buổi này'}: {statusNames[change.old_status]} thành{' '}
              {statusNames[change.new_status].toLowerCase()}
            </p>
            <p className="text-sm text-slate-600">
              {change.changed_by}, {showMoment.format(new Date(change.changed_at))}
              {change.reason && `. Lý do: ${change.reason}`}
            </p>
          </li>
        ))}
      </ul>
    </More>
  )
}
