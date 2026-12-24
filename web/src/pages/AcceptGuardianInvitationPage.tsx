import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useLocation, useNavigate } from 'react-router-dom'
import { acceptGuardianInvitation, ApiError, lookupGuardianInvitation } from '../api/client'
import { useLogout, useMe } from '../api/session'
import { onSubmit } from '../lib/forms'
import { Button, ErrorNote, Field, LinkButton, Loading, LoadError, Page, TextLink } from '../ui'

export function AcceptGuardianInvitationPage() {
  const token = useLocation().hash.slice(1)
  const me = useMe()
  const invitation = useQuery({
    queryKey: ['invitation', 'guardian', token],
    queryFn: ({ signal }) => lookupGuardianInvitation({ token }, signal),
    // Once accepted the link is spent: looking again would show an error over the welcome.
    staleTime: Infinity,
  })

  if (invitation.isError) {
    const spent = invitation.error instanceof ApiError && invitation.error.code === 'link_invalid'
    if (!spent) return <LoadError error={invitation.error} retry={() => void invitation.refetch()} />
    return (
      <Page title="Link mời không còn dùng được">
        <p>Link đã hết hạn, đã được dùng hoặc đã bị hủy. Nếu bạn đã nhận rồi thì chỉ cần đăng nhập.</p>
        <p>Nếu chưa, hãy xin trung tâm gửi link mới.</p>
        <TextLink to="/">Về trang chủ</TextLink>
      </Page>
    )
  }
  // A failed refresh must not take away the form someone is filling in.
  if (me.isError && me.data === undefined) return <LoadError error={me.error} retry={() => void me.refetch()} />
  if (invitation.isPending || me.isPending) return <Loading />

  const back = { from: `/loi-moi-phu-huynh#${token}` }
  return (
    <Page title={`${invitation.data.organization_name} mời phụ huynh`}>
      <p>Xem lịch học, điểm danh và học phí của con bằng tài khoản riêng của bạn.</p>
      {me.data ? (
        <Accept token={token} email={me.data.user.email} />
      ) : (
        <div className="space-y-3">
          <LinkButton to="/dang-ky" state={back} className="w-full">
            Tạo tài khoản
          </LinkButton>
          <LinkButton to="/dang-nhap" state={back} look="plain" className="w-full">
            Tôi đã có tài khoản
          </LinkButton>
        </div>
      )}
    </Page>
  )
}

function Accept({ token, email }: { token: string; email: string }) {
  const client = useQueryClient()
  const navigate = useNavigate()
  const logout = useLogout()
  const accept = useMutation({
    mutationFn: (contact: string) => acceptGuardianInvitation({ token, contact }),
    onSuccess: () => {
      // Home must not send them away for having no children, as it knew before.
      client.removeQueries({ queryKey: ['children'] })
      void navigate('/', { replace: true })
    },
  })
  return (
    <>
      <form className="space-y-4" onSubmit={onSubmit((value) => accept.mutate(value('contact')))}>
        <Field
          label="Số điện thoại hoặc email của bạn"
          name="contact"
          autoComplete="tel"
          required
          maxLength={254}
          hint="Đúng số hoặc email bạn đã cho trung tâm, để chắc link tới đúng người."
          error={accept.error}
        />
        <ErrorNote error={accept.error} fields={['contact']} />
        <Button type="submit" className="w-full" busy={accept.isPending}>
          Nhận quyền xem
        </Button>
      </form>
      <div className="space-y-3 border-t border-slate-200 pt-5">
        <p className="text-sm">
          Bạn đang đăng nhập bằng <strong className="wrap-anywhere">{email}</strong>.
        </p>
        <ErrorNote error={logout.error} />
        <Button look="plain" busy={logout.isPending} onClick={() => logout.mutate()}>
          Dùng tài khoản khác
        </Button>
      </div>
    </>
  )
}
