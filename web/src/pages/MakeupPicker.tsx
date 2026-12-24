import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { listSessions, type Attendance, type Session } from '../api/client'
import { countingMakeup, useMakeup } from '../lib/attendance'
import { addDays, showTime, weekdayNames, weekdayOf } from '../lib/dates'
import { useOrganization } from '../lib/organization'
import { showDate, today } from '../lib/students'
import { Button, ErrorNote, Loading, LoadError, Notice, Page } from '../ui'

/** Chooses the lesson of another class in which a student makes up for a missed one. */
export function MakeupPicker({ missed, student, close }: { missed: Session; student: Attendance; close: () => void }) {
  const { organization_id: id } = useOrganization()
  const [from, setFrom] = useState(today())
  const to = addDays(from, 6)
  const sessions = useQuery({
    queryKey: ['sessions', id, from, ''],
    queryFn: ({ signal }) => listSessions(id, from, to, '', signal),
    placeholderData: keepPreviousData,
  })
  const book = useMakeup(missed.id, student)
  // A colleague can book one while this page is open: never replace that unseen.
  const current = countingMakeup(student)
  const [seen, setSeen] = useState(current)
  const surprise = current !== seen && !book.isPending && !book.isSuccess
  const open = sessions.data?.filter(
    (session) => session.status !== 'CANCELLED' && session.class_visible && session.class_id !== missed.class_id,
  )
  if (surprise)
    return (
      <Page title={`Xếp học bù cho ${student.full_name}`}>
        <Notice>
          {current && student.makeup
            ? `Em vừa được người khác xếp học bù ở lớp ${student.makeup.class_name}, ${showDate(student.makeup.date)} lúc ${student.makeup.start_time}.`
            : 'Lượt học bù của em vừa được người khác bỏ.'}
        </Notice>
        <Button look="plain" className="w-full" onClick={() => setSeen(current)}>
          Vẫn chọn buổi khác
        </Button>
        <Button className="w-full" onClick={close}>
          Quay lại
        </Button>
      </Page>
    )
  return (
    <Page title={`Xếp học bù cho ${student.full_name}`}>
      <p>
        Bù cho buổi {showDate(missed.date)} của lớp {missed.class_name}. Chọn buổi em sẽ đến học.
      </p>
      <div className="flex items-center justify-between gap-2">
        <Button look="plain" aria-label="7 ngày trước" onClick={() => setFrom(addDays(from, -7))}>
          ‹
        </Button>
        <p className="text-center font-medium" aria-live="polite">
          {showDate(from).slice(0, 5)} đến {showDate(to)}
        </p>
        <Button look="plain" aria-label="7 ngày sau" onClick={() => setFrom(addDays(from, 7))}>
          ›
        </Button>
      </div>
      <ErrorNote error={book.error} />
      {sessions.isPending && <Loading />}
      {sessions.error && <LoadError error={sessions.error} retry={() => void sessions.refetch()} />}
      {open && !sessions.error && (
        <ul className={sessions.isPlaceholderData ? 'space-y-3 opacity-60' : 'space-y-3'}>
          {open.length === 0 && <li>Không có buổi nào của lớp khác trong 7 ngày này.</li>}
          {open.map((session) => (
            <li key={session.id}>
              <button
                type="button"
                disabled={book.isPending || sessions.isPlaceholderData || session.id === student.makeup?.session_id}
                onClick={() => book.mutate(session.id, { onSuccess: close })}
                className="block min-h-14 w-full rounded-xl border border-slate-300 p-4 text-left break-words"
              >
                <span className="block font-semibold">{session.class_name}</span>
                <span className="block">
                  {weekdayNames[weekdayOf(session.date) - 1]} {showDate(session.date).slice(0, 5)},{' '}
                  {showTime(session.start_time, session.duration_minutes)}
                </span>
                {session.id === student.makeup?.session_id && (
                  <span className="block text-sm text-slate-600">Đã xếp em vào buổi này</span>
                )}
              </button>
            </li>
          ))}
        </ul>
      )}
      <Button look="plain" className="w-full" onClick={close}>
        Quay lại
      </Button>
    </Page>
  )
}
