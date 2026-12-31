import type { components, operations } from './schema'

type Schemas = components['schemas']
export type ErrorCode = Schemas['Error']['code']
export type Me = Schemas['Me']
export type Membership = Schemas['Membership']
export type Permission = Schemas['Permission']
export type Subscription = Schemas['Subscription']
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
export type Erasure = Schemas['Erasure']
export type ErasureBlocker = Schemas['ErasureBlocker']
export type GuardianInput = Schemas['GuardianInput']
export type Relation = Schemas['Relation']
export type ConsentStatus = Schemas['ConsentStatus']
export type ConsentMethod = Schemas['ConsentMethod']
export type ConsentRecord = Schemas['ConsentRecord']
export type ConsentForm = Schemas['ConsentForm']
export type Class = Schemas['Class']
export type ClassSummary = Schemas['ClassSummary']
export type ClassOptions = Schemas['ClassOptions']
export type TeacherInput = Schemas['TeacherInput']
export type Slot = Schemas['Slot']
export type ScheduleInput = Schemas['ScheduleInput']
export type EnrollmentPeriod = Schemas['EnrollmentPeriod']
export type Enrollment = Schemas['Enrollment']
export type EnrollmentChange = Schemas['EnrollmentChange']
export type Session = Schemas['Session']
export type SessionTime = Schemas['SessionTime']
export type Attendance = Schemas['Attendance']
export type AttendanceStatus = Schemas['AttendanceStatus']
export type AttendanceSheet = Schemas['AttendanceSheet']
export type OwedMakeups = Schemas['OwedMakeups']
export type OwedLesson = Schemas['OwedLesson']
export type ImportColumn = Schemas['ImportColumn']
export type ImportRow = Schemas['ImportRow']
export type ImportPreview = Schemas['ImportPreview']
export type ImportResult = Schemas['ImportResult']
export type ClassImportColumn = Schemas['ClassImportColumn']
export type ClassImportRow = Schemas['ClassImportRow']
export type OpeningDebtList = Schemas['OpeningDebtList']
export type OpeningDebt = OpeningDebtList['debts'][number]
export type TuitionMethod = Schemas['TuitionMethod']
export type TuitionTerms = Schemas['TuitionTerms']
export type TuitionPolicy = Schemas['TuitionPolicy']
export type Installment = Schemas['Installment']
export type ClassTuition = Schemas['ClassTuition']
export type OpeningSessions = Schemas['OpeningSessions']
export type EnrollmentTuition = Schemas['EnrollmentTuition']
export type TuitionTasks = Schemas['TuitionTasks']
export type ChargeTask = Schemas['ChargeTask']
export type Settlement = Schemas['Settlement']
export type ChangedCharge = Schemas['ChangedCharge']
export type Calculation = Schemas['Calculation']
export type TuitionMonth = Schemas['TuitionMonth']
export type MonthLine = Schemas['MonthLine']
export type Charge = Schemas['Charge']
export type StudentTuition = Schemas['StudentTuition']
export type DebtList = Schemas['DebtList']
export type PaymentAccount = Schemas['PaymentAccount']
export type PaymentAccountSetting = Schemas['PaymentAccountSetting']
export type OpenStatement = Schemas['OpenStatement']
export type Reminder = Schemas['Reminder']
export type Payment = Schemas['Payment']
export type PaymentMethod = Schemas['PaymentMethod']
export type PaymentStatus = Schemas['PaymentStatus']
export type StudentPayments = Schemas['StudentPayments']
export type GuardianAccess = Schemas['GuardianAccess']
export type CreatedGuardianInvitation = Schemas['CreatedGuardianInvitation']
export type ChildPlace = Schemas['ChildPlace']
export type ChildSession = Schemas['ChildSession']
export type ChildStatement = Schemas['ChildStatement']
export type ChildTuition = Schemas['ChildTuition']
export type PaymentDecision = Schemas['DecidePaymentRequest']['action']

/** The server answered with an error status. */
export class ApiError extends Error {
  readonly status: number
  readonly code?: ErrorCode
  readonly field?: string
  /** The most there may be of something, and how many there are. */
  readonly limit?: number
  readonly used: number

  constructor(status: number, body: Partial<Schemas['Error']> = {}) {
    super(`API returned ${status} ${body.code ?? ''}`)
    this.name = 'ApiError'
    this.status = status
    this.code = body.code
    this.field = body.field
    this.limit = body.limit
    this.used = body.used ?? 0
  }
}

type Method = 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'

/** The JSON body an operation takes. */
type Body<Id extends keyof operations> = operations[Id] extends {
  requestBody: { content: { 'application/json': infer T } }
}
  ? T
  : never

