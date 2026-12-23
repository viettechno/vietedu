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
export type StudentPage = Schemas['StudentPage']
export type StudentSummary = Schemas['StudentSummary']
export type Student = Schemas['Student']
export type Guardian = Schemas['Guardian']
export type GuardianInput = Schemas['GuardianInput']
export type Relation = Schemas['Relation']
export type ConsentStatus = Schemas['ConsentStatus']
export type ConsentMethod = Schemas['ConsentMethod']
export type ConsentRecord = Schemas['ConsentRecord']
export type ConsentForm = Schemas['ConsentForm']
export type ImportColumn = Schemas['ImportColumn']
export type ImportRow = Schemas['ImportRow']
export type ImportPreview = Schemas['ImportPreview']
export type ImportResult = Schemas['ImportResult']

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

/** Sends JSON, or a file as it is. */
async function send<T = void>(method: Method, path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  const isFile = body instanceof Blob
  const type = isFile ? body.type : 'application/json'
  const response = await fetch(path, {
    method,
    signal,
    headers: { Accept: 'application/json', ...(body !== undefined && { 'Content-Type': type }) },
    body: body === undefined ? undefined : isFile ? body : JSON.stringify(body),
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

export interface StudentFilter {
  q: string
  view: 'active' | 'missing' | 'archived'
}

export function listStudents(id: string, { q, view }: StudentFilter, page: number, signal?: AbortSignal) {
  const query = new URLSearchParams({ page: String(page) })
  if (q) query.set('q', q)
  if (view === 'missing') query.set('consent', 'missing')
  if (view === 'archived') query.set('archived', 'true')
  return send<StudentPage>('GET', `${organization(id)}/students?${query}`, undefined, signal)
}

const student = (id: string, studentId: string) => `${organization(id)}/students/${encodeURIComponent(studentId)}`

export const createStudent = (id: string, body: Body<'createStudent'>) =>
  send<Student>('POST', `${organization(id)}/students`, body)
export const getStudent = (id: string, studentId: string, signal?: AbortSignal) =>
  send<Student>('GET', student(id, studentId), undefined, signal)
export const updateStudent = (id: string, studentId: string, body: Body<'updateStudent'>) =>
  send<Student>('PATCH', student(id, studentId), body)
export const addGuardian = (id: string, studentId: string, body: GuardianInput) =>
  send<Student>('POST', `${student(id, studentId)}/guardians`, body)
export const updateGuardian = (id: string, studentId: string, guardianId: string, body: Body<'updateGuardian'>) =>
  send<Student>('PATCH', `${student(id, studentId)}/guardians/${guardianId}`, body)
export const removeGuardian = (id: string, studentId: string, guardianId: string) =>
  send<Student>('DELETE', `${student(id, studentId)}/guardians/${guardianId}`)
export const recordConsent = (id: string, studentId: string, body: Body<'recordConsent'>) =>
  send<Student>('POST', `${student(id, studentId)}/consents`, body)
export const getConsentForm = (id: string, signal?: AbortSignal) =>
  send<ConsentForm>('GET', `${organization(id)}/consent-form`, undefined, signal)

export const importTemplateUrl = '/v1/student-import-template'
const maxImportFile = 2 * 1024 * 1024

/** Takes a copy, so that the file imported is the one previewed, even if it is saved again in between. */
export async function readImportFile(file: File): Promise<Blob> {
  // The server would cut the connection halfway, which looks like a network failure.
  if (file.size > maxImportFile) throw new ApiError(413, { code: 'file_too_large' })
  return new Blob([await file.arrayBuffer()], {
    type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
  })
}
export const previewImport = (id: string, file: Blob) =>
  send<ImportPreview>('POST', `${organization(id)}/student-imports/preview`, file)
export const importStudents = (id: string, file: Blob, addDuplicates: number[]) =>
  send<ImportResult>(
    'POST',
    `${organization(id)}/student-imports${addDuplicates.length > 0 ? `?add_duplicates=${addDuplicates.join(',')}` : ''}`,
    file,
  )
