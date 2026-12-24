import { keepPreviousData, useInfiniteQuery } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { Link, useLocation, useNavigate } from 'react-router-dom'
import { listStudents, type StudentFilter, type StudentSummary } from '../api/client'
import { useOrganization } from '../lib/organization'
import { relationNames } from '../lib/students'
import { Button, LinkButton, Loading, LoadError, Page, TextLink } from '../ui'
import { ConsentBadge } from '../ui/students'

const views: { view: StudentFilter['view']; name: string }[] = [
  { view: 'active', name: 'Đang học' },
  { view: 'missing', name: 'Cần xin đồng ý' },
  { view: 'archived', name: 'Đã ngừng' },
]

/** The text once typing pauses. */
function useSettled(text: string) {
  const [settled, setSettled] = useState(text)
  useEffect(() => {
    const timer = setTimeout(() => setSettled(text), 300)
    return () => clearTimeout(timer)
  }, [text])
  return settled
}

export function StudentsPage() {
  const { organization_id: id, permissions } = useOrganization()
  const location = useLocation()
  const navigate = useNavigate()
  // Kept in the history entry, not in the address: coming back from a student
  // finds the same list, and names do not end up in shared links.
  const [filter, setFilter] = useState<StudentFilter>(
    (location.state as { filter?: StudentFilter } | null)?.filter ?? { q: '', view: 'active' },
  )
  const change = (part: Partial<StudentFilter>) => {
    const next = { ...filter, ...part }
    setFilter(next)
    void navigate('.', { replace: true, state: { filter: next } })
  }
  const q = useSettled(filter.q.trim())
  const students = useInfiniteQuery({
    queryKey: ['students', id, filter.view, q],
    queryFn: ({ pageParam, signal }) => listStudents(id, { q, view: filter.view }, pageParam, signal),
    initialPageParam: 1,
    getNextPageParam: (last, pages) =>
      pages.reduce((count, page) => count + page.students.length, 0) < last.total && last.students.length > 0
        ? pages.length + 1
        : undefined,
    placeholderData: keepPreviousData,
  })
  const first = students.data?.pages[0]
  const canManage = permissions.includes('student.manage')

  return (
    <Page title="Học sinh">
      {canManage && (
        <div className="grid grid-cols-2 gap-3">
          <LinkButton to="them">Thêm học sinh</LinkButton>
          <LinkButton to="nhap-excel" look="plain">
            Nhập từ Excel
          </LinkButton>
        </div>
      )}
      <input
        type="search"
        aria-label="Tìm học sinh"
        placeholder="Tên, mã hoặc số điện thoại phụ huynh"
        maxLength={100}
        value={filter.q}
        onChange={(event) => change({ q: event.target.value })}
        className="block min-h-11 w-full rounded-lg border border-slate-400 bg-white px-3 text-base"
      />
      <div className="flex flex-wrap gap-2" role="group" aria-label="Lọc">
        {views.map(({ view, name }) => (
          <button
            key={view}
            type="button"
            aria-pressed={filter.view === view}
            onClick={() => change({ view })}
            className="min-h-11 rounded-full border border-slate-300 px-4 font-medium aria-pressed:border-brand aria-pressed:bg-teal-50 aria-pressed:text-brand-dark"
          >
            {name}
            {view === 'missing' && first && first.missing_consent > 0 && ` (${first.missing_consent})`}
          </button>
        ))}
      </div>
      {students.isPending && <Loading />}
      {students.error && <LoadError error={students.error} retry={() => void students.refetch()} />}
      {students.data && first && (
        <div className={students.isPlaceholderData ? 'space-y-3 opacity-60' : 'space-y-3'}>
          {first.total === 0 ? (
            <p>{emptyText(q, filter.view, canManage, permissions.includes('student.view'))}</p>
          ) : (
            <p className="text-sm text-slate-600">{first.total} học sinh</p>
          )}
          <ul className="space-y-3">
            {students.data.pages
              .flatMap((page) => page.students)
              .map((student) => (
                <StudentCard key={student.id} student={student} />
              ))}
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
        </div>
      )}
      <TextLink to={`/noi-day/${id}`}>Quay lại</TextLink>
    </Page>
  )
}

function emptyText(q: string, view: StudentFilter['view'], canManage: boolean, seesAll: boolean) {
  if (q) return 'Không tìm thấy học sinh nào.'
  if (view === 'missing') return 'Mọi học sinh đang học đều đã có đồng ý của phụ huynh.'
  if (view === 'archived') return 'Chưa có học sinh nào ngừng học.'
  if (!seesAll) return 'Bạn chưa được xếp lớp nào có học sinh.'
  return canManage ? 'Chưa có học sinh. Thêm từng em, hoặc nhập cả danh sách từ Excel.' : 'Chưa có học sinh.'
}

function StudentCard({ student }: { student: StudentSummary }) {
  return (
    <li>
      <Link to={student.id} className="block space-y-1 rounded-xl border border-slate-300 p-4 hover:bg-slate-50">
        <span className="flex flex-wrap items-baseline justify-between gap-x-3">
          <span className="font-semibold break-words">{student.full_name}</span>
          <span className="text-sm text-slate-600">{student.code}</span>
        </span>
        {student.guardians.map((guardian) => (
          <span key={guardian.id} className="block text-sm wrap-anywhere text-slate-600">
            {relationNames[guardian.relation]}: {guardian.full_name}, {guardian.phone || guardian.email}
          </span>
        ))}
        {student.consent !== 'GRANTED' && <ConsentBadge status={student.consent} />}
      </Link>
    </li>
  )
}
