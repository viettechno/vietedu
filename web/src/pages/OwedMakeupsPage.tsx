import type { OwedLesson, OwedMakeups } from '../api/client'
import { statusNames, useDismissDropped, useOwedMakeups } from '../lib/attendance'
import { useOrganization } from '../lib/organization'
import { showDate } from '../lib/students'
import { Button, Card, ErrorNote, LinkButton, Loading, LoadError, Page, TextLink } from '../ui'
import { ConsentBadge } from '../ui/students'

type Student = OwedMakeups['students'][number]

export function OwedMakeupsPage() {
  const { organization_id: id } = useOrganization()
  const owed = useOwedMakeups()
  return (
    <Page title="Học sinh còn nợ buổi bù">
      {owed.isPending && <Loading />}
      {owed.isError && !owed.data && <LoadError error={owed.error} retry={() => void owed.refetch()} />}
      {owed.data && (
        <>
          <p>
            Các em có buổi bị trung tâm hủy hoặc vắng có phép mà chưa học bù, từ {showDate(owed.data.since)}. Không gồm
            gói buổi, buổi có phép đã được giảm tiền, và buổi hủy mà lớp đã có buổi thêm.
          </p>
          {owed.data.students.length === 0 && <p>Không em nào còn nợ buổi bù.</p>}
          <ul className="space-y-3">
            {owed.data.students.map((student) => (
              <li key={student.student_id}>
                <Card>
                  <div className="space-y-1">
                    <h2 className="font-semibold break-words">{student.full_name}</h2>
                    <p className="text-sm text-slate-600">{student.code}</p>
                    {student.consent !== 'GRANTED' && <ConsentBadge status={student.consent} />}
                  </div>
                  <ul className="divide-y divide-slate-200">
                    {student.lessons.map((lesson) => (
                      <li key={lesson.session_id} className="space-y-3 py-3 first:pt-0 last:pb-0">
                        <Lesson student={student} lesson={lesson} />
                      </li>
                    ))}
                  </ul>
                </Card>
              </li>
            ))}
          </ul>
        </>
      )}
      <TextLink to={`/noi-day/${id}`}>Quay lại</TextLink>
    </Page>
  )
}

function Lesson({ student, lesson }: { student: Student; lesson: OwedLesson }) {
  const { organization_id: id, permissions } = useOrganization()
  const dismiss = useDismissDropped(lesson.session_id, student.student_id)
  const { dropped, makeup } = lesson
  const canChange = permissions.includes('attendance.mark_own')
  const refused = student.consent === 'DECLINED' || student.consent === 'WITHDRAWN'
  const what = `${student.full_name}, ${showDate(lesson.date)}`
  return (
    <>
      <p className="break-words">
        {showDate(lesson.date)}, lớp {lesson.class_name}:{' '}
        {lesson.canceled ? 'trung tâm hủy buổi' : statusNames[lesson.status].toLowerCase()}
      </p>
      {dropped && (
        <p className="rounded-lg bg-amber-50 p-3 break-words text-amber-950">
          Lượt bù ở lớp {dropped.class_name}, {showDate(dropped.date)} lúc {dropped.start_time} đã bị bỏ vì{' '}
          {dropped.canceled ? 'buổi đó bị hủy' : 'em đã vào học lớp đó'}.
        </p>
      )}
      {makeup && (
        <p className="text-sm break-words">
          Đã vắng buổi bù ở lớp {makeup.class_name}, {showDate(makeup.date)}.
        </p>
      )}
      <ErrorNote error={dismiss.error} />
      {canChange && (
        <div className="flex flex-wrap gap-2">
          {!refused && (
            <LinkButton
              to={`/noi-day/${id}/lich/${lesson.session_id}/diem-danh?bu=${student.student_id}`}
              look="plain"
              aria-label={`Xếp học bù: ${what}`}
            >
              Xếp học bù
            </LinkButton>
          )}
          {dropped && (
            <Button
              look="plain"
              aria-label={`Đã báo phụ huynh: ${what}`}
              busy={dismiss.isPending}
              onClick={() => dismiss.mutate(dropped.session_id)}
            >
              Đã báo phụ huynh
            </Button>
          )}
        </div>
      )}
    </>
  )
}
