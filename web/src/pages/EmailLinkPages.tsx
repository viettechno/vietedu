import { useMutation } from '@tanstack/react-query'
import { useLocation } from 'react-router-dom'
import { forgotPassword, resetPassword, verifyEmail } from '../api/client'
import { useMe, useRefreshMe } from '../api/session'
import { onSubmit } from '../lib/forms'
import { productName } from '../product'
import { Button, ErrorNote, Field, LinkButton, Loading, LoadError, Notice, Page, TextLink } from '../ui'

export function ForgotPasswordPage() {
  const request = useMutation({ mutationFn: forgotPassword })
  return (
    <Page title="Quên mật khẩu">
      {request.isSuccess ? (
        <Notice>
          Nếu {request.variables.email} có tài khoản, bạn sẽ nhận được link đặt lại mật khẩu trong vài phút. Nhớ xem cả
          mục thư rác.
        </Notice>
      ) : (
        <form className="space-y-4" onSubmit={onSubmit((value) => request.mutate({ email: value('email') }))}>
          <Field label="Email" name="email" type="email" autoComplete="username" required error={request.error} />
          <ErrorNote error={request.error} fields={['email']} />
          <Button type="submit" className="w-full" busy={request.isPending}>
            Gửi link đặt lại
          </Button>
        </form>
      )}
      <TextLink to="/dang-nhap">Quay lại đăng nhập</TextLink>
    </Page>
  )
}

export function ResetPasswordPage() {
  const token = useLocation().hash.slice(1)
  const refreshMe = useRefreshMe()
  // The server ends every session, including this browser's.
  const reset = useMutation({ mutationFn: resetPassword, onSuccess: refreshMe })

  if (reset.isSuccess) {
    return (
      <Page title="Đã đổi mật khẩu">
        <p>Mọi thiết bị đã được đăng xuất. Hãy đăng nhập bằng mật khẩu mới.</p>
        <LinkButton to="/dang-nhap" className="w-full">
          Đăng nhập
        </LinkButton>
      </Page>
    )
  }

  return (
    <Page title="Đặt mật khẩu mới">
      <form className="space-y-4" onSubmit={onSubmit((value) => reset.mutate({ token, password: value('password') }))}>
        <Field
          label="Mật khẩu mới"
          name="password"
          type="password"
          autoComplete="new-password"
          required
          minLength={8}
          hint="Ít nhất 8 ký tự."
          error={reset.error}
        />
        <ErrorNote error={reset.error} fields={['password']} />
        <Button type="submit" className="w-full" busy={reset.isPending}>
          Đổi mật khẩu
        </Button>
      </form>
      <TextLink to="/quen-mat-khau">Gửi link mới</TextLink>
    </Page>
  )
}

export function VerifyEmailPage() {
  const token = useLocation().hash.slice(1)
  const refreshMe = useRefreshMe()
  const me = useMe()
  const verify = useMutation({ mutationFn: verifyEmail, onSuccess: refreshMe })

  if (me.isPending) return <Loading />
  if (me.data === undefined) return <LoadError error={me.error!} retry={() => void me.refetch()} />
  if (me.data === null) {
    return (
      <Page title="Xác minh email">
        <p>Hãy đăng nhập vào tài khoản cần xác minh. Nếu bạn không tạo tài khoản này, hãy bỏ qua email.</p>
        <LinkButton to="/dang-nhap" state={{ from: `/xac-minh-email#${token}` }} className="w-full">
          Đăng nhập
        </LinkButton>
      </Page>
    )
  }

  return (
    <Page title="Xác minh email">
      {verify.isSuccess ? (
        <>
          <Notice>Email của bạn đã được xác minh.</Notice>
          <LinkButton to="/" className="w-full">
            Vào {productName}
          </LinkButton>
        </>
      ) : (
        <>
          {/* A button, because mail scanners open links and would spend this one. */}
          <p>Bấm nút dưới đây để hoàn tất.</p>
          <ErrorNote error={verify.error} />
          <Button className="w-full" busy={verify.isPending} onClick={() => verify.mutate({ token })}>
            Xác minh email của tôi
          </Button>
        </>
      )}
    </Page>
  )
}