/** Sends JSON, or a file as it is. */
export async function send<T = void>(method: Method, path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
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

export const getSubscription = (organizationId: string, signal?: AbortSignal) =>
  send<Subscription>('GET', `/v1/organizations/${organizationId}/subscription`, undefined, signal)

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
/** Everything about one student as an Excel file. */
export const exportStudentUrl = (id: string, studentId: string) => `${student(id, studentId)}/export`
export const previewErasure = (id: string, studentId: string, signal?: AbortSignal) =>
  send<Erasure>('GET', `${student(id, studentId)}/erasure`, undefined, signal)
export const eraseStudent = (id: string, studentId: string, code: string) =>
  send<Erasure>('POST', `${student(id, studentId)}/erasure`, { code } satisfies Body<'eraseStudent'>)
export const addGuardian = (id: string, studentId: string, body: GuardianInput) =>
  send<Student>('POST', `${student(id, studentId)}/guardians`, body)
export const updateGuardian = (id: string, studentId: string, guardianId: string, body: Body<'updateGuardian'>) =>
  send<Student>('PATCH', `${student(id, studentId)}/guardians/${guardianId}`, body)
export const removeGuardian = (id: string, studentId: string, guardianId: string) =>
  send<Student>('DELETE', `${student(id, studentId)}/guardians/${guardianId}`)
export const inviteGuardian = (id: string, studentId: string, guardianId: string) =>
  send<CreatedGuardianInvitation>('POST', `${student(id, studentId)}/guardians/${guardianId}/invitation`)
export const withdrawGuardianInvitation = (id: string, studentId: string, guardianId: string) =>
  send<Student>('DELETE', `${student(id, studentId)}/guardians/${guardianId}/invitation`)
export const revokeGuardianAccess = (id: string, studentId: string, guardianId: string) =>
  send<Student>('DELETE', `${student(id, studentId)}/guardians/${guardianId}/access`)
export const recordConsent = (id: string, studentId: string, body: Body<'recordConsent'>) =>
  send<Student>('POST', `${student(id, studentId)}/consents`, body)
export const getConsentForm = (id: string, signal?: AbortSignal) =>
  send<ConsentForm>('GET', `${organization(id)}/consent-form`, undefined, signal)

/** Everything of an organization as Excel files, for a plain link to download. */
export const exportUrl = (organizationId: string, what: 'learning' | 'finance') =>
  `/v1/organizations/${organizationId}/exports/${what}`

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

export const classImportTemplateUrl = '/v1/class-import-template'
export const previewClassImport = async (id: string, file: Blob) =>
  (await send<Schemas['ClassImportPreview']>('POST', `${organization(id)}/class-imports/preview`, file)).rows
export const importClasses = (id: string, file: Blob) =>
  send<ImportResult>('POST', `${organization(id)}/class-imports`, file)

const classUrl = (id: string, classId: string) => `${organization(id)}/classes/${encodeURIComponent(classId)}`
const sessionUrl = (id: string, sessionId: string) => `${organization(id)}/sessions/${encodeURIComponent(sessionId)}`

export const listClasses = async (id: string, ended: boolean, signal?: AbortSignal) =>
  (
    await send<Schemas['ClassList']>(
      'GET',
      `${organization(id)}/classes${ended ? '?ended=true' : ''}`,
      undefined,
      signal,
    )
  ).classes
export const getClassOptions = (id: string, signal?: AbortSignal) =>
  send<ClassOptions>('GET', `${organization(id)}/class-options`, undefined, signal)
export const createClass = (id: string, body: Body<'createClass'>) =>
  send<Class>('POST', `${organization(id)}/classes`, body)
export const getClass = (id: string, classId: string, signal?: AbortSignal) =>
  send<Class>('GET', classUrl(id, classId), undefined, signal)
export const updateClass = (id: string, classId: string, body: Body<'updateClass'>) =>
  send<Class>('PATCH', classUrl(id, classId), body)
export const setClassSchedule = (id: string, classId: string, body: ScheduleInput) =>
  send<Class>('PUT', `${classUrl(id, classId)}/schedule`, body)
export const endClass = (id: string, classId: string, body: Body<'endClass'>) =>
  send<Class>('POST', `${classUrl(id, classId)}/end`, body)
export const enrollStudents = (id: string, classId: string, body: Body<'enrollStudents'>) =>
  send<Class>('POST', `${classUrl(id, classId)}/enrollments`, body)
export const changeEnrollment = (id: string, classId: string, enrollmentId: string, body: EnrollmentChange) =>
  send<Class>('POST', `${classUrl(id, classId)}/enrollments/${enrollmentId}/changes`, body)

export const listSessions = async (id: string, from: string, to: string, classId: string, signal?: AbortSignal) => {
  const query = new URLSearchParams({ from, to, ...(classId && { class_id: classId }) })
  return (await send<Schemas['SessionList']>('GET', `${organization(id)}/sessions?${query}`, undefined, signal))
    .sessions
}
export const addSession = (id: string, classId: string, body: SessionTime) =>
  send<Session>('POST', `${classUrl(id, classId)}/sessions`, body)
export const moveSession = (id: string, sessionId: string, body: SessionTime) =>
  send<Session>('PATCH', sessionUrl(id, sessionId), body)
export const cancelSession = (id: string, sessionId: string, body: Body<'cancelSession'>) =>
  send<Session>('POST', `${sessionUrl(id, sessionId)}/cancel`, body)
export const setSessionTeachers = (id: string, sessionId: string, body: Body<'setSessionTeachers'>) =>
  send<Session>('PUT', `${sessionUrl(id, sessionId)}/teachers`, body)
export const cancelSessions = (id: string, body: Body<'cancelSessions'>) =>
  send<{ canceled: number }>('POST', `${organization(id)}/session-cancellations`, body)
export const getAttendance = (id: string, sessionId: string, signal?: AbortSignal) =>
  send<AttendanceSheet>('GET', `${sessionUrl(id, sessionId)}/attendance`, undefined, signal)
export const bookMakeup = (id: string, missedId: string, studentId: string, body: Body<'bookMakeup'>) =>
  send<AttendanceSheet>('PUT', `${sessionUrl(id, missedId)}/attendance/${studentId}/makeup`, body)
export const cancelMakeup = (id: string, missedId: string, studentId: string, sessionId: string) =>
  send<AttendanceSheet>(
    'DELETE',
    `${sessionUrl(id, missedId)}/attendance/${studentId}/makeup?${new URLSearchParams({ session_id: sessionId })}`,
  )
export const listOwedMakeups = (id: string, signal?: AbortSignal) =>
  send<OwedMakeups>('GET', `${organization(id)}/owed-makeups`, undefined, signal)
export const dismissDroppedMakeup = (id: string, missedId: string, studentId: string, sessionId: string) =>
  send<AttendanceSheet>(
    'DELETE',
    `${sessionUrl(id, missedId)}/attendance/${studentId}/dropped-makeup?${new URLSearchParams({ session_id: sessionId })}`,
  )
export const markAttendance = (id: string, sessionId: string, body: Body<'markAttendance'>) =>
  send<AttendanceSheet>('POST', `${sessionUrl(id, sessionId)}/attendance`, body)

export const listTuitionPolicies = async (id: string, signal?: AbortSignal) =>
  (await send<Schemas['TuitionPolicyList']>('GET', `${organization(id)}/tuition-policies`, undefined, signal)).policies
export const createTuitionPolicy = (id: string, body: Body<'createTuitionPolicy'>) =>
  send<TuitionPolicy>('POST', `${organization(id)}/tuition-policies`, body)
export const updateTuitionPolicy = (id: string, policyId: string, body: Body<'updateTuitionPolicy'>) =>
  send<TuitionPolicy>('PUT', `${organization(id)}/tuition-policies/${policyId}`, body)
export const getClassTuition = (id: string, classId: string, signal?: AbortSignal) =>
  send<ClassTuition>('GET', `${classUrl(id, classId)}/tuition`, undefined, signal)
export const setClassTuition = (id: string, classId: string, body: Body<'setClassTuition'>) =>
  send<ClassTuition>('PUT', `${classUrl(id, classId)}/tuition`, body)
export const setEnrollmentTuition = (id: string, enrollmentId: string, body: Body<'setEnrollmentTuition'>) =>
  send<ClassTuition>('PUT', `${organization(id)}/enrollments/${enrollmentId}/tuition`, body)
export const addOpeningSessions = (id: string, classId: string, body: Body<'addOpeningSessions'>) =>
  send<ClassTuition>('POST', `${classUrl(id, classId)}/opening-sessions`, body)
export const reverseOpeningSessions = (id: string, enrollmentId: string, packageId: string) =>
  send<ClassTuition>('POST', `${organization(id)}/enrollments/${enrollmentId}/opening-sessions/${packageId}/reversal`)
export const settleEnrollment = (id: string, enrollmentId: string, body: Body<'settleEnrollment'>) =>
  send<StudentTuition>('POST', `${organization(id)}/enrollments/${enrollmentId}/settlement`, body)
export const listTuitionTasks = (id: string, signal?: AbortSignal) =>
  send<TuitionTasks>('GET', `${organization(id)}/tuition-tasks`, undefined, signal)
export const createTuitionCharges = (id: string, body: Body<'createTuitionCharges'>) =>
  send<TuitionTasks>('POST', `${organization(id)}/tuition-charges`, body)
export const getTuitionMonth = (id: string, month: string, signal?: AbortSignal) =>
  send<TuitionMonth>('GET', `${organization(id)}/tuition-months/${encodeURIComponent(month)}`, undefined, signal)
export const issueTuitionMonth = (id: string, month: string, body: Body<'issueTuitionMonth'>) =>
  send<TuitionMonth>('POST', `${organization(id)}/tuition-months/${encodeURIComponent(month)}/issue`, body)
export const recalculateCharge = (id: string, chargeId: string, body: Body<'recalculateCharge'>) =>
  send<StudentTuition>('POST', `${organization(id)}/charges/${chargeId}/recalculation`, body)
export const adjustCharge = (id: string, chargeId: string, body: Body<'adjustCharge'>) =>
  send<StudentTuition>('POST', `${organization(id)}/charges/${chargeId}/adjustments`, body)
export const listOpeningDebts = (id: string, signal?: AbortSignal) =>
  send<OpeningDebtList>('GET', `${organization(id)}/opening-debts`, undefined, signal)
export const addOpeningDebts = (id: string, body: Body<'addOpeningDebts'>) =>
  send<OpeningDebtList>('POST', `${organization(id)}/opening-debts`, body)
export const listDebts = (id: string, overdue: boolean, signal?: AbortSignal) =>
  send<DebtList>('GET', `${organization(id)}/debts${overdue ? '?overdue=true' : ''}`, undefined, signal)
export const getStudentTuition = (id: string, studentId: string, signal?: AbortSignal) =>
  send<StudentTuition>('GET', `${student(id, studentId)}/tuition`, undefined, signal)

export const getPaymentAccount = (id: string, signal?: AbortSignal) =>
  send<PaymentAccountSetting>('GET', `${organization(id)}/payment-account`, undefined, signal)
export const setPaymentAccount = (id: string, body: Body<'setPaymentAccount'>) =>
  send<PaymentAccountSetting>('PUT', `${organization(id)}/payment-account`, body)
export const listOpenStatements = async (id: string, signal?: AbortSignal) =>
  (await send<Schemas['OpenStatementList']>('GET', `${organization(id)}/open-statements`, undefined, signal)).statements
const reminderUrl = (id: string, statementId: string) =>
  `${organization(id)}/statements/${encodeURIComponent(statementId)}/reminder`
export const draftReminder = (id: string, statementId: string, signal?: AbortSignal) =>
  send<Reminder>('GET', reminderUrl(id, statementId), undefined, signal)
export const openReminder = (id: string, statementId: string, body: Body<'openReminder'>) =>
  send('POST', reminderUrl(id, statementId), body)
export const listPayments = async (id: string, signal?: AbortSignal) =>
  (await send<Schemas['PaymentList']>('GET', `${organization(id)}/payments`, undefined, signal)).payments
export const recordPayments = (id: string, body: Body<'recordPayments'>) =>
  send<Schemas['PaymentList']>('POST', `${organization(id)}/payments`, body)
export const decidePayment = (id: string, paymentId: string, body: Body<'decidePayment'>) =>
  send<Payment>('POST', `${organization(id)}/payments/${paymentId}/decision`, body)
export const getStudentPayments = (id: string, studentId: string, signal?: AbortSignal) =>
  send<StudentPayments>('GET', `${student(id, studentId)}/payments`, undefined, signal)
export const refundCredit = (id: string, studentId: string, body: Body<'refundCredit'>) =>
  send<StudentPayments>('POST', `${student(id, studentId)}/refunds`, body)
export const reverseRefund = (id: string, refundId: string, body: Body<'reverseRefund'>) =>
  send<StudentPayments>('POST', `${organization(id)}/refunds/${refundId}/reversal`, body)
export const spendCredit = (id: string, studentId: string, body: Body<'useCredit'>) =>
  send<StudentPayments>('POST', `${student(id, studentId)}/credit-use`, body)

export const lookupGuardianInvitation = (body: Body<'lookupGuardianInvitation'>, signal?: AbortSignal) =>
  send<Schemas['GuardianInvitationPreview']>('POST', '/v1/guardian-invitations/lookup', body, signal)
export const acceptGuardianInvitation = (body: Body<'acceptGuardianInvitation'>) =>
  send('POST', '/v1/guardian-invitations/accept', body)
export const listChildren = async (signal?: AbortSignal) =>
  (await send<Schemas['ChildList']>('GET', '/v1/children', undefined, signal)).places
const child = (id: string, studentId: string) => `${organization(id)}/children/${encodeURIComponent(studentId)}`
export const listChildSessions = async (
  id: string,
  studentId: string,
  from: string,
  to: string,
  signal?: AbortSignal,
) =>
  (
    await send<Schemas['ChildSessionList']>(
      'GET',
      `${child(id, studentId)}/sessions?${new URLSearchParams({ from, to })}`,
      undefined,
      signal,
    )
  ).sessions
export const getChildTuition = (id: string, studentId: string, signal?: AbortSignal) =>
  send<ChildTuition>('GET', `${child(id, studentId)}/tuition`, undefined, signal)
