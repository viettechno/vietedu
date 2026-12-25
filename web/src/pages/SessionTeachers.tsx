import { useMutation, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import {
  getClassOptions,
  listSessions,
  setSessionTeachers,
  type ClassOptions,
  type Session,
  type TeacherInput,
} from '../api/client'
import { chosenTeachers, overlaps, useRefreshClasses } from '../lib/classes'
import { showTime, weekdayNames, weekdayOf } from '../lib/dates'
import { onSubmit } from '../lib/forms'
import { useOrganization } from '../lib/organization'
import { showDate } from '../lib/students'
import { ErrorNote, Loading, LoadError, Notice, Page, SaveButtons } from '../ui'
import { TeachersEditor } from '../ui/classes'

/** Chooses who teaches one lesson. The class keeps its teachers. */
export function SessionTeachers({ session, close }: { session: Session; close: () => void }) {
  const { organization_id: id } = useOrganization()
  const options = useQuery({
    queryKey: ['class-options', id],
    queryFn: ({ signal }) => getClassOptions(id, signal),
  })
  return (
    <Page title="Đổi người dạy buổi này">
      <p>
        Lớp {session.class_name}, {weekdayNames[weekdayOf(session.date) - 1]} {showDate(session.date)},{' '}
        {showTime(session.start_time, session.duration_minutes)}.
      </p>
      <p>
        Chỉ đổi riêng buổi này, người dạy của lớp giữ nguyên. Người dạy thay xem được danh sách và điểm danh buổi này,
        không xem được trang lớp hay liên hệ của phụ huynh.
      </p>
      {options.isPending && <Loading />}
      {!options.data && options.error && <LoadError error={options.error} retry={() => void options.refetch()} />}
      {options.data && <TeachersForm session={session} options={options.data} close={close} />}
    </Page>
  )
}

function TeachersForm({ session, options, close }: { session: Session; options: ClassOptions; close: () => void }) {
  const { organization_id: id } = useOrganization()
  const refresh = useRefreshClasses()
  const [teachers, setTeachers] = useState<TeacherInput[]>(
    session.teachers.length > 0
      ? session.teachers.map(({ membership_id, role }) => ({ membership_id, role }))
      : [{ membership_id: '', role: 'MAIN' }],
  )
  const save = useMutation({
    mutationFn: (chosen: TeacherInput[]) => setSessionTeachers(id, session.id, { teachers: chosen }),
    onSuccess: async () => {
      await refresh()
      close()
    },
  })
  // Only for the warning below, so it does not hold up the form or report an error.
  const sameDay = useQuery({
    queryKey: ['sessions', id, session.date, 'day'],
    queryFn: ({ signal }) => listSessions(id, session.date, session.date, '', signal),
  })
  const left = session.teachers
    .filter((teacher) => !options.teachers.some((other) => other.membership_id === teacher.membership_id))
    .map((teacher) => ({ ...teacher, display_name: `${teacher.display_name} (đã ngừng làm việc)` }))
  const chosen = chosenTeachers(teachers)
  const clashes = (sameDay.data ?? [])
    .filter((other) => other.id !== session.id && other.status !== 'CANCELLED' && overlaps(other, session))
    .flatMap((other) =>
      other.teachers
        .filter((teacher) => chosen.some((one) => one.membership_id === teacher.membership_id))
        .map((teacher) => ({ other, teacher })),
    )
  return (
    <form className="space-y-4" onSubmit={onSubmit(() => save.mutate(chosen))}>
      <TeachersEditor value={teachers} onChange={setTeachers} people={[...options.teachers, ...left]} />
      {clashes.map(({ other, teacher }) => (
        <Notice key={other.id + teacher.membership_id}>
          {teacher.display_name} đã có buổi {showTime(other.start_time, other.duration_minutes)} của lớp{' '}
          {other.class_name} cùng ngày. Bạn vẫn lưu được.
        </Notice>
      ))}
      {chosen.length === 0 && <p>Không chọn ai thì buổi này do người dạy của lớp dạy.</p>}
      <ErrorNote error={save.error} />
      <SaveButtons busy={save.isPending} close={close} back="Quay lại" />
    </form>
  )
}
