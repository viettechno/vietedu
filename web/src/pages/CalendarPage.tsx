import { keepPreviousData, useMutation, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { cancelSession, listClasses, listSessions, moveSession, type Session, type SessionTime } from '../api/client'
import { readSessionTime, sessionTimeFields, useRefreshClasses } from '../lib/classes'
import { addDays, isDate, mondayOf, showTime, weekdayNames, weekdayOf } from '../lib/dates'
import { onSubmit } from '../lib/forms'
import { useOrganization } from '../lib/organization'
import { showDate, today } from '../lib/students'
import {
  Button,
  Card,
  ErrorNote,
  Field,
  LinkButton,
  Loading,
  LoadError,
  Page,
  SaveButtons,
  Select,
  TextLink,
} from '../ui'
import { SessionTimeFields } from '../ui/classes'

export function CalendarPage() {
  const { organization_id: id, permissions } = useOrganization()
  const [search, setSearch] = useSearchParams()
  const [editing, setEditing] = useState<Session | null>(null)
  const asked = search.get('tuan') ?? ''
  const monday = mondayOf(isDate(asked) ? asked : today())
  const sunday = addDays(monday, 6)
  const classId = search.get('lop') ?? ''
  const go = (week: string, lop: string) => {
    const next = new URLSearchParams()
    if (week !== mondayOf(today())) next.set('tuan', week)
    if (lop) next.set('lop', lop)
    setSearch(next, { replace: true })
  }

  const sessions = useQuery({
    queryKey: ['sessions', id, monday, classId],
    queryFn: ({ signal }) => listSessions(id, monday, sunday, classId, signal),
    placeholderData: keepPreviousData,
  })
  const classes = useQuery({
    queryKey: ['classes', id, false],
    queryFn: ({ signal }) => listClasses(id, false, signal),
  })

  if (editing) return <EditSession session={editing} close={() => setEditing(null)} />

  const days = [...new Set(sessions.data?.map((session) => session.date))]
  return (
    <Page title="Lịch học">
      <div className="space-y-3">
        <div className="flex items-center justify-between gap-2">
          <Button look="plain" aria-label="Tuần trước" onClick={() => go(addDays(monday, -7), classId)}>
            ‹
          </Button>
          <p className="text-center font-medium" aria-live="polite">
            {showDate(monday).slice(0, 5)} đến {showDate(sunday)}
          </p>
          <Button look="plain" aria-label="Tuần sau" onClick={() => go(addDays(monday, 7), classId)}>
            ›
          </Button>
        </div>
        {monday !== mondayOf(today()) && (
          <Button look="plain" className="w-full" onClick={() => go(mondayOf(today()), classId)}>
            Về tuần này
          </Button>
        )}
        <Select label="Lớp" id="class" value={classId} onChange={(event) => go(monday, event.target.value)}>
          <option value="">Mọi lớp</option>
          {/* The class can have ended, or the list may not be here yet. */}
          {classId && !classes.data?.some((found) => found.id === classId) && (
            <option value={classId}>{sessions.data?.[0]?.class_name ?? 'Lớp đang chọn'}</option>
          )}
          {classes.data?.map((found) => (
            <option key={found.id} value={found.id}>
              {found.name}
            </option>
          ))}
        </Select>
      </div>
      {sessions.isPending && <Loading />}
      {sessions.error && <LoadError error={sessions.error} retry={() => void sessions.refetch()} />}
      {sessions.data && !sessions.error && (
        <div className={sessions.isPlaceholderData ? 'space-y-5 opacity-60' : 'space-y-5'}>
          {sessions.data.length === 0 && <p>Tuần này không có buổi học.</p>}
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
                      <SessionCard
                        session={session}
                        edit={permissions.includes('class.manage') ? () => setEditing(session) : undefined}
                      />
                    </li>
                  ))}
              </ul>
            </section>
          ))}
        </div>
      )}
      <TextLink to={`/noi-day/${id}`}>Quay lại</TextLink>
    </Page>
  )
}

