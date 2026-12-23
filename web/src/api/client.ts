import type { components, operations } from './schema'

type Schemas = components['schemas']
export type ErrorCode = Schemas['Error']['code']
export type Me = Schemas['Me']
export type Membership = Schemas['Membership']
export type Permission = Schemas['Permission']
export type OrganizationKind = Schemas['OrganizationKind']
export type Role = Schemas['Role']
export type StaffRole = Schemas['StaffRole']
export type StaffMember = Schemas['StaffMember']
export type StaffList = Schemas['StaffList']
export type Invitation = Schemas['Invitation']
export type CreatedInvitation = Schemas['CreatedInvitation']
export type InvitationPreview = Schemas['InvitationPreview']

/** The server answered with an error status. */
export class ApiError extends Error {
  readonly status: number
  readonly code?: ErrorCode
  readonly field?: string

  constructor(status: number, body: Partial<Schemas['Error']> = {}) {
    super(`API returned ${status} ${body.code ?? ''}`)
    this.name = 'ApiError'
    this.status = status
    this.code = body.code
    this.field = body.field
  }
}

type Method = 'GET' | 'POST' | 'PATCH' | 'DELETE'

/** The JSON body an operation takes. */
type Body<Id extends keyof operations> = operations[Id] extends {
  requestBody: { content: { 'application/json': infer T } }
}
  ? T
  : never

async function send<T = void>(method: Method, path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  const response = await fetch(path, {
    method,
    signal,
    headers: { Accept: 'application/json', ...(body !== undefined && { 'Content-Type': 'application/json' }) },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  // Caddy answers some errors itself, without our JSON.
  if (!response.ok) throw new ApiError(response.status, await response.json().catch(() => ({})))
  const text = await response.text()
  return (text ? JSON.parse(text) : undefined) as T
}

/** Who is signed in, or null. */
export async function getMe(signal?: AbortSignal): Promise<Me | null> {
  try {
    return await send<Me>('GET', '/v1/me', undefined, signal)
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) return null
    throw error
  }
}

export const register = (body: Body<'register'>) => send<Me>('POST', '/v1/auth/register', body)
export const login = (body: Body<'login'>) => send<Me>('POST', '/v1/auth/login', body)
export const logout = () => send('POST', '/v1/auth/logout')
export const forgotPassword = (body: Body<'forgotPassword'>) => send('POST', '/v1/auth/password/forgot', body)
export const resetPassword = (body: Body<'resetPassword'>) => send('POST', '/v1/auth/password/reset', body)
export const verifyEmail = (body: Body<'verifyEmail'>) => send('POST', '/v1/auth/email/verify', body)
export const resendVerification = () => send('POST', '/v1/auth/email/resend')

const organization = (id: string) => `/v1/organizations/${encodeURIComponent(id)}`

export const createOrganization = (body: Body<'createOrganization'>) =>
  send<Membership>('POST', '/v1/organizations', body)
export const updateOrganization = (id: string, body: Body<'updateOrganization'>) =>
  send<Membership>('PATCH', organization(id), body)

export const listStaff = (id: string, signal?: AbortSignal) =>
  send<StaffList>('GET', `${organization(id)}/staff`, undefined, signal)
export const updateStaff = (id: string, membershipId: string, body: Body<'updateStaff'>) =>
  send<StaffMember>('PATCH', `${organization(id)}/staff/${membershipId}`, body)
export const inviteStaff = (id: string, body: Body<'inviteStaff'>) =>
  send<CreatedInvitation>('POST', `${organization(id)}/invitations`, body)
export const revokeInvitation = (id: string, invitationId: string) =>
  send('DELETE', `${organization(id)}/invitations/${invitationId}`)

export const lookupInvitation = (body: Body<'lookupInvitation'>, signal?: AbortSignal) =>
  send<InvitationPreview>('POST', '/v1/invitations/lookup', body, signal)
export const acceptInvitation = (body: Body<'acceptInvitation'>) => send<Me>('POST', '/v1/invitations/accept', body)
