import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import type { Attendance, AttendanceSheet, Session } from './api/client'
import { center, me, open, press, serve, type } from './test/app'

const permissions = ['student.view_own', 'class.view_own', 'attendance.mark_own'] as typeof center.permissions
const signedIn = { 'GET /v1/me': [[200, me({ ...center, role: 'TEACHER', permissions })]] } satisfies Parameters<
  typeof serve
>[0]
const api = '/v1/organizations/c1'
const url = `${api}/sessions/b1/attendance`

const session: Session = {
  id: 'b1',
  class_id: 'k1',
  class_name: 'Toán 6A',
  teachers: ['Cô Lan'],
  date: '2026-12-24',
  start_time: '08:00',
  duration_minutes: 90,
  planned_date: '2026-12-24',
  status: 'SCHEDULED',
  cancel_reason: '',
  unmarked: 2,
}
const student = (id: string, name: string, extra: Partial<Attendance> = {}): Attendance => ({
  student_id: id,
  code: `HS-${id}`,
  full_name: name,
  consent: 'GRANTED',
  status: 'NOT_MARKED',
  version: 0,
  markable: true,
  marked_by: '',
  ...extra,
})
const an = student('s1', 'Nguyễn An', { consent: 'PENDING' })
const binh = student('s2', 'Trần Bình')
const chi = student('s3', 'Lê Chi', { consent: 'WITHDRAWN', markable: false })
const sheet = (students: Attendance[], extra: Partial<AttendanceSheet> = {}): AttendanceSheet => ({
  session,
  can_mark: true,
  ended: false,
  students,
  corrections: [],
  ...extra,
})

beforeEach(() => {
  vi.useFakeTimers({ now: new Date('2026-12-24T01:30:00Z'), toFake: ['Date'] })
})
afterEach(() => {
  vi.useRealTimers()
})

const row = (name: string) => within(screen.getByRole('group', { name }))
const choose = (name: string, status: string) => fireEvent.click(row(name).getByRole('button', { name: status }))
const pressed = (name: string) =>
  row(name)
    .getAllByRole('button')
    .filter((button) => button.getAttribute('aria-pressed') === 'true')
    .map((button) => button.textContent)
const posts = (calls: ReturnType<typeof serve>) => calls.filter((c) => c.route === `POST ${url}`).map((c) => c.body)

test('marks everyone present but one, from the calendar', async () => {
  const saved = [
    { ...an, status: 'PRESENT', version: 1 },
    { ...binh, status: 'LATE', version: 1 },
  ] as Attendance[]
  const calls = serve({
    ...signedIn,
    [`GET ${api}/classes`]: [[200, { classes: [] }]],
    [`GET ${api}/sessions?from=2026-12-21&to=2026-12-27`]: [[200, { sessions: [session] }]],
    [`GET ${url}`]: [[200, sheet([an, binh, chi])]],
    [`POST ${url}`]: [[200, sheet([...saved, chi])]],
  })
  open('/noi-day/c1/lich')
  expect(await screen.findByText('Còn 2 em chưa điểm danh')).toBeInTheDocument()
  fireEvent.click(screen.getByRole('link', { name: 'Điểm danh: Toán 6A, 08:00–09:30' }))

  expect(await screen.findByText('Chưa có đồng ý')).toBeInTheDocument()
  // CON-04: nothing to press for a student whose parent withdrew consent.
  expect(screen.queryByRole('group', { name: 'Lê Chi' })).not.toBeInTheDocument()
  expect(screen.getByText(/không cho dùng dữ liệu của em/)).toBeInTheDocument()

  press('2 em còn lại có mặt')
  choose('Trần Bình', 'Đi muộn')
  fireEvent.click(await screen.findByRole('button', { name: 'Lưu điểm danh 2 em' }))
  expect(await screen.findByText('Đã lưu điểm danh.')).toBeInTheDocument()
  expect(posts(calls)).toEqual([
    {
      marks: [
        { student_id: 's1', status: 'PRESENT', version: 0 },
        { student_id: 's2', status: 'LATE', version: 0 },
      ],
      reason: '',
    },
  ])
})

test('a second tap takes a mark back', async () => {
  serve({ ...signedIn, [`GET ${url}`]: [[200, sheet([an])]] })
  open('/noi-day/c1/lich/b1/diem-danh')
  await screen.findByRole('group', { name: 'Nguyễn An' })
  choose('Nguyễn An', 'Vắng')
  await waitFor(() => expect(pressed('Nguyễn An')).toEqual(['Vắng']))
  choose('Nguyễn An', 'Vắng')
  await waitFor(() => expect(pressed('Nguyễn An')).toEqual([]))
  expect(screen.queryByRole('button', { name: /Lưu điểm danh/ })).not.toBeInTheDocument()
})

