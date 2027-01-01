import { randomInt, randomUUID } from 'node:crypto'
import { request, type APIRequestContext, type Page } from '@playwright/test'
import type { components } from '../../../web/src/api/schema'
import { firstOfLastMonth, lastMonth } from './dates'
import { apiURL } from './settings'

type Schemas = components['schemas']
export type Student = Schemas['Student']
export type Class = Schemas['Class']
export type Session = Schemas['Session']

export const password = 'mat khau du dai'

/** An email that no earlier run used. The TLD .test never belongs to anybody. */
export const unique = (name: string) => `${name}.${randomUUID().slice(0, 8)}@example.test`

export const tokenOf = (link: string) => link.slice(link.indexOf('#') + 1)

let phones = randomInt(10_000_000)
export const phone = () => `09${String(phones++).padStart(8, '0')}`

/**
 * Someone with an account, who acts through the API. Only for what a scenario
 * needs first: what it is about happens in the browser.
 */
export class Person {
  private org = ''

  private constructor(
    private readonly http: APIRequestContext,
    readonly email: string,
  ) {}

  static async register(name: string) {
    const http = await request.newContext({
      baseURL: apiURL,
      // An address of their own, because the server limits how often one address may try.
      extraHTTPHeaders: { 'X-Forwarded-For': `10.${randomInt(256)}.${randomInt(256)}.${randomInt(1, 255)}` },
    })
    const person = new Person(http, unique('nguoi'))
    await person.post('/v1/auth/register', { email: person.email, password, display_name: name })
    return person
  }

  /** A center with its owner. */
  static async owner(center = 'Trung tâm Sao Mai') {
    const owner = await Person.register('Cô Chủ')
    const { organization_id: id } = await owner.post<Schemas['Membership']>('/v1/organizations', {
      kind: 'CENTER',
      name: center,
    })
    owner.org = id
    return owner
  }

  get id() {
    return this.org
  }

  /** Where the center is in the web app. */
  get home() {
    return `/noi-day/${this.org}`
  }

  private async send<T>(method: string, path: string, data?: unknown): Promise<T> {
    const url = path.startsWith('/v1/') ? path : `/v1/organizations/${this.org}${path}`
    const answer = await this.http.fetch(url, { method, data })
    if (!answer.ok()) throw new Error(`${method} ${path}: ${answer.status()} ${await answer.text()}`)
    return (answer.status() === 204 ? undefined : await answer.json()) as T
  }

  get = <T>(path: string) => this.send<T>('GET', path)
  post = <T = unknown>(path: string, data?: unknown) => this.send<T>('POST', path, data)
  put = <T = unknown>(path: string, data?: unknown) => this.send<T>('PUT', path, data)

  /** Opens the browser as this person. Cookies do not tell ports apart, so the web app has the same session. */
  async signIn(page: Page) {
    await page.context().addCookies((await this.http.storageState()).cookies)
  }

  async hire(role: Schemas['StaffRole'], name: string) {
    const hired = await Person.register(name)
    const { link } = await this.post<Schemas['CreatedInvitation']>('/invitations', { email: hired.email, role })
    await hired.post('/v1/invitations/accept', { token: tokenOf(link) })
    hired.org = this.org
    return hired
  }

  student(name: string) {
    return this.post<Student>('/students', {
      full_name: name,
      guardian: { full_name: `Mẹ ${name}`, relation: 'MOTHER', phone: phone(), email: '' },
    })
  }

  /** A class with a lesson on each of the first days of the last month, which is over. */
  async pastClass(name: string, lessons: number, monthly?: number) {
    const slots = [1, 2, 3, 4, 5, 6, 7].map((weekday) => ({ weekday, start_time: '18:00', duration_minutes: 90 }))
    const created = await this.post<Class>('/classes', {
      name,
      subject: 'Toán',
      teachers: [],
      schedule: { from: firstOfLastMonth(), to: firstOfLastMonth(lessons - 1), slots },
    })
    if (monthly) {
      const policy = await this.post<Schemas['TuitionPolicy']>('/tuition-policies', {
        name: `Học phí ${name}`,
        method: 'MONTHLY',
        terms: { amount: monthly, monthly_due: 'START' },
      })
      await this.put(`/classes/${created.id}/tuition`, { policy_id: policy.id, period_day: 1 })
    }
    return created
  }

  enroll(opened: Class, students: Student[]) {
    const body = { student_ids: students.map((student) => student.id), starts_on: firstOfLastMonth() }
    return this.post<Class>(`/classes/${opened.id}/enrollments`, body)
  }

  async lessons(opened: Class) {
    const query = `from=${firstOfLastMonth()}&to=${firstOfLastMonth(27)}&class_id=${opened.id}`
    return (await this.get<Schemas['SessionList']>(`/sessions?${query}`)).sessions
  }

  /** A student who owes the last month. */
  async owing(name: string, amount: number) {
    const student = await this.student(name)
    await this.enroll(await this.pastClass(`Lớp ${name}`, 4, amount), [student])
    const month = `/tuition-months/${lastMonth()}`
    const { revision } = await this.get<Schemas['TuitionMonth']>(month)
    await this.post(`${month}/issue`, { revision, due_on: firstOfLastMonth(70), excluded: [] })
    return student
  }

  /** What a student owes from before the center used the app. Unlike other debts it may be overdue at once. */
  owingFromBefore(student: Student, amount: number, due: string) {
    return this.post('/opening-debts', { due_on: due, debts: [{ student_id: student.id, amount, note: '' }] })
  }

  /** Makes someone teach one lesson. */
  async assign(lesson: Session, teacher: Person) {
    const { members } = await this.get<Schemas['StaffList']>('/staff')
    const found = members.find((member) => member.email === teacher.email)!
    await this.put(`/sessions/${lesson.id}/teachers`, { teachers: [{ membership_id: found.id, role: 'MAIN' }] })
  }

  useAccount() {
    const account = { bank_bin: '970436', account_number: '0011002233', account_holder: 'Nguyen Thi Dao' }
    return this.put('/payment-account', account)
  }

  /** The secret link that shows a student to their parent. */
  async parentLink(student: Student) {
    const path = `/students/${student.id}/guardians/${student.guardians[0].id}/invitation`
    return (await this.post<Schemas['CreatedGuardianInvitation']>(path)).link
  }
}
