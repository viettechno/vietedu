import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import type { Attendance, AttendanceSheet, OwedLesson, OwedMakeups, Session } from './api/client'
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
  class_visible: true,
  teachers: [{ membership_id: 'm1', display_name: 'Cô Lan', role: 'MAIN', substitute: false }],
  date: '2026-12-24',
  start_time: '08:00',
  duration_minutes: 90,
  planned_date: '2026-12-24',
  status: 'SCHEDULED',
  cancel_reason: '',
  unmarked: 2,
  retired: false,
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
  missed: false,
  makeup: null,
  makeup_for: null,
  overdue: false,
  overdue_amount: null,
  ...extra,
})
const an = student('s1', 'Nguyễn An', { consent: 'PENDING' })
const binh = student('s2', 'Trần Bình')
const chi = student('s3', 'Lê Chi', { consent: 'WITHDRAWN', markable: false })
const sheet = (students: Attendance[], extra: Partial<AttendanceSheet> = {}): AttendanceSheet => ({
  session,
  can_mark: true,
  can_make_up: true,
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

test('says who is overdue, and marks them all the same', async () => {
  const late = { ...binh, overdue: true }
  const calls = serve({
    ...signedIn,
    [`GET ${url}`]: [[200, sheet([an, late])]],
    [`POST ${url}`]: [[200, sheet([an, { ...late, status: 'PRESENT', version: 1 }])]],
  })
  open('/noi-day/c1/lich/b1/diem-danh')
  // Once: only for the one who is overdue. A teacher gets neither the amount nor the way to it.
  expect(await screen.findByText('Quá hạn học phí')).toBeInTheDocument()
  expect(screen.getByText(/^1 em có học phí quá hạn/)).toBeInTheDocument()
  expect(screen.queryByRole('link', { name: /Xem khoản cần thu/ })).not.toBeInTheDocument()

  choose('Trần Bình', 'Có mặt')
  fireEvent.click(await screen.findByRole('button', { name: 'Lưu điểm danh 1 em' }))
  expect(await screen.findByText('Đã lưu điểm danh.')).toBeInTheDocument()
  expect(posts(calls)).toHaveLength(1)
})

test('leads those who take payments to what is overdue', async () => {
  serve({ ...signedIn, [`GET ${url}`]: [[200, sheet([an, { ...binh, overdue: true, overdue_amount: 500_000 }])]] })
  open('/noi-day/c1/lich/b1/diem-danh')
  expect(await screen.findByText('Quá hạn học phí 500.000đ')).toBeInTheDocument()
  expect(screen.getByRole('link', { name: 'Xem khoản cần thu: Trần Bình' })).toHaveAttribute(
    'href',
    '/noi-day/c1/hoc-sinh/s2/thu-tien',
  )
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
    [`GET ${url}`]: [[200, sheet([an], { can_mark: false, can_make_up: false })]],
  })
  open('/noi-day/c1/lich/b1/diem-danh')
  expect(await screen.findByText('Chưa điểm danh')).toBeInTheDocument()
  expect(screen.queryByRole('group')).not.toBeInTheDocument()
})

test('books a makeup for an absent student in another class, then calls it off', async () => {
  const absent = { ...an, status: 'ABSENT', version: 1, missed: true } as Attendance
  const there = { ...session, id: 'b2', class_id: 'k2', class_name: 'Toán 6B', date: '2026-12-26' }
  const booked = {
    ...absent,
    makeup: { session_id: 'b2', class_name: 'Toán 6B', date: '2026-12-26', start_time: '08:00', status: 'NOT_MARKED' },
  } as Attendance
  const calls = serve({
    ...signedIn,
    [`GET ${url}`]: [
      [200, sheet([absent, binh])],
      [200, sheet([absent, binh])], // After the refusal.
      [200, sheet([booked, binh])],
      [200, sheet([absent, binh])],
    ],
    [`GET ${api}/sessions?from=2026-12-24&to=2026-12-30`]: [
      [
        200,
        {
          sessions: [
            session,
            there,
            { ...there, id: 'b3', class_name: 'Toán 6C', status: 'CANCELLED' },
            { ...there, id: 'b4', class_name: 'Dạy thay 6D', class_visible: false },
          ],
        },
      ],
    ],
    [`PUT ${url}/s1/makeup`]: [
      [409, { code: 'already_in_session' }],
      [200, sheet([booked, binh])],
    ],
    [`DELETE ${url}/s1/makeup?session_id=b2`]: [[200, sheet([absent, binh])]],
  })
  open('/noi-day/c1/lich/b1/diem-danh')
  fireEvent.click(await screen.findByRole('button', { name: 'Xếp học bù: Nguyễn An' }))
  expect(await screen.findByRole('button', { name: /Toán 6B/ })).toBeInTheDocument()
  expect(screen.queryByRole('button', { name: /Toán 6[AC]/ })).not.toBeInTheDocument()
  fireEvent.click(screen.getByRole('button', { name: /Toán 6B/ }))
  expect(await screen.findByText(/Em đã có trong danh sách của buổi đó/)).toBeInTheDocument()
  fireEvent.click(screen.getByRole('button', { name: /Toán 6B/ }))
  expect(await screen.findByText('Học bù ở lớp Toán 6B, 26/12/2026 lúc 08:00')).toBeInTheDocument()
  expect(calls.find((c) => c.route === `PUT ${url}/s1/makeup`)?.body).toEqual({ session_id: 'b2', replaces: null })

  fireEvent.click(screen.getByRole('button', { name: 'Bỏ học bù: Nguyễn An' }))
  expect(await screen.findByRole('button', { name: 'Xếp học bù: Nguyễn An' })).toBeInTheDocument()
})

