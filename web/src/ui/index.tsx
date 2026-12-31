import type { ComponentProps, ReactNode } from 'react'
import { Link, useOutletContext, type LinkProps } from 'react-router-dom'
import { ApiError, type Membership } from '../api/client'
import { errorMessage } from '../api/messages'

const buttonBase =
  'inline-flex min-h-11 items-center justify-center rounded-lg px-4 font-medium transition-colors disabled:opacity-60'
const buttonLooks = {
  primary: 'bg-brand text-white hover:bg-brand-dark',
  plain: 'border border-slate-300 bg-white text-slate-800 hover:bg-slate-50',
  danger: 'border border-red-300 bg-white text-red-700 hover:bg-red-50',
}
type Look = keyof typeof buttonLooks

export function Button({
  look = 'primary',
  busy = false,
  className = '',
  ...props
}: ComponentProps<'button'> & { look?: Look; busy?: boolean }) {
  return (
    <button
      type="button"
      {...props}
      disabled={busy || props.disabled}
      aria-busy={busy}
      className={`${buttonBase} ${buttonLooks[look]} ${className}`}
    />
  )
}

export function LinkButton({ look = 'primary', className = '', ...props }: LinkProps & { look?: Look }) {
  return <Link {...props} className={`${buttonBase} ${buttonLooks[look]} ${className}`} />
}

export function TextLink(props: LinkProps) {
  return <Link {...props} className="inline-flex min-h-11 items-center font-medium text-brand underline" />
}

/** A plain link to a file that the server makes. */
export function Download({ href, children }: { href: string; children: string }) {
  return (
    <a
      href={href}
      download
      className="flex min-h-11 items-center justify-center rounded-lg border border-slate-300 px-4 font-medium text-slate-800 hover:bg-slate-50"
    >
      {children}
    </a>
  )
}

const control = 'block min-h-11 w-full rounded-lg border border-slate-400 bg-white px-3 text-base'

/** A labelled input that shows the server's complaint about its own field. */
export function Field({
  label,
  hint,
  error,
  name,
  ...props
}: ComponentProps<'input'> & { label: string; name: string; hint?: string; error?: Error | null }) {
  const complaint = error instanceof ApiError && error.field === name ? errorMessage(error) : undefined
  const note = complaint ?? hint
  return (
    <div className="space-y-1">
      <label htmlFor={name} className="block font-medium">
        {label}
      </label>
      <input
        id={name}
        name={name}
        aria-invalid={complaint !== undefined}
        aria-describedby={note && `${name}-note`}
        {...props}
        className={`${control} aria-invalid:border-red-600 read-only:bg-slate-100`}
      />
      {note && (
        <p
          id={`${name}-note`}
          role={complaint ? 'alert' : undefined}
          className={complaint ? 'text-red-700' : 'text-sm text-slate-600'}
        >
          {note}
        </p>
      )}
    </div>
  )
}

export function Select({ label, id, ...props }: ComponentProps<'select'> & { label: string; id: string }) {
  return (
    <div className="space-y-1">
      <label htmlFor={id} className="block font-medium">
        {label}
      </label>
      <select id={id} {...props} className={control} />
    </div>
  )
}

/** Shows an error, unless one of the form's fields already shows it. */
export function ErrorNote({ error, fields = [] }: { error: Error | null; fields?: string[] }) {
  if (!error || (error instanceof ApiError && error.field && fields.includes(error.field))) return null
  return (
    <p role="alert" className="rounded-lg bg-red-50 p-3 text-red-800">
      {errorMessage(error)}
      <PlanLink error={error} />
    </p>
  )
}

const planCodes: (string | undefined)[] = ['student_limit_reached', 'subscription_expired', 'feature_not_included']

/** Leads those who may see the plan from what it refused to the plan itself. */
function PlanLink({ error }: { error: Error }) {
  // Pages outside of an organization have another context, or none.
  const place = useOutletContext<Partial<Membership> | null>()
  if (!(error instanceof ApiError) || !planCodes.includes(error.code)) return null
  if (!place?.permissions?.includes('subscription.view')) return null
  return (
    <Link
      to={`/noi-day/${place.organization_id}/goi-dich-vu`}
      className="flex min-h-11 items-center font-medium underline"
    >
      Xem gói dịch vụ
    </Link>
  )
}

export function Notice({ children }: { children: ReactNode }) {
  return (
    <div role="status" className="rounded-lg bg-teal-50 p-3 text-teal-900">
      {children}
    </div>
  )
}

/** Content that opens on demand. */
export function More({ title, children }: { title: string; children: ReactNode }) {
  return (
    <details className="group">
      <summary className="flex min-h-11 cursor-pointer list-none items-center gap-2 font-medium [&::-webkit-details-marker]:hidden">
        <span aria-hidden="true" className="text-xl text-slate-500 transition-transform group-open:rotate-90">
          ›
        </span>
        {title}
      </summary>
      {children}
    </details>
  )
}

export function Page({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="space-y-5">
      <h1 className="text-2xl font-bold text-balance break-words">{title}</h1>
      {children}
    </div>
  )
}

export function SaveButtons({ busy, close, back = 'Hủy' }: { busy: boolean; close: () => void; back?: string }) {
  return (
    <div className="grid grid-cols-2 gap-3">
      <Button type="submit" busy={busy}>
        Lưu
      </Button>
      <Button look="plain" onClick={close}>
        {back}
      </Button>
    </div>
  )
}

export function Card({ children }: { children: ReactNode }) {
  return <div className="space-y-3 rounded-xl border border-slate-300 p-4">{children}</div>
}

export function Loading() {
  return <p role="status">Đang tải…</p>
}

export function LoadError({ error, retry }: { error: Error; retry: () => void }) {
  return (
    <div className="space-y-3">
      <ErrorNote error={error} />
      <Button onClick={retry}>Thử lại</Button>
    </div>
  )
}
