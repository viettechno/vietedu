import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Link } from 'react-router-dom'
import { useSettled } from '../../src/lib/useSettled'
import { Field, Loading, LoadError, Page } from '../../src/ui'
import { listOrganizations } from '../client'
import { kindNames } from '../messages'
import { useCan, useMe } from '../session'
import { AccessCards } from '../ui'

export function OrganizationsPage() {
  const me = useMe().data
  const can = useCan()

  if (!me) return null

  return (
    <Page title="Trung tâm">
      <AccessCards accesses={me.accesses} />
      {can('organization.view', 'organization.suspend') ? (
        <OrganizationSearch />
      ) : (
        <p>Tài khoản của bạn chưa được xem danh sách trung tâm. Nhờ quản trị viên thêm bạn vào nhóm phù hợp.</p>
      )}
    </Page>
  )
}

function OrganizationSearch() {
  const [text, setText] = useState('')
  const q = useSettled(text.trim())
  const found = useQuery({
    queryKey: ['organizations', q],
    queryFn: ({ signal }) => listOrganizations(q, signal),
    placeholderData: keepPreviousData,
  })

  return (
    <>
      <Field
        label="Tìm theo tên"
        name="q"
        type="search"
        autoComplete="off"
        value={text}
        onChange={(event) => setText(event.target.value)}
      />
      {found.isPending && <Loading />}
      {found.isError && <LoadError error={found.error} retry={() => void found.refetch()} />}
      {found.data && (
        <>
          <p className="text-sm text-slate-600" role="status">
            {found.data.total === 0
              ? 'Không có nơi nào khớp.'
              : found.data.total > found.data.organizations.length
                ? `Có ${found.data.total} nơi, đang hiện ${found.data.organizations.length} nơi đầu. Gõ tên để tìm.`
                : `Có ${found.data.total} nơi.`}
          </p>
          <ul className="divide-y divide-slate-200">
            {found.data.organizations.map((one) => (
              <li key={one.id}>
                <Link
                  to={`/trung-tam/${one.id}`}
                  className="flex min-h-14 items-center justify-between gap-3 py-2 hover:bg-slate-50"
                >
                  <span className="min-w-0">
                    <span className="block font-semibold break-words">{one.name}</span>
                    <span className="block text-sm text-slate-600">{kindNames[one.kind]}</span>
                  </span>
                  {one.suspended_at && <span className="font-medium text-red-700">Đang tạm khóa</span>}
                </Link>
              </li>
            ))}
          </ul>
        </>
      )}
    </>
  )
}
