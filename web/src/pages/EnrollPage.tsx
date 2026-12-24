import { keepPreviousData, useInfiniteQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { enrollStudents, listStudents, type Class, type StudentSummary } from '../api/client'
import { isOpen, useClass, useClassChange } from '../lib/classes'
import { onSubmit } from '../lib/forms'
import { useOrganization } from '../lib/organization'
import { showDate, today } from '../lib/students'
import { useSettled } from '../lib/useSettled'
import { Button, ErrorNote, Field, Loading, LoadError, Page, TextLink } from '../ui'

const most = 100

export function EnrollPage() {
  const { organization_id: id } = useOrganization()
  const { classId = '' } = useParams()
  const query = useClass(classId)
  return (
    <Page title={query.data ? `Thêm học sinh vào ${query.data.name}` : 'Thêm học sinh vào lớp'}>
      {query.isPending && <Loading />}
      {!query.data && query.error && <LoadError error={query.error} retry={() => void query.refetch()} />}
      {query.data && <EnrollForm opened={query.data} />}
      <TextLink to={`/noi-day/${id}/lop/${classId}`}>Quay lại lớp</TextLink>
    </Page>
  )
}

function EnrollForm({ opened }: { opened: Class }) {
  const { organization_id: id } = useOrganization()
  const navigate = useNavigate()
  const [text, setText] = useState('')
  // Kept by student, because a search takes the others off the page.
  const [chosen, setChosen] = useState<StudentSummary[]>([])
  const q = useSettled(text.trim())
  const students = useInfiniteQuery({
    queryKey: ['students', id, 'active', q],
    queryFn: ({ pageParam, signal }) => listStudents(id, { q, view: 'active' }, pageParam, signal),
    initialPageParam: 1,
    getNextPageParam: (last, pages) =>
      pages.reduce((count, page) => count + page.students.length, 0) < last.total && last.students.length > 0
        ? pages.length + 1
        : undefined,
    placeholderData: keepPreviousData,
  })
  const enroll = useClassChange(
    (organizationId, body: Parameters<typeof enrollStudents>[2]) => enrollStudents(organizationId, opened.id, body),
    () => void navigate(`/noi-day/${id}/lop/${opened.id}`, { replace: true }),
  )
  const inClass = new Set(opened.enrollments.filter(isOpen).map((enrollment) => enrollment.student_id))
  const found = students.data?.pages.flatMap((page) => page.students).filter((student) => !inClass.has(student.id))

  return (
    <form
      className="space-y-4"
      onSubmit={onSubmit((value) =>
        enroll.mutate({ student_ids: chosen.map((student) => student.id), starts_on: value('starts_on') }),
      )}
    >
      {opened.needs_approval && <p className="rounded-lg bg-slate-100 p-3">Lớp này cần duyệt sau khi thêm.</p>}
      <Field
        label="Học từ ngày"
        name="starts_on"
        type="date"
        required
        defaultValue={today()}
        hint="Dùng cho mọi em được chọn. Em vào từ ngày khác thì thêm riêng."
        error={enroll.error}
      />
      <input
        type="search"
        aria-label="Tìm học sinh"
        placeholder="Tên, mã hoặc số điện thoại phụ huynh"
        maxLength={100}
        value={text}
        onChange={(event) => setText(event.target.value)}
        // Enter searches, which happens anyway; it must not submit the form.
        onKeyDown={(event) => event.key === 'Enter' && event.preventDefault()}
        className="block min-h-11 w-full rounded-lg border border-slate-400 bg-white px-3 text-base"
      />
      {students.isPending && <Loading />}
      {students.error && <LoadError error={students.error} retry={() => void students.refetch()} />}
      {found?.length === 0 && !students.hasNextPage && (
        <p>{q ? 'Không tìm thấy em nào chưa ở trong lớp.' : 'Mọi học sinh đang học đều đã ở trong lớp này.'}</p>
      )}
      <ul className="divide-y divide-slate-200">
        {found?.map((student) => {
          const picked = chosen.some((other) => other.id === student.id)
          return (
            <li key={student.id}>
              <label className="flex min-h-14 cursor-pointer items-center gap-3 py-2">
                <input
                  type="checkbox"
                  checked={picked}
                  disabled={!picked && chosen.length >= most}
                  onChange={() =>
                    setChosen(picked ? chosen.filter((other) => other.id !== student.id) : [...chosen, student])
                  }
                  className="size-5 shrink-0 accent-brand"
                />
                <span className="min-w-0">
                  <span className="block font-medium break-words">{student.full_name}</span>
                  <span className="block text-sm text-slate-600">
                    {student.code}
                    {student.birth_date && ` · ${showDate(student.birth_date)}`}
                  </span>
                </span>
              </label>
            </li>
          )
        })}
      </ul>
      {students.hasNextPage && (
        <Button
          look="plain"
          className="w-full"
          busy={students.isFetchingNextPage}
          onClick={() => void students.fetchNextPage()}
        >
          Xem thêm
        </Button>
      )}
      <div className="sticky bottom-0 -mx-4 space-y-3 border-t border-slate-200 bg-white p-4">
        {chosen.length > 0 && (
          <p className="line-clamp-2 text-sm break-words text-slate-600">
            Đã chọn: {chosen.map((student) => student.full_name).join(', ')}
          </p>
        )}
        <ErrorNote error={enroll.error} fields={['starts_on']} />
        <Button type="submit" className="w-full" busy={enroll.isPending} disabled={chosen.length === 0}>
          {chosen.length === 0 ? 'Chọn học sinh để thêm' : `Thêm ${chosen.length} học sinh`}
        </Button>
      </div>
    </form>
  )
}
