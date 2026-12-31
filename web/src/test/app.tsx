import { QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { vi } from 'vitest'
import type { Me, Membership } from '../api/client'
import { App } from '../App'
import { createQueryClient } from '../lib/queryClient'

export const center: Membership = {
  organization_id: 'c1',
  organization_name: 'Trung tâm Hoa Mai',
  organization_kind: 'CENTER',
  suspended: false,
  role: 'OWNER',
  permissions: ['organization.manage', 'staff.manage'],
}

export const me = (...memberships: Membership[]): Me => ({
  user: { id: 'u1', email: 'an@example.test', display_name: 'An', email_verified: true },
  memberships,
})

export type Answer = [status: number, body?: unknown] | Error

/** Answers requests by "METHOD /path". A list is used up in order, and its last answer repeats. */
export function serve(asked: Record<string, Answer[]>) {
  // Home always asks for it, and most people here are not parents.
  const routes = { 'GET /v1/children': [[200, { places: [] }]] satisfies Answer[], ...asked } as typeof asked
  const calls: { route: string; body: unknown }[] = []
  vi.stubGlobal(
    'fetch',
    vi.fn((path: string, init: RequestInit) => {
      const route = `${init.method} ${path}`
      calls.push({ route, body: typeof init.body === 'string' ? JSON.parse(init.body) : init.body })
      const answers = routes[route]
      if (!answers) throw new Error(`unexpected ${route}`)
      const answer = answers.length > 1 ? answers.shift()! : answers[0]
      if (answer instanceof Error) return Promise.reject(answer)
      const [status, body] = answer
      return Promise.resolve(new Response(body === undefined ? null : JSON.stringify(body), { status }))
    }),
  )
  return calls
}

export const signedOut: Answer = [401, { code: 'unauthenticated' }]

export function open(path: string) {
  const client = createQueryClient()
  client.setDefaultOptions({ queries: { ...client.getDefaultOptions().queries, retry: false } })
  render(
    <QueryClientProvider client={client}>
      <MemoryRouter initialEntries={[path]}>
        <App />
      </MemoryRouter>
    </QueryClientProvider>,
  )
  return client
}

export const type = (label: string, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } })
export const press = (name: string) => fireEvent.click(screen.getByRole('button', { name }))
