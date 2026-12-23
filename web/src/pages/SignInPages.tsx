import { useMutation } from '@tanstack/react-query'
import { Navigate, useLocation } from 'react-router-dom'
import { login, register } from '../api/client'
import { useMe, useSignIn } from '../api/session'
import { onSubmit } from '../lib/forms'
import { Button, ErrorNote, Field, Page, TextLink } from '../ui'

/** Where to go after signing in: router state, so no link from outside can set it. */
function useNext(): { from: string } {
  const state = useLocation().state as { from?: string } | null
  return { from: state?.from ?? '/' }
}

export function LoginPage() {
  const me = useMe()
  const next = useNext()
  const signIn = useSignIn()
  const attempt = useMutation({ mutationFn: login, onSuccess: signIn })

  if (me.data) return <Navigate to={next.from} replace />

  return (
    <Page title="Đăng nhập">
      <form
        className="space-y-4"
        onSubmit={onSubmit((value) => attempt.mutate({ email: value('email'), password: value('password') }))}
      >
        <Field label="Email" name="email" type="email" autoComplete="username" required error={attempt.error} />
        <Field label="Mật khẩu" name="password" type="password" autoComplete="current-password" required />
        <ErrorNote error={attempt.error} fields={['email']} />
        <Button type="submit" className="w-full" busy={attempt.isPending}>
          Đăng nhập
        </Button>
      </form>
      <div className="flex flex-wrap justify-between gap-x-6">
        <TextLink to="/dang-ky" state={next}>
          Tạo tài khoản
        </TextLink>
        <TextLink to="/quen-mat-khau">Quên mật khẩu?</TextLink>
      </div>
    </Page>
  )
}

export function RegisterPage() {
  const me = useMe()
  const next = useNext()
  const signIn = useSignIn()
  const attempt = useMutation({ mutationFn: register, onSuccess: signIn })

  if (me.data) return <Navigate to={next.from} replace />

  return (
    <Page title="Tạo tài khoản">
      <form
        className="space-y-4"
        onSubmit={onSubmit((value) =>
          attempt.mutate({
            display_name: value('display_name'),
            email: value('email'),
            password: value('password'),
          }),
        )}
      >
        <Field
          label="Họ và tên"
          name="display_name"
          autoComplete="name"
          required
          maxLength={100}
          error={attempt.error}
        />
        <Field label="Email" name="email" type="email" autoComplete="username" required error={attempt.error} />
        <Field
          label="Mật khẩu"
          name="password"
          type="password"
          autoComplete="new-password"
          required
          minLength={8}
          hint="Ít nhất 8 ký tự."
          error={attempt.error}
        />
        <ErrorNote error={attempt.error} fields={['display_name', 'email', 'password']} />
        <Button type="submit" className="w-full" busy={attempt.isPending}>
          Tạo tài khoản
        </Button>
      </form>
      <TextLink to="/dang-nhap" state={next}>
        Đã có tài khoản? Đăng nhập
      </TextLink>
    </Page>
  )
}
