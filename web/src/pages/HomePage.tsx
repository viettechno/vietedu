import { useMutation } from '@tanstack/react-query'
import { Link, Navigate } from 'react-router-dom'
import { resendVerification } from '../api/client'
import { useMe } from '../api/session'
import { kindNames, roleNames } from '../lib/roles'
import { Button, ErrorNote, LinkButton, Notice, Page } from '../ui'

export function HomePage() {
  const { data: me } = useMe()
  if (!me) return null
  if (me.memberships.length === 0) return <Navigate to="/tao-moi" replace />

  return (
    <Page title={`Chào ${me.user.display_name}`}>
      {!me.user.email_verified && <VerifyReminder email={me.user.email} />}
      <h2 className="text-lg font-semibold">Nơi bạn làm việc</h2>
      <ul className="space-y-3">
        {me.memberships.map((m) => (
          <li key={m.organization_id}>
            <Link
              to={`/noi-day/${m.organization_id}`}
              className="flex min-h-16 items-center justify-between gap-3 rounded-xl border border-slate-300 p-4 hover:bg-slate-50"
            >
              <span className="min-w-0">
                <span className="block font-semibold break-words">{m.organization_name}</span>
                <span className="block text-sm text-slate-600">
                  {kindNames[m.organization_kind]} · {m.suspended ? 'Đang tạm khóa' : roleNames[m.role]}
                </span>
              </span>
              <span aria-hidden="true" className="text-xl text-slate-500">
                ›
              </span>
            </Link>
          </li>
        ))}
      </ul>
      <LinkButton to="/tao-moi" look="plain" className="w-full">
        Tạo thêm nơi dạy
      </LinkButton>
    </Page>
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