test('a canceled lesson offers makeups, but not where the parent refused', async () => {
  const canceled = sheet(
    [
      { ...an, missed: true },
      { ...chi, missed: true },
    ],
    { session: { ...session, status: 'CANCELLED' }, can_mark: false },
  )
  serve({
    ...signedIn,
    [`GET ${url}`]: [
      [200, sheet([an, chi])],
      [200, canceled],
    ],
    [`POST ${url}`]: [[409, { code: 'conflict' }]],
  })
  open('/noi-day/c1/lich/b1/diem-danh')
  // Tapped, but someone else canceled the lesson before it was saved.
  await screen.findByRole('group', { name: 'Nguyễn An' })
  choose('Nguyễn An', 'Vắng')
  fireEvent.click(await screen.findByRole('button', { name: 'Lưu điểm danh 1 em' }))
  expect(await screen.findByRole('button', { name: 'Xếp học bù: Nguyễn An' })).toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Xếp học bù: Lê Chi' })).not.toBeInTheDocument()
  expect(screen.queryByText('Chưa điểm danh')).not.toBeInTheDocument()
})

test('a guest is shown with the lesson they make up for', async () => {
  const guest = { ...an, makeup_for: { session_id: 'b0', class_name: 'Toán 6B', date: '2026-12-20' } }
  serve({ ...signedIn, [`GET ${url}`]: [[200, sheet([guest])]] })
  open('/noi-day/c1/lich/b1/diem-danh')
  expect(await screen.findByText('Học bù cho buổi 20/12/2026 của lớp Toán 6B')).toBeInTheDocument()
})

test('a makeup booked by a colleague meanwhile is shown before it can be replaced', async () => {
  const absent = { ...an, status: 'ABSENT', version: 1, missed: true } as Attendance
  const makeup = { session_id: 'b9', class_name: 'Toán 6C', date: '2027-01-08', start_time: '18:00' }
  const theirs = { ...absent, makeup: { ...makeup, status: 'NOT_MARKED' } } as Attendance
  const there = { ...session, id: 'b2', class_id: 'k2', class_name: 'Toán 6B' }
  const calls = serve({
    ...signedIn,
    [`GET ${url}`]: [
      [200, sheet([absent])],
      [200, sheet([theirs])],
    ],
    [`GET ${api}/sessions?from=2026-12-24&to=2026-12-30`]: [[200, { sessions: [there] }]],
    [`PUT ${url}/s1/makeup`]: [
      [409, { code: 'attendance_changed' }],
      [200, sheet([theirs])],
    ],
  })
  open('/noi-day/c1/lich/b1/diem-danh')
  fireEvent.click(await screen.findByRole('button', { name: 'Xếp học bù: Nguyễn An' }))
  fireEvent.click(await screen.findByRole('button', { name: /Toán 6B/ }))
  expect(await screen.findByText(/người khác xếp học bù ở lớp Toán 6C, 08\/01\/2027 lúc 18:00/)).toBeInTheDocument()
  press('Vẫn chọn buổi khác')
  fireEvent.click(await screen.findByRole('button', { name: /Toán 6B/ }))
  await screen.findByRole('button', { name: 'Bỏ học bù: Nguyễn An' })
  expect(calls.filter((c) => c.route === `PUT ${url}/s1/makeup`).map((c) => c.body)).toEqual([
    { session_id: 'b2', replaces: null },
    { session_id: 'b2', replaces: 'b9' },
  ])
  // Correcting the absence needs the makeup called off, so that stays in reach.
  choose('Nguyễn An', 'Có mặt')
  await screen.findByRole('button', { name: 'Lưu điểm danh 1 em' })
  expect(screen.getByRole('button', { name: 'Bỏ học bù: Nguyễn An' })).toBeInTheDocument()
})

