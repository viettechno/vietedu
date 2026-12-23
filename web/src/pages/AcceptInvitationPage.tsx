import { useMutation, useQuery } from '@tanstack/react-query'
import { useLocation, useNavigate } from 'react-router-dom'
import { acceptInvitation, ApiError, lookupInvitation, type InvitationPreview } from '../api/client'
import { useLogout, useMe, useSignIn } from '../api/session'
import { onSubmit } from '../lib/forms'
import { roleNames } from '../lib/roles'
import { Button, ErrorNote, Field, LinkButton, Loading, LoadError, Page, TextLink } from '../ui'

export function AcceptInvitationPage() {
  const token = useLocation().hash.slice(1)
  const me = useMe()
  const invitation = useQuery({
    queryKey: ['invitation', token],
    queryFn: ({ signal }) => lookupInvitation({ token }, signal),
    // Once accepted the link is spent: looking again would show an error over the welcome.
    staleTime: Infinity,
  })

  if (invitation.isError) {
    const spent = invitation.error instanceof ApiError && invitation.error.code === 'link_invalid'
    if (!spent) return <LoadError error={invitation.error} retry={() => void invitation.refetch()} />
    return (
      <Page title="Lời mời không còn dùng được">
        <p>Link đã hết hạn, đã được dùng hoặc đã bị hủy. Hãy xin người mời gửi link mới.</p>
        <TextLink to="/">Về trang chủ</TextLink>
      </Page>
    )
  }
  // A failed refresh must not take away the form someone is filling in.
  if (me.isError && me.data === undefined) return <LoadError error={me.error} retry={() => void me.refetch()} />
  if (invitation.isPending || me.isPending) return <Loading />

  const { organization_name, email, role } = invitation.data
  return (
    <Page title={`Tham gia ${organization_name}`}>
      <p>
        Bạn được mời làm <strong>{roleNames[role].toLowerCase()}</strong> bằng email{' '}
        <strong className="wrap-anywhere">{email}</strong>.
      </p>
      <Accept token={token} invitation={invitation.data} signedInAs={me.data?.user.email} />
    </Page>
  )
}

function Accept({
  token,
  invitation,
  signedInAs,
}: {
  token: string
  invitation: InvitationPreview
  signedInAs?: string
}) {
  const navigate = useNavigate()
  const signIn = useSignIn()
  const logout = useLogout()
  const accept = useMutation({
    mutationFn: acceptInvitation,
    onSuccess: async (me) => {
      await signIn(me)
      void navigate('/', { replace: true })
    },
  })

  if (signedInAs && signedInAs !== invitation.email) {
    return (
      <>
        <p>
          Bạn đang đăng nhập bằng <strong className="wrap-anywhere">{signedInAs}</strong>. Hãy đăng xuất để nhận lời
          mời.
        </p>
        <ErrorNote error={logout.error} />
        <Button className="w-full" busy={logout.isPending} onClick={() => logout.mutate()}>
          Đăng xuất
        </Button>
      </>
    )
  }

  if (signedInAs) {
    return (
      <>
        <ErrorNote error={accept.error} />
        <Button className="w-full" busy={accept.isPending} onClick={() => accept.mutate({ token })}>
          Nhận lời mời
        </Button>
      </>
    )
  }

  if (invitation.has_account) {
    return (
      <LinkButton to="/dang-nhap" state={{ from: `/loi-moi#${token}` }} className="w-full">
        Đăng nhập để nhận lời mời
      </LinkButton>
    )
  }

  return (
    <form
      className="space-y-4"
      onSubmit={onSubmit((value) =>
        accept.mutate({ token, display_name: value('display_name'), password: value('password') }),
      )}
    >
      {/* Lets the password manager save the address with the password. */}
      <input type="hidden" name="email" autoComplete="username" value={invitation.email} />
      <Field label="Họ và tên" name="display_name" autoComplete="name" required maxLength={100} error={accept.error} />
      <Field
        label="Đặt mật khẩu"
        name="password"
        type="password"
        autoComplete="new-password"
        required
        minLength={8}
        hint="Ít nhất 8 ký tự."
        error={accept.error}
      />
      <ErrorNote error={accept.error} fields={['display_name', 'password']} />
      <Button type="submit" className="w-full" busy={accept.isPending}>
        Tạo tài khoản và tham gia
      </Button>
    </form>
  )
}
