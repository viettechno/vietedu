import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Link } from 'react-router-dom'
import { listClasses, type ClassSummary } from '../api/client'
import { showSlot } from '../lib/classes'
import { useOrganization } from '../lib/organization'
import { LinkButton, Loading, LoadError, Page, TextLink } from '../ui'

export function ClassesPage() {
  const { organization_id: id, permissions } = useOrganization()
  const [ended, setEnded] = useState(false)
  const classes = useQuery({
    queryKey: ['classes', id, ended],
    queryFn: ({ signal }) => listClasses(id, ended, signal),
  })
  const canManage = permissions.includes('class.manage')

  return (
    <Page title="Lớp học">
      {canManage && (
        <div className="grid grid-cols-2 gap-3">
          <LinkButton to="them">Tạo lớp</LinkButton>
          <LinkButton to="nhap-excel" look="plain">
            Nhập từ Excel
          </LinkButton>
        </div>
      )}
      <div className="flex flex-wrap gap-2" role="group" aria-label="Lọc">
        {[false, true].map((value) => (
          <button
            key={String(value)}
            type="button"
            aria-pressed={ended === value}
            onClick={() => setEnded(value)}
            className="min-h-11 rounded-full border border-slate-300 px-4 font-medium aria-pressed:border-brand aria-pressed:bg-teal-50 aria-pressed:text-brand-dark"
          >
            {value ? 'Đã kết thúc' : 'Đang mở'}
          </button>
        ))}
      </div>
      {classes.isPending && <Loading />}
      {classes.error && <LoadError error={classes.error} retry={() => void classes.refetch()} />}
      {classes.data?.length === 0 && <p>{emptyText(ended, canManage, permissions.includes('class.view'))}</p>}
      <ul className="space-y-3">
        {classes.data?.map((found) => (
          <ClassCard key={found.id} found={found} />
        ))}
      </ul>
      <TextLink to={`/noi-day/${id}`}>Quay lại</TextLink>
    </Page>
  )
}

function emptyText(ended: boolean, canManage: boolean, seesAll: boolean) {
  if (ended) return 'Chưa có lớp nào kết thúc.'
  if (!seesAll) return 'Bạn chưa được xếp dạy lớp nào.'
  return canManage ? 'Chưa có lớp. Tạo lớp rồi thêm học sinh vào.' : 'Chưa có lớp.'
}

function ClassCard({ found }: { found: ClassSummary }) {
  return (
    <li>
      <Link to={found.id} className="block space-y-1 rounded-xl border border-slate-300 p-4 hover:bg-slate-50">
        <span className="flex flex-wrap items-baseline justify-between gap-x-3">
          <span className="font-semibold break-words">{found.name}</span>
          <span className="text-sm text-slate-600">{found.students} học sinh</span>
        </span>
        {found.teachers.length > 0 && (
          <span className="block text-sm break-words text-slate-600">
            {found.teachers.map((teacher) => teacher.display_name).join(', ')}
          </span>
        )}
        {found.schedule.map((slot, index) => (
          <span key={index} className="block text-sm text-slate-600">
            {showSlot(slot)}
          </span>
        ))}
        {found.pending > 0 && (
          <span className="inline-block rounded-full bg-amber-100 px-2.5 py-0.5 text-sm font-medium text-amber-950">
            {found.pending} em chờ duyệt
          </span>
        )}
      </Link>
    </li>
  )
}
