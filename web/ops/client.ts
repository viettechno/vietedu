import { ApiError, send } from '../src/api/client'
import type { components } from './schema'

type Schemas = components['schemas']
export type ErrorCode = Schemas['ErrorCode']
export type Me = Schemas['Me']
export type Permission = Schemas['Permission']
export type Scope = Schemas['Scope']
export type StaffMember = Schemas['StaffMember']
export type CreatedStaff = Schemas['CreatedStaff']
export type SetupLink = Schemas['SetupLink']
export type SetupPreview = Schemas['SetupPreview']
export type Group = Schemas['Group']
export type StaffRole = Schemas['Role']
export type GroupList = Schemas['GroupList']
export type OrganizationSummary = Schemas['OrganizationSummary']
export type Organization = Schemas['Organization']
export type PlanPeriod = Schemas['PlanPeriod']
export type PlanHistory = Schemas['PlanHistory']
export type SubscriptionState = Schemas['SubscriptionState']
export type SupportAccess = Schemas['SupportAccess']
export type SupportClass = Schemas['SupportClass']
export type SupportClassDetail = Schemas['SupportClassDetail']
export type SupportSession = Schemas['SupportSession']
export type SupportSheet = Schemas['SupportSheet']
export type SupportStudent = Schemas['SupportStudent']
export type SupportTuition = Schemas['SupportTuition']
export type SupportCharge = Schemas['SupportCharge']
export type AuditEntry = Schemas['AuditEntry']

const get = <T>(path: string, signal?: AbortSignal) => send<T>('GET', path, undefined, signal)

/** Who is signed in, or null. */
export async function getMe(signal?: AbortSignal): Promise<Me | null> {
  try {
    return await get<Me>('/v1/me', signal)
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) return null
    throw error
  }
}

export const login = (body: Schemas['LoginRequest']) => send<Me>('POST', '/v1/auth/login', body)
export const logout = () => send('POST', '/v1/auth/logout')
export const lookupSetup = (token: string, signal?: AbortSignal) =>
  send<SetupPreview>('POST', '/v1/setup/lookup', { token }, signal)
export const finishSetup = (body: Schemas['SetupRequest']) => send<Me>('POST', '/v1/setup', body)

export const listStaff = async (signal?: AbortSignal) => (await get<Schemas['StaffList']>('/v1/staff', signal)).staff
export const createStaff = (body: Schemas['CreateStaffRequest']) => send<CreatedStaff>('POST', '/v1/staff', body)
export const setDisabled = (staffId: string, disabled: boolean) =>
  send<StaffMember>('PATCH', `/v1/staff/${staffId}`, { disabled })
export const createSetupLink = (staffId: string) => send<SetupLink>('POST', `/v1/staff/${staffId}/setup-link`)

export const listGroups = (signal?: AbortSignal) => get<GroupList>('/v1/groups', signal)
export const createGroup = (body: Schemas['CreateGroupRequest']) => send<GroupList>('POST', '/v1/groups', body)
/** Puts someone or a role into a group, or takes them out. */
export const changeGroup = (change: { group: string; kind: 'members' | 'roles'; id: string; add: boolean }) =>
  send<GroupList>(change.add ? 'PUT' : 'DELETE', `/v1/groups/${change.group}/${change.kind}/${change.id}`)

const organization = (id: string) => `/v1/organizations/${encodeURIComponent(id)}`

export const listOrganizations = (q: string, signal?: AbortSignal) =>
  get<Schemas['OrganizationList']>(`/v1/organizations${q && `?${new URLSearchParams({ q })}`}`, signal)
export const getOrganization = (id: string, signal?: AbortSignal) => get<Organization>(organization(id), signal)
export const setSuspension = (id: string, body: Schemas['SuspensionRequest']) =>
  send<Organization>('PUT', `${organization(id)}/suspension`, body)
export const listPlans = (signal?: AbortSignal) => get<Schemas['PlanList']>('/v1/plans', signal)
export const listSubscriptions = (state: SubscriptionState, signal?: AbortSignal) =>
  get<Schemas['SubscriptionList']>(`/v1/subscriptions?state=${state}`, signal)
export const listPeriods = (id: string, signal?: AbortSignal) => get<PlanHistory>(`${organization(id)}/periods`, signal)
export const addPeriod = (id: string, body: Schemas['AddPeriodRequest']) =>
  send<PlanHistory>('POST', `${organization(id)}/periods`, body)
export const stopPeriod = (id: string, periodId: string, body: Schemas['StopPeriodRequest']) =>
  send<PlanHistory>('POST', `${organization(id)}/periods/${periodId}/stop`, body)
export const openAccess = (id: string, body: Schemas['OpenAccessRequest']) =>
  send<SupportAccess>('POST', `${organization(id)}/support-accesses`, body)

const access = (id: string) => `/v1/support-accesses/${encodeURIComponent(id)}`

export const getAccess = (id: string, signal?: AbortSignal) => get<SupportAccess>(access(id), signal)
export const closeAccess = (id: string) => send('POST', `${access(id)}/close`)
/** One screen of an organization's data. The server logs each of them. */
export const look = <T>(id: string, screen: string, signal?: AbortSignal) => get<T>(`${access(id)}/${screen}`, signal)

export const listAudit = (organizationId: string, before: string, signal?: AbortSignal) => {
  const query = new URLSearchParams({
    ...(organizationId && { organization_id: organizationId }),
    ...(before && { before }),
  })
  return get<Schemas['AuditList']>(`/v1/audit-logs${query.size > 0 ? `?${query}` : ''}`, signal)
}
