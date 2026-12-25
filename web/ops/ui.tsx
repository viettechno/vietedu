import type { ReactNode } from 'react'
import { Card, Field, LinkButton } from '../src/ui'
import type { SupportAccess } from './client'
import { scopeNames } from './messages'
import { showMoment } from './time'

export function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="space-y-3">
      <h2 className="text-lg font-semibold">{title}</h2>
      {children}
    </section>
  )
}

/** The caller's own open looks into the data of organizations. */
export function AccessCards({ accesses }: { accesses: SupportAccess[] }) {
  if (accesses.length === 0) return null
  return (
    <Section title="Lượt xem đang mở">
      <ul className="space-y-3">
        {accesses.map((access) => (
          <li key={access.id}>
            <Card>
              <div>
                <p className="font-semibold break-words">{access.organization_name}</p>
                <p className="text-sm text-slate-600">
                  {scopeNames[access.scope]}, đến {showMoment(access.expires_at)}
                </p>
              </div>
              <LinkButton look="plain" to={`/xem/${access.id}`}>
                Xem tiếp
              </LinkButton>
            </Card>
          </li>
        ))}
      </ul>
    </Section>
  )
}

export function ReasonField({ hint, error }: { hint: string; error: Error | null }) {
  return (
    <Field
      label="Lý do"
      name="reason"
      required
      minLength={10}
      maxLength={500}
      autoComplete="off"
      hint={hint}
      error={error}
    />
  )
}