function SessionCard({ session, edit }: { session: Session; edit?: () => void }) {
  const { organization_id: id, permissions } = useOrganization()
  const canceled = session.status === 'CANCELLED'
  const time = showTime(session.start_time, session.duration_minutes)
  const canMark = permissions.includes('attendance.mark_own')
  const hasAttendance = !canceled && session.date <= today() && (canMark || permissions.includes('attendance.view'))
  return (
    <Card>
      <div>
        <p className={canceled ? 'text-slate-600 line-through' : 'font-semibold'}>{time}</p>
        <Link
          to={`/noi-day/${id}/lop/${session.class_id}`}
          className="flex min-h-11 items-center font-medium break-words text-brand underline"
        >
          {session.class_name}
        </Link>
        {session.teachers.length > 0 && (
          <p className="text-sm break-words text-slate-600">{session.teachers.join(', ')}</p>
        )}
      </div>
      {session.planned_date !== session.date && !canceled && (
        <p className="text-sm">Dời từ {showDate(session.planned_date)}</p>
      )}
      {canceled && <p className="rounded-lg bg-red-50 p-3 break-words text-red-900">Đã hủy: {session.cancel_reason}</p>}
      {session.unmarked > 0 ? (
        <p className="rounded-lg bg-amber-50 p-3 text-amber-950">Còn {session.unmarked} em chưa điểm danh</p>
      ) : (
        session.status === 'COMPLETED' && <p className="text-sm text-teal-800">Đã điểm danh</p>
      )}
      {hasAttendance && (
        <LinkButton
          to={`/noi-day/${id}/lich/${session.id}/diem-danh`}
          look={canMark && session.status === 'SCHEDULED' ? 'primary' : 'plain'}
          className="w-full"
          aria-label={`${canMark ? 'Điểm danh' : 'Xem điểm danh'}: ${session.class_name}, ${time}`}
        >
          {canMark ? 'Điểm danh' : 'Xem điểm danh'}
        </LinkButton>
      )}
      {canceled && !session.retired && canMark && (
        <LinkButton
          to={`/noi-day/${id}/lich/${session.id}/diem-danh`}
          look="plain"
          className="w-full"
          aria-label={`Xếp học bù: ${session.class_name}, ${time}`}
        >
          Xếp học bù
        </LinkButton>
      )}
      {edit && session.status === 'SCHEDULED' && (
        <Button look="plain" aria-label={`Dời hoặc hủy: ${session.class_name}, ${time}`} onClick={edit}>
          Dời hoặc hủy
        </Button>
      )}
    </Card>
  )
}

function EditSession({ session, close }: { session: Session; close: () => void }) {
  const { organization_id: id } = useOrganization()
  const refresh = useRefreshClasses()
  const onSuccess = async () => {
    await refresh()
    close()
  }
  const move = useMutation({ mutationFn: (body: SessionTime) => moveSession(id, session.id, body), onSuccess })
  const cancel = useMutation({ mutationFn: (reason: string) => cancelSession(id, session.id, { reason }), onSuccess })
  return (
    <Page title="Dời hoặc hủy buổi">
      <p>
        Lớp {session.class_name}, {weekdayNames[weekdayOf(session.date) - 1]} {showDate(session.date)},{' '}
        {showTime(session.start_time, session.duration_minutes)}.
      </p>
      <form className="space-y-4" onSubmit={onSubmit((value) => move.mutate(readSessionTime(value)))}>
        <h2 className="text-lg font-semibold">Dời sang</h2>
        <SessionTimeFields time={session} error={move.error} />
        <ErrorNote error={move.error} fields={sessionTimeFields} />
        <SaveButtons busy={move.isPending} close={close} back="Quay lại" />
      </form>
      <form
        className="space-y-4 border-t border-slate-200 pt-5"
        onSubmit={onSubmit((value) => cancel.mutate(value('reason')))}
      >
        <h2 className="text-lg font-semibold">Hủy buổi này</h2>
        <Field
          label="Lý do hủy"
          name="reason"
          autoComplete="off"
          required
          maxLength={200}
          hint="Ví dụ: nghỉ Tết. Đã hủy thì không lấy lại được, chỉ thêm được buổi khác."
          error={cancel.error}
        />
        <ErrorNote error={cancel.error} fields={['reason']} />
        <Button type="submit" look="danger" busy={cancel.isPending}>
          Hủy buổi học
        </Button>
      </form>
    </Page>
  )
}