const dropped = { session_id: 'b7', class_name: 'Toán 6B', date: '2026-12-26', start_time: '18:00', canceled: true }
const owing = (...lessons: Partial<OwedLesson>[]): OwedMakeups => ({
  since: '2026-06-27',
  dropped: lessons.filter((lesson) => lesson.dropped).length,
  students: [
    {
      student_id: 's1',
      code: 'HS-s1',
      full_name: 'Nguyễn An',
      consent: 'GRANTED',
      lessons: lessons.map((lesson) => ({
        session_id: 'b1',
        class_name: 'Toán 6A',
        date: '2026-12-24',
        canceled: false,
        status: 'EXCUSED',
        makeup: null,
        dropped: null,
        ...lesson,
      })),
    },
  ],
})

test('a dropped makeup is announced until the parent has been told', async () => {
  const calls = serve({
    ...signedIn,
    [`GET ${api}/owed-makeups`]: [
      [200, owing({ dropped }, { session_id: 'b2', date: '2026-12-22', canceled: true, status: 'NOT_MARKED' })],
      [200, owing({})],
    ],
    [`DELETE ${url}/s1/dropped-makeup?session_id=b7`]: [[200, sheet([an])]],
  })
  open('/noi-day/c1')
  expect(await screen.findByText(/^1 lượt học bù đã bị bỏ/)).toBeInTheDocument()
  fireEvent.click(screen.getByRole('link', { name: 'Xem các em bị bỏ lượt bù' }))
  expect(await screen.findByText(/lớp Toán 6B, 26\/12\/2026 lúc 18:00 đã bị bỏ vì buổi đó bị hủy/)).toBeInTheDocument()
  expect(screen.getByText('22/12/2026, lớp Toán 6A: trung tâm hủy buổi')).toBeInTheDocument()

  press('Đã báo phụ huynh: Nguyễn An, 24/12/2026')
  await waitFor(() => expect(screen.queryByText(/đã bị bỏ vì/)).not.toBeInTheDocument())
  expect(screen.getByText('24/12/2026, lớp Toán 6A: có phép')).toBeInTheDocument()
  expect(calls.filter((c) => c.route.startsWith('DELETE'))).toHaveLength(1)
})

test('books a makeup from the list of who is owed one, and comes back to it', async () => {
  const absent = { ...an, status: 'EXCUSED', version: 1, missed: true } as Attendance
  const there = { ...session, id: 'b2', class_id: 'k2', class_name: 'Toán 6B' }
  serve({
    ...signedIn,
    [`GET ${api}/owed-makeups`]: [
      [200, owing({})],
      [200, { ...owing(), students: [] }],
    ],
    [`GET ${url}`]: [[200, sheet([absent])]],
    [`GET ${api}/sessions?from=2026-12-24&to=2026-12-30`]: [[200, { sessions: [there] }]],
    [`PUT ${url}/s1/makeup`]: [[200, sheet([absent])]],
  })
  open('/noi-day/c1/hoc-bu')
  fireEvent.click(await screen.findByRole('link', { name: 'Xếp học bù: Nguyễn An, 24/12/2026' }))
  fireEvent.click(await screen.findByRole('button', { name: /Toán 6B/ }))
  expect(await screen.findByText('Không em nào còn nợ buổi bù.')).toBeInTheDocument()
})

test('who only views attendance cannot book makeups', async () => {
  const views = { ...center, permissions: ['class.view_own', 'attendance.view'] as typeof center.permissions }
  serve({
    'GET /v1/me': [[200, me(views)]],
    [`GET ${api}/owed-makeups`]: [[200, owing({ dropped })]],
  })
  open('/noi-day/c1/hoc-bu')
  await screen.findByText(/đã bị bỏ vì/)
  expect(screen.queryByRole('link', { name: /Xếp học bù/ })).not.toBeInTheDocument()
  expect(screen.queryByRole('button', { name: /Đã báo/ })).not.toBeInTheDocument()
})
