import { useMutation, useQuery } from '@tanstack/react-query'
import { Link, Navigate } from 'react-router-dom'
import { listChildren, resendVerification, type ChildPlace } from '../api/client'
import { useMe } from '../api/session'
import { kindNames, roleNames } from '../lib/roles'
import { Button, ErrorNote, LinkButton, Loading, LoadError, Notice, Page, TextLink } from '../ui'

export function HomePage() {
  const { data: me } = useMe()
  const children = useQuery({ queryKey: ['children'], queryFn: ({ signal }) => listChildren(signal) })
  if (!me) return null

  const works = me.memberships.length > 0
  if (!works && children.isPending) return <Loading />
  if (!works && !children.data) return <LoadError error={children.error!} retry={() => void children.refetch()} />
  // An empty list may be old: they may have accepted a link in another tab.
  if (!works && children.data?.length === 0 && children.isFetching) return <Loading />
  if (!works && children.data?.length === 0) return <Navigate to="/tao-moi" replace />

  return (
    <Page title={`Chào ${me.user.display_name}`}>
      {!me.user.email_verified && <VerifyReminder email={me.user.email} />}
      {children.data && children.data.length > 0 && <Children places={children.data} />}
      {works && children.isError && !children.data && (
        <LoadError error={children.error} retry={() => void children.refetch()} />
      )}
      {works && (
        <>
          <h2 className="text-lg font-semibold">Nơi bạn làm việc</h2>
          <ul className="space-y-3">
            {me.memberships.map((m) => (
              <li key={m.organization_id}>
                <Row
                  to={`/noi-day/${m.organization_id}`}
                  name={m.organization_name}
                  note={`${kindNames[m.organization_kind]} · ${m.suspended ? 'Đang tạm khóa' : roleNames[m.role]}`}
                />
              </li>
            ))}
          </ul>
          <LinkButton to="/tao-moi" look="plain" className="w-full">
            Tạo thêm nơi dạy
          </LinkButton>
        </>
      )}
      {!works && <TextLink to="/tao-moi">Bạn cũng dạy học? Tạo nơi dạy của bạn</TextLink>}
    </Page>
  )
}

function Row({ to, name, note }: { to: string; name: string; note: string }) {
  return (
    <Link
      to={to}
      className="flex min-h-16 items-center justify-between gap-3 rounded-xl border border-slate-300 p-4 hover:bg-slate-50"
    >
      <span className="min-w-0">
        <span className="block font-semibold break-words">{name}</span>
        <span className="block text-sm break-words text-slate-600">{note}</span>
      </span>
      <span aria-hidden="true" className="text-xl text-slate-500">
        ›
      </span>
    </Link>
  )
}

function Children({ places }: { places: ChildPlace[] }) {
  return (
    <>
      <h2 className="text-lg font-semibold">Con của bạn</h2>
      <ul className="space-y-3">
        {places.map(({ organization_id: id, organization_name: name, suspended, students }) =>
          suspended ? (
            <li key={id} className="rounded-xl border border-slate-300 p-4 break-words text-slate-600">
              {name} đang tạm khóa nên chưa xem được.
            </li>
          ) : (
            students.map((child) => (
              <li key={`${id} ${child.student_id}`}>
                <Row to={`/con/${id}/${child.student_id}`} name={child.full_name} note={name} />
              </li>
            ))
          ),
        )}
      </ul>
    </>
  )
}

function VerifyReminder({ email }: { email: string }) {
  const resend = useMutation({ mutationFn: resendVerification })
  if (resend.isSuccess) return <Notice>Đã gửi link xác minh tới {email}. Nhớ xem cả mục thư rác.</Notice>
  return (
    <div className="space-y-3 rounded-lg bg-amber-50 p-3 text-amber-950">
      <p>
        Hãy xác minh <strong className="wrap-anywhere">{email}</strong> để lấy lại được mật khẩu khi quên. Chưa thấy
        email có link thì bấm gửi lại.
      </p>
      <ErrorNote error={resend.error} />
      <Button look="plain" busy={resend.isPending} onClick={() => resend.mutate()}>
        Gửi lại link
      </Button>
    </div>
  )
}
