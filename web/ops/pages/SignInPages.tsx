import { useMutation, useQuery } from '@tanstack/react-query'
import { Navigate, useLocation, useNavigate } from 'react-router-dom'
import { onSubmit } from '../../src/lib/forms'
import { Button, ErrorNote, Field, Loading, LoadError, More, Page } from '../../src/ui'
import { finishSetup, login, lookupSetup } from '../client'
import { useMe, useSignIn } from '../session'

function CodeField({ error, hint }: { error?: Error | null; hint: string }) {
  return (
    <Field
      label="Mã 6 số"
      name="code"
      inputMode="numeric"
      autoComplete="one-time-code"
      required
      maxLength={7}
      hint={hint}
      error={error}
    />
  )
}

export function LoginPage() {
  const me = useMe()
  // Router state, so no link from outside can set it.
  const state = useLocation().state as { from?: string } | null
  const signIn = useSignIn()
  const attempt = useMutation({ mutationFn: login, onSuccess: signIn })

  if (me.data) return <Navigate to={state?.from ?? '/'} replace />

  return (
    <Page title="Đăng nhập nội bộ">
      <p>Trang này chỉ dành cho nhân viên Viettechno.</p>
      <form
        className="space-y-4"
        onSubmit={onSubmit((value) =>
          attempt.mutate({ email: value('email'), password: value('password'), code: value('code') }),
        )}
      >
        <Field label="Email" name="email" type="email" autoComplete="username" required />
        <Field label="Mật khẩu" name="password" type="password" autoComplete="current-password" required />
        <CodeField hint="Lấy trong app xác thực trên điện thoại của bạn." />
        <ErrorNote error={attempt.error} />
        <Button type="submit" className="w-full" busy={attempt.isPending}>
          Đăng nhập
        </Button>
      </form>
      <p className="text-sm text-slate-600">
        Quên mật khẩu hoặc mất điện thoại? Nhờ quản trị viên tạo link thiết lập mới cho bạn.
      </p>
    </Page>
  )
}

/** Sets a password and the authenticator app, from a one-time link. */
export function SetupPage() {
  const token = useLocation().hash.slice(1)
  const navigate = useNavigate()
  const signIn = useSignIn()
  // Each look makes a new secret, so looking again would spoil the code that was just scanned.
  const setup = useQuery({
    queryKey: ['setup', token],
    queryFn: ({ signal }) => lookupSetup(token, signal),
    staleTime: Infinity,
    gcTime: 0,
    refetchOnReconnect: false,
    refetchOnWindowFocus: false,
  })
  const finish = useMutation({
    mutationFn: finishSetup,
    onSuccess: async (me) => {
      await signIn(me)
      void navigate('/', { replace: true })
    },
  })

  if (setup.isPending) return <Loading />
  if (!setup.data) return <LoadError error={setup.error} retry={() => void setup.refetch()} />

  const { email, display_name: name, secret, qr_png: image } = setup.data

  return (
    <Page title={`Chào ${name}`}>
      <p>
        Thiết lập tài khoản nội bộ cho <strong className="wrap-anywhere">{email}</strong>. Mỗi lần đăng nhập cần mật
        khẩu và một mã 6 số trên điện thoại của bạn.
      </p>
      <section className="space-y-3">
        <h2 className="text-lg font-semibold">1. Thêm vào app xác thực</h2>
        <p>Mở Google Authenticator, Microsoft Authenticator hoặc app tương tự rồi quét mã này.</p>
        <img
          src={`data:image/png;base64,${image}`}
          alt="Mã QR để thêm vào app xác thực"
          className="mx-auto w-60 max-w-full [image-rendering:pixelated]"
        />
        <More title="Không quét được?">
          <p>Chọn nhập khóa trong app, rồi chép khóa này:</p>
          <p className="mt-2 rounded-lg bg-slate-100 p-3 font-mono wrap-anywhere">
            {secret.match(/.{1,4}/g)?.join(' ')}
          </p>
        </More>
      </section>
      <section className="space-y-3">
        <h2 className="text-lg font-semibold">2. Đặt mật khẩu</h2>
        <form
          className="space-y-4"
          onSubmit={onSubmit((value) => finish.mutate({ token, password: value('password'), code: value('code') }))}
        >
          <input type="hidden" name="username" autoComplete="username" value={email} />
          <Field
            label="Mật khẩu mới"
            name="password"
            type="password"
            autoComplete="new-password"
            required
            minLength={8}
            hint="Ít nhất 8 ký tự, khác mật khẩu ở nơi khác."
            error={finish.error}
          />
          <CodeField hint="Mã đang hiện trong app sau khi quét." error={finish.error} />
          <ErrorNote error={finish.error} fields={['password', 'code']} />
          <Button type="submit" className="w-full" busy={finish.isPending}>
            Hoàn tất
          </Button>
        </form>
      </section>
    </Page>
  )
}