test('what was not saved is still there after leaving the page', async () => {
  serve({
    ...signedIn,
    [`GET ${api}/classes`]: [[200, { classes: [] }]],
    [`GET ${api}/sessions?from=2026-12-21&to=2026-12-27`]: [[200, { sessions: [session] }]],
    [`GET ${url}`]: [[200, sheet([an, binh])]],
  })
  open('/noi-day/c1/lich/b1/diem-danh')
  await screen.findByRole('group', { name: 'Nguyễn An' })
  choose('Nguyễn An', 'Vắng')
  fireEvent.click(screen.getByRole('link', { name: 'Về lịch học' }))
  fireEvent.click(await screen.findByRole('link', { name: /^Điểm danh: / }))
  await screen.findByRole('group', { name: 'Nguyễn An' })
  expect(pressed('Nguyễn An')).toEqual(['Vắng'])
  expect(screen.getByRole('button', { name: 'Lưu điểm danh 1 em' })).toBeInTheDocument()
})

test('correcting a lesson that is over asks for a reason', async () => {
  const before = { ...an, status: 'PRESENT', version: 1 } as Attendance
  const calls = serve({
    ...signedIn,
    [`GET ${url}`]: [[200, sheet([before, binh], { ended: true })]],
    [`POST ${url}`]: [
      [
        200,
        sheet([{ ...before, status: 'ABSENT', version: 2 }, binh], {
          ended: true,
          corrections: [
            {
              student_id: 's1',
              old_status: 'PRESENT',
              new_status: 'ABSENT',
              reason: 'Bấm nhầm',
              changed_by: 'Cô Lan',
              changed_at: '2026-12-24T03:00:00Z',
            },
          ],
        }),
      ],
    ],
  })
  open('/noi-day/c1/lich/b1/diem-danh')
  await screen.findByRole('group', { name: 'Nguyễn An' })
  choose('Trần Bình', 'Có mặt')
  await screen.findByRole('button', { name: 'Lưu điểm danh 1 em' })
  expect(screen.queryByLabelText('Lý do sửa')).not.toBeInTheDocument() // Late, but not a correction.
  choose('Trần Bình', 'Có mặt')
  choose('Nguyễn An', 'Vắng')
  await screen.findByLabelText('Lý do sửa')
  type('Lý do sửa', 'Bấm nhầm')
  fireEvent.click(await screen.findByRole('button', { name: 'Lưu điểm danh 1 em' }))
  expect(await screen.findByText('Các lần sửa (1)')).toBeInTheDocument()
  expect(screen.getByText('Nguyễn An: Có mặt thành vắng')).toBeInTheDocument()
  expect(posts(calls)).toEqual([{ marks: [{ student_id: 's1', status: 'ABSENT', version: 1 }], reason: 'Bấm nhầm' }])
})

test('what someone else changed meanwhile is shown, not overwritten', async () => {
  const theirs = { ...an, status: 'EXCUSED', version: 1, marked_by: 'Cô Lan' } as Attendance
  const calls = serve({
    ...signedIn,
    [`GET ${url}`]: [
      [200, sheet([an, binh])],
      [200, sheet([theirs, binh])],
    ],
    [`POST ${url}`]: [
      [409, { code: 'attendance_changed' }],
      [200, sheet([theirs, { ...binh, status: 'PRESENT', version: 1 }])],
    ],
  })
  open('/noi-day/c1/lich/b1/diem-danh')
  await screen.findByRole('group', { name: 'Nguyễn An' })
  press('Tất cả có mặt')
  fireEvent.click(await screen.findByRole('button', { name: 'Lưu điểm danh 2 em' }))
  expect(await screen.findByText(/Danh sách vừa có thay đổi/)).toBeInTheDocument()
  await waitFor(() => expect(pressed('Nguyễn An')).toEqual(['Có phép']))
  expect(pressed('Trần Bình')).toEqual(['Có mặt'])
  fireEvent.click(await screen.findByRole('button', { name: 'Lưu điểm danh 1 em' }))
  await screen.findByText('Đã lưu điểm danh.')
  expect(posts(calls)[1]).toEqual({ marks: [{ student_id: 's2', status: 'PRESENT', version: 0 }], reason: '' })
})

test('an accountant only looks', async () => {
  serve({
    'GET /v1/me': [[200, me({ ...center, role: 'ACCOUNTANT', permissions: ['class.view_own', 'attendance.view'] })]],
    [`GET ${url}`]: [[200, sheet([an], { can_mark: false })]],
  })
  open('/noi-day/c1/lich/b1/diem-danh')
  expect(await screen.findByText('Chưa điểm danh')).toBeInTheDocument()
  expect(screen.queryByRole('group')).not.toBeInTheDocument()
})
