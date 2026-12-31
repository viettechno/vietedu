import { fireEvent, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import type { Class, ClassImportRow, ClassOptions, Enrollment, Session } from './api/client'
import { describeEnrollment } from './lib/classes'
import { addDays, mondayOf, showTime, weekdayOf } from './lib/dates'
import { center, me, open, press, serve, type } from './test/app'

const permissions = [
  ...center.permissions,
  'student.view_own',
  'student.view',
  'student.manage',
  'class.view_own',
  'class.view',
  'class.manage',
] as typeof center.permissions
const signedIn = { 'GET /v1/me': [[200, me({ ...center, permissions })]] } satisfies Parameters<typeof serve>[0]
const api = '/v1/organizations/c1'

const period = { id: 'e1', starts_on: '2026-12-01', ends_on: '', paused_from: '', paused_to: '' }
const an: Enrollment = {
  ...period,
  status: 'ACTIVE',
  student_id: 's1',
  code: 'HS0001',
  full_name: 'Nguyễn An',
  consent: 'PENDING',
}
const toan: Class = {
  id: 'k1',
  name: 'Toán 6A',
  subject: 'Toán',
  course: 'Toán 6',
  status: 'ACTIVE',
  teachers: [{ membership_id: 'm1', display_name: 'Cô Lan', role: 'MAIN', active: true }],
  schedule: [{ weekday: 2, start_time: '18:00', duration_minutes: 90, valid_from: '2026-12-01', valid_to: '' }],
  students: 1,
  pending: 0,
  needs_approval: false,
  enrollments: [an],
}
const options: ClassOptions = {
  subjects: [{ name: 'Toán', courses: ['Toán 6'] }],
  teachers: [
    { membership_id: 'm0', display_name: 'An', role: 'OWNER', is_self: true },
    { membership_id: 'm1', display_name: 'Cô Lan', role: 'TEACHER', is_self: false },
  ],
}
const buoi: Session = {
  id: 'b1',
  class_id: 'k1',
  class_name: 'Toán 6A',
  class_visible: true,
  teachers: [{ membership_id: 'm1', display_name: 'Cô Lan', role: 'MAIN', substitute: false }],
  date: '2026-12-24',
  start_time: '18:00',
  duration_minutes: 90,
  planned_date: '2026-12-22',
  status: 'SCHEDULED',
  cancel_reason: '',
  unmarked: 0,
  retired: false,
}

beforeEach(() => {
  vi.useFakeTimers({ now: new Date('2026-12-24T01:00:00Z'), toFake: ['Date'] })
})
afterEach(() => {
  vi.useRealTimers()
})

const bodies = (calls: ReturnType<typeof serve>, method: string) =>
  calls.filter((call) => call.route.startsWith(`${method} ${api}`)).map((call) => call.body)

test('dates do not depend on the time zone of the phone', () => {
  expect(addDays('2026-12-31', 1)).toBe('2027-01-01')
  expect(weekdayOf('2026-12-27')).toBe(7)
  expect(mondayOf('2026-12-27')).toBe('2026-12-21')
  expect(showTime('23:00', 90)).toBe('23:00–00:30')
})

test('an enrollment is described by its dates', () => {
  expect(describeEnrollment({ ...period, status: 'ACTIVE' })).toBe('Học từ 01/12/2026')
  expect(describeEnrollment({ ...period, status: 'ACTIVE', starts_on: '2026-12-30' })).toMatch('Bắt đầu học ngày')
  expect(describeEnrollment({ ...period, status: 'ACTIVE', paused_from: '2026-12-20', paused_to: '2026-12-27' })).toBe(
    'Học lại từ 28/12/2026',
  )
  expect(describeEnrollment({ ...period, status: 'WITHDRAWN', ends_on: '2026-12-31' })).toMatch('Học hết ngày')
  expect(describeEnrollment({ ...period, status: 'WITHDRAWN' })).toBe('Đã rút trước khi học')
})

test('creates a class with teachers and a weekly schedule', async () => {
  const calls = serve({
    ...signedIn,
    [`GET ${api}/class-options`]: [[200, options]],
    [`POST ${api}/classes`]: [
      [400, { code: 'overlapping_slots', field: 'slots' }],
      [201, toan],
    ],
  })
  open('/noi-day/c1/lop/them')
  await screen.findByLabelText('Tên lớp')
  type('Tên lớp', 'Toán 6A')
  type('Môn', 'Toán')
  type('Người thứ 1', 'm1')
  type('Buổi 1', '2')
  press('Thêm buổi trong tuần')
  type('Giờ bắt đầu buổi 2', '08:30')
  press('Tạo lớp')
  expect(await screen.findByText('Có hai buổi trong tuần trùng giờ nhau.')).toBeInTheDocument()
  press('Tạo lớp')

  expect(await screen.findByRole('heading', { name: 'Toán 6A' })).toBeInTheDocument()
  expect(bodies(calls, 'POST')[1]).toEqual({
    name: 'Toán 6A',
    subject: 'Toán',
    course: '',
    teachers: [{ membership_id: 'm1', role: 'MAIN' }],
    schedule: {
      from: '2026-12-24',
      to: '',
      slots: [
        { weekday: 2, start_time: '18:00', duration_minutes: 90 },
        { weekday: 3, start_time: '08:30', duration_minutes: 90 },
      ],
    },
  })
})

test('someone who teaches alone is the teacher, without being asked', async () => {
  const calls = serve({
    'GET /v1/me': [[200, me({ ...center, organization_kind: 'INDIVIDUAL', permissions })]],
    [`GET ${api}/class-options`]: [[200, options]],
    [`POST ${api}/classes`]: [[201, toan]],
  })
  open('/noi-day/c1/lop/them')
  await screen.findByLabelText('Tên lớp')
  expect(screen.queryByText('Người dạy')).not.toBeInTheDocument()
  type('Tên lớp', 'Toán 6A')
  type('Môn', 'Toán')
  press('Bỏ buổi 1')
  press('Tạo lớp')
  await screen.findByRole('heading', { name: 'Toán 6A' })
  const body = bodies(calls, 'POST')[0]
  expect(body).toMatchObject({ teachers: [{ membership_id: 'm0', role: 'MAIN' }] })
  expect(body).not.toHaveProperty('schedule')
})

test('editing a class sends only what was changed', async () => {
  const calls = serve({
    ...signedIn,
    [`GET ${api}/classes/k1`]: [[200, toan]],
    [`GET ${api}/class-options`]: [[200, options]],
    [`PATCH ${api}/classes/k1`]: [[200, { ...toan, name: 'Toán 6B' }]],
  })
  open('/noi-day/c1/lop/k1')
  fireEvent.click(await screen.findByRole('button', { name: 'Sửa lớp' }))
  await screen.findByLabelText('Tên lớp')
  type('Tên lớp', 'Toán 6B')
  press('Lưu')
  await screen.findByRole('heading', { name: 'Toán 6B' })
  expect(bodies(calls, 'PATCH')).toEqual([{ name: 'Toán 6B' }])
})

test('a schedule that ends where the next one begins does not end the class', async () => {
  const slot = { weekday: 2, start_time: '18:00', duration_minutes: 90 }
  const calls = serve({
    ...signedIn,
    [`GET ${api}/classes/k1`]: [
      [
        200,
        {
          ...toan,
          schedule: [
            { ...slot, valid_from: '2026-12-01', valid_to: '2027-01-10' },
            { ...slot, weekday: 4, valid_from: '2027-01-11', valid_to: '' },
          ],
        },
      ],
    ],
    [`PUT ${api}/classes/k1/schedule`]: [[200, toan]],
  })
  open('/noi-day/c1/lop/k1')
  fireEvent.click(await screen.findByRole('button', { name: 'Đổi lịch' }))
  expect(screen.getByText(/đặt trước một lịch khác từ 11\/01\/2027/)).toBeInTheDocument()
  press('Lưu')
  await screen.findByRole('heading', { name: 'Toán 6A' })
  expect(bodies(calls, 'PUT')).toEqual([{ from: '2026-12-24', to: '', slots: [slot] }])
})

test('changing the schedule of a class that has not started keeps its first day', async () => {
  const slot = { weekday: 1, start_time: '18:00', duration_minutes: 90 }
  const planned = [
    { ...slot, valid_from: '2027-01-11', valid_to: '2027-01-31' },
    { ...slot, weekday: 3, valid_from: '2027-02-01', valid_to: '' },
  ]
  const calls = serve({
    ...signedIn,
    [`GET ${api}/classes/k1`]: [[200, { ...toan, schedule: planned }]],
    [`PUT ${api}/classes/k1/schedule`]: [[200, toan]],
  })
  open('/noi-day/c1/lop/k1')
  fireEvent.click(await screen.findByRole('button', { name: 'Đổi lịch' }))
  press('Lưu')
  await screen.findByRole('heading', { name: 'Toán 6A' })
  expect(bodies(calls, 'PUT')).toEqual([{ from: '2027-01-11', to: '', slots: [slot] }])
})

test('someone whose last day is ahead is still in the class', async () => {
  serve({
    ...signedIn,
    [`GET ${api}/classes/k1`]: [
      [200, { ...toan, enrollments: [{ ...an, status: 'WITHDRAWN', ends_on: '2026-12-31' }] }],
    ],
  })
  open('/noi-day/c1/lop/k1')
  expect(await screen.findByText('Học hết ngày 31/12/2026 rồi nghỉ')).toBeVisible()
  expect(screen.queryByText(/Đã nghỉ hoặc học xong/)).not.toBeInTheDocument()
})

test('chosen students stay chosen while searching for others', async () => {
  const student = { code: 'HS', birth_date: '', archived: false, consent: 'GRANTED', guardians: [] }
  const page = (...students: object[]) => ({ students, total: students.length, missing_consent: 0 })
  const calls = serve({
    ...signedIn,
    [`GET ${api}/classes/k1`]: [[200, toan]],
    [`GET ${api}/students?page=1`]: [
      [200, page({ ...student, id: 's1', full_name: 'Nguyễn An' }, { ...student, id: 's2', full_name: 'Trần Bình' })],
    ],
    [`GET ${api}/students?page=1&q=chi`]: [[200, page({ ...student, id: 's3', full_name: 'Lê Chi' })]],
    [`POST ${api}/classes/k1/enrollments`]: [[201, { ...toan, students: 3 }]],
  })
  open('/noi-day/c1/lop/k1/ghi-danh')
  fireEvent.click(await screen.findByLabelText(/Trần Bình/))
  expect(screen.queryByLabelText(/Nguyễn An/)).not.toBeInTheDocument() // Already in the class.
  type('Tìm học sinh', 'chi')
  fireEvent.click(await screen.findByLabelText(/Lê Chi/))
  await waitFor(() => expect(screen.queryByLabelText(/Trần Bình/)).not.toBeInTheDocument())
  press('Thêm 2 học sinh')
  await screen.findByRole('heading', { name: 'Học sinh (3)' })
  expect(bodies(calls, 'POST')).toEqual([{ student_ids: ['s2', 's3'], starts_on: '2026-12-24' }])
})

test('moves a student to another class', async () => {
  const calls = serve({
    ...signedIn,
    [`GET ${api}/classes/k1`]: [[200, toan]],
    [`GET ${api}/classes`]: [[200, { classes: [toan, { ...toan, id: 'k2', name: 'Toán 6B' }] }]],
    [`POST ${api}/classes/k1/enrollments/e1/changes`]: [
      [200, { ...toan, students: 0, enrollments: [{ ...an, status: 'WITHDRAWN', ends_on: '2026-12-23' }] }],
    ],
  })
  open('/noi-day/c1/lop/k1')
  fireEvent.click(await screen.findByRole('button', { name: 'Thay đổi: Nguyễn An' }))
  expect(screen.queryByLabelText('Học lại')).not.toBeInTheDocument()
  fireEvent.click(screen.getByLabelText('Chuyển sang lớp khác'))
  await screen.findByRole('option', { name: 'Toán 6B' })
  type('Lớp mới', 'k2')
  press('Lưu')
  expect(await screen.findByText('Đã nghỉ hoặc học xong (1)')).toBeInTheDocument()
  expect(bodies(calls, 'POST')).toEqual([{ action: 'TRANSFER', on: '2026-12-24', to_class_id: 'k2' }])
})

test('the calendar shows a week, and a session can be canceled with a reason', async () => {
  const week = `GET ${api}/sessions?from=2026-12-21&to=2026-12-27`
  const calls = serve({
    ...signedIn,
    [`GET ${api}/classes`]: [[200, { classes: [toan] }]],
    [week]: [
      [200, { sessions: [buoi] }],
      [200, { sessions: [{ ...buoi, status: 'CANCELLED', cancel_reason: 'Nghỉ lễ' }] }],
    ],
    [`GET ${api}/sessions?from=2026-12-28&to=2027-01-03`]: [[200, { sessions: [] }]],
    [`POST ${api}/sessions/b1/cancel`]: [[200, buoi]],
  })
  open('/noi-day/c1/lich')
  expect(await screen.findByText('18:00–19:30')).toBeInTheDocument()
  expect(screen.getByRole('heading', { name: /Thứ Năm, 24\/12.*Hôm nay/ })).toBeInTheDocument()
  expect(screen.getByText('Dời từ 22/12/2026')).toBeInTheDocument()

  press('Dời hoặc hủy: Toán 6A, 18:00–19:30')
  type('Lý do hủy', 'Nghỉ lễ')
  press('Hủy buổi học')
  expect(await screen.findByText('Đã hủy: Nghỉ lễ')).toBeInTheDocument()
  expect(bodies(calls, 'POST')).toEqual([{ reason: 'Nghỉ lễ' }])

  press('Tuần sau')
  expect(await screen.findByText('Tuần này không có buổi học.')).toBeInTheDocument()
})

test('someone else teaches one lesson, with a warning when they are busy', async () => {
  const week = `GET ${api}/sessions?from=2026-12-21&to=2026-12-27`
  const mine = { membership_id: 'm0', display_name: 'An', role: 'MAIN' } as const
  const busy: Session = {
    ...buoi,
    id: 'b2',
    class_name: 'Văn 7',
    start_time: '19:00',
    teachers: [{ ...mine, substitute: false }],
  }
  const calls = serve({
    ...signedIn,
    [`GET ${api}/classes`]: [[200, { classes: [toan] }]],
    [`GET ${api}/class-options`]: [[200, options]],
    [week]: [
      [200, { sessions: [buoi] }],
      [200, { sessions: [{ ...buoi, teachers: [{ ...mine, substitute: true }] }] }],
    ],
    [`GET ${api}/sessions?from=2026-12-24&to=2026-12-24`]: [[200, { sessions: [buoi, busy] }]],
    [`PUT ${api}/sessions/b1/teachers`]: [[200, buoi]],
  })
  open('/noi-day/c1/lich')
  fireEvent.click(await screen.findByRole('button', { name: 'Đổi người dạy: Toán 6A, 18:00–19:30' }))
  await screen.findByRole('option', { name: 'An' })
  expect(screen.queryByText(/đã có buổi/)).not.toBeInTheDocument()
  type('Người thứ 1', 'm0')
  expect(await screen.findByText(/An đã có buổi 19:00–20:30 của lớp Văn 7/)).toBeInTheDocument()
  press('Lưu')
  expect(await screen.findByText('An (dạy thay)')).toBeInTheDocument()
  expect(bodies(calls, 'PUT')).toEqual([{ teachers: [{ membership_id: 'm0', role: 'MAIN' }] }])
})

test('a substitute marks the lesson but cannot open the class', async () => {
  serve({
    'GET /v1/me': [[200, me({ ...center, role: 'TEACHER', permissions: ['class.view_own', 'attendance.mark_own'] })]],
    [`GET ${api}/classes`]: [[200, { classes: [] }]],
    [`GET ${api}/sessions?from=2026-12-21&to=2026-12-27`]: [[200, { sessions: [{ ...buoi, class_visible: false }] }]],
  })
  open('/noi-day/c1/lich')
  expect(await screen.findByRole('link', { name: /^Điểm danh: Toán 6A/ })).toBeInTheDocument()
  expect(screen.queryByRole('link', { name: 'Toán 6A' })).not.toBeInTheDocument()
  expect(screen.queryByRole('button', { name: /Đổi người dạy/ })).not.toBeInTheDocument()
})

test('teachers can look at a class but not change it', async () => {
  serve({
    'GET /v1/me': [[200, me({ ...center, role: 'TEACHER', permissions: ['student.view_own', 'class.view_own'] })]],
    [`GET ${api}/classes/k1`]: [[200, toan]],
  })
  open('/noi-day/c1/lop/k1')
  await screen.findByRole('link', { name: /Nguyễn An/ })
  expect(screen.queryByRole('link', { name: 'Thêm học sinh vào lớp' })).not.toBeInTheDocument()
  for (const name of ['Sửa lớp', 'Đổi lịch', 'Thay đổi: Nguyễn An', 'Kết thúc lớp']) {
    expect(screen.queryByRole('button', { name })).not.toBeInTheDocument()
  }
})

test('cancels the lessons of a holiday for the classes that were chosen', async () => {
  const van = { ...toan, id: 'k2', name: 'Văn 6A' }
  const tet = { ...buoi, date: '2027-02-04', planned_date: '2027-02-04' }
  const canceled = { ...tet, status: 'CANCELLED' as const, cancel_reason: 'Nghỉ Tết' }
  const other = { ...tet, id: 'b3', class_id: 'k2', class_name: 'Văn 6A' }
  const calls = serve({
    ...signedIn,
    [`GET ${api}/classes`]: [[200, { classes: [toan, van] }]],
    [`GET ${api}/sessions?from=2027-02-01&to=2027-02-14`]: [
      [200, { sessions: [tet, { ...tet, id: 'b2' }, other] }],
      [200, { sessions: [tet, other, { ...tet, id: 'b4', status: 'COMPLETED' }] }],
      [200, { sessions: [canceled, other] }],
    ],
    [`POST ${api}/session-cancellations`]: [
      [409, { code: 'sessions_changed' }],
      [200, { canceled: 1 }],
    ],
  })
  open('/noi-day/c1/lich/nghi')
  await screen.findByLabelText('Nghỉ từ ngày')
  type('Nghỉ từ ngày', '2027-02-01')
  type('Đến hết ngày', '2027-01-31')
  expect(screen.getByRole('alert')).toHaveTextContent('Ngày cuối phải sau ngày đầu.')
  type('Đến hết ngày', '2027-02-14')

  fireEvent.click(await screen.findByRole('checkbox', { name: 'Văn 6A, 1 buổi' }))
  type('Lý do nghỉ', 'Nghỉ Tết')
  press('Tiếp tục với 2 buổi')
  expect(bodies(calls, 'POST')).toEqual([])
  expect(screen.getByRole('alert')).toHaveTextContent('Hủy 2 buổi của 1 lớp, từ 01/02/2027 đến 14/02/2027?')

  // Someone marked one of them meanwhile: look again before canceling the rest.
  press('Hủy 2 buổi')
  expect(await screen.findByText(/Lịch học vừa có thay đổi/)).toBeInTheDocument()
  expect(await screen.findByText(/^1 buổi trong những ngày này đã điểm danh/)).toBeInTheDocument()
  press('Tiếp tục với 1 buổi')
  press('Hủy 1 buổi')
  expect(await screen.findByText('Đã hủy 1 buổi.')).toBeInTheDocument()
  await waitFor(() => expect(screen.queryByRole('checkbox', { name: /Toán 6A/ })).not.toBeInTheDocument())
  expect(screen.getByRole('checkbox', { name: 'Văn 6A, 1 buổi' })).not.toBeChecked()
  expect(bodies(calls, 'POST')).toEqual([
    { session_ids: ['b1', 'b2'], reason: 'Nghỉ Tết' },
    { session_ids: ['b1'], reason: 'Nghỉ Tết' },
  ])
})

test('a class that a colleague just ended drops out of the holiday', async () => {
  const van = { ...toan, id: 'k2', name: 'Văn 6A' }
  const tet = { ...buoi, date: '2027-02-04', planned_date: '2027-02-04' }
  const other = { ...tet, id: 'b3', class_id: 'k2', class_name: 'Văn 6A' }
  const calls = serve({
    ...signedIn,
    [`GET ${api}/classes`]: [
      [200, { classes: [toan, van] }],
      [200, { classes: [toan] }],
    ],
    [`GET ${api}/sessions?from=2027-02-01&to=2027-02-14`]: [[200, { sessions: [tet, other] }]],
    [`POST ${api}/session-cancellations`]: [
      [409, { code: 'class_ended' }],
      [200, { canceled: 1 }],
    ],
  })
  open('/noi-day/c1/lich/nghi')
  await screen.findByLabelText('Nghỉ từ ngày')
  type('Nghỉ từ ngày', '2027-02-01')
  type('Đến hết ngày', '2027-02-14')
  await screen.findByRole('checkbox', { name: 'Văn 6A, 1 buổi' })
  type('Lý do nghỉ', 'Nghỉ Tết')
  press('Tiếp tục với 2 buổi')
  press('Hủy 2 buổi')
  fireEvent.click(await screen.findByRole('button', { name: 'Tiếp tục với 1 buổi' }))
  press('Hủy 1 buổi')
  expect(await screen.findByText('Đã hủy 1 buổi.')).toBeInTheDocument()
  expect(bodies(calls, 'POST')).toEqual([
    { session_ids: ['b1', 'b3'], reason: 'Nghỉ Tết' },
    { session_ids: ['b1'], reason: 'Nghỉ Tết' },
  ])
})

const row: ClassImportRow = {
  row: 2,
  status: 'READY',
  name: 'Toán 6A',
  subject: 'Toán',
  course: 'Toán 6',
  teachers: [{ display_name: 'Cô Lan', role: 'MAIN' }],
  unknown_teachers: ['Minh'],
  schedule: 'T2 18h-19h30',
  slots: [{ weekday: 1, start_time: '18:00', duration_minutes: 90 }],
  from: '2026-12-01',
  to: '',
  errors: [],
}

test('classes in an Excel file are previewed as they were understood, then created', async () => {
  const calls = serve({
    ...signedIn,
    [`POST ${api}/class-imports/preview`]: [
      [
        200,
        {
          rows: [
            row,
            { ...row, row: 3, name: 'Văn 7', status: 'DUPLICATE' },
            {
              ...row,
              row: 4,
              name: 'Lý 8',
              status: 'ERROR',
              schedule: 'T2-T6 18h',
              slots: [],
              errors: [{ column: 'schedule', code: 'invalid_schedule' }],
            },
          ],
        },
      ],
    ],
    [`POST ${api}/class-imports`]: [[201, { added: 1, duplicates_skipped: 1, errors_skipped: 1 }]],
  })
  open('/noi-day/c1/lop/nhap-excel')

  fireEvent.change(await screen.findByLabelText('Chọn file Excel'), {
    target: { files: [new File(['PK'], 'lop.xlsx')] },
  })

  expect(await screen.findByText(/lop.xlsx: 3 dòng/)).toBeInTheDocument()
  expect(screen.getByText('Thứ Hai, 18:00–19:30')).toBeInTheDocument()
  expect(screen.getByText('Từ 01/12/2026')).toBeInTheDocument()
  expect(screen.getByText(/Lịch học “T2-T6 18h”: Chưa đọc được/)).toBeInTheDocument()
  expect(screen.getByText('Văn 7')).toBeInTheDocument()
  expect(screen.getByText(/nhân viên nào: Minh\. Bạn có thể mời/)).toBeInTheDocument()

  press('Nhập 1 lớp')
  expect(await screen.findByRole('heading', { name: 'Đã tạo 1 lớp' })).toBeInTheDocument()
  expect(calls.at(-1)?.body).toBe(calls.at(-2)?.body)
})

test('a class file without a needed column names it', async () => {
  serve({
    ...signedIn,
    [`POST ${api}/class-imports/preview`]: [[400, { code: 'missing_columns', field: 'subject' }]],
  })
  open('/noi-day/c1/lop/nhap-excel')
  fireEvent.change(await screen.findByLabelText('Chọn file Excel'), { target: { files: [new File(['PK'], 'a.xlsx')] } })
  expect(await screen.findByText(/Cột cần sửa: Môn/)).toBeInTheDocument()
})
