import { fireEvent, screen, waitFor } from '@testing-library/react'
import { expect, test } from 'vitest'
import type { ChildSession, ChildTuition, Guardian, Student } from './api/client'
import { mondayOf, addDays } from './lib/dates'
import { today } from './lib/students'
import { center, me, open, press, serve, signedOut, type } from './test/app'

const places = [
  {
    organization_id: 'c1',
    organization_name: 'Trung tâm Hoa Mai',
    suspended: false,
    students: [{ student_id: 's1', full_name: 'Nguyễn An' }],
  },
]
const parent = {
  'GET /v1/me': [[200, me()]],
  'GET /v1/children': [[200, { places }]],
} satisfies Parameters<typeof serve>[0]
const child = '/v1/organizations/c1/children/s1'
const link = { 'POST /v1/guardian-invitations/lookup': [[200, { organization_name: 'Hoa Mai' }]] } satisfies Parameters<
  typeof serve
>[0]

test('a new parent makes an account and lands on their child', async () => {
  const calls = serve({
    ...link,
    'GET /v1/me': [signedOut],
    'GET /v1/children': [[200, { places }]],
    'POST /v1/auth/register': [[201, me()]],
    'POST /v1/guardian-invitations/accept': [[409, { code: 'contact_mismatch', field: 'contact' }], [204]],
  })
  open('/loi-moi-phu-huynh#abc')

  await screen.findByRole('heading', { name: 'Hoa Mai mời phụ huynh' })
  fireEvent.click(screen.getByRole('link', { name: 'Tạo tài khoản' }))
  type('Họ và tên', 'Hoa')
  type('Email', 'hoa@example.test')
  type('Mật khẩu', 'mat khau')
  press('Tạo tài khoản')

  await screen.findByRole('button', { name: 'Nhận quyền xem' })
  type('Số điện thoại hoặc email của bạn', '0912345679')
  press('Nhận quyền xem')
  expect(await screen.findByText(/Không khớp với liên hệ/)).toBeInTheDocument()

  type('Số điện thoại hoặc email của bạn', '0912345678')
  press('Nhận quyền xem')
  expect(await screen.findByRole('link', { name: /Nguyễn An/ })).toHaveAttribute('href', '/con/c1/s1')
  expect(screen.queryByText('Nơi bạn làm việc')).not.toBeInTheDocument()
  expect(calls.filter((call) => call.route.endsWith('/accept')).at(-1)?.body).toEqual({
    token: 'abc',
    contact: '0912345678',
  })
})

test('a spent link says what to do', async () => {
  serve({ 'GET /v1/me': [signedOut], 'POST /v1/guardian-invitations/lookup': [[404, { code: 'link_invalid' }]] })
  open('/loi-moi-phu-huynh#abc')
  expect(await screen.findByText('Link mời không còn dùng được')).toBeInTheDocument()
})

test('staff who are parents see both', async () => {
  serve({ ...parent, 'GET /v1/me': [[200, me(center)]] })
  open('/')
  expect(await screen.findByRole('link', { name: /Nguyễn An/ })).toBeInTheDocument()
  expect(screen.getByText('Nơi bạn làm việc')).toBeInTheDocument()
})

const lesson: ChildSession = {
  id: 'l1',
  class_name: 'Toán 6',
  date: today(),
  start_time: '18:00',
  duration_minutes: 90,
  planned_date: today(),
  canceled: false,
  attendance: 'EXCUSED',
  makeup: {
    session_id: 'l3',
    class_name: 'Toán 6B',
    date: '2027-02-10',
    start_time: '08:00',
    status: 'NOT_MARKED',
  },
  makeup_for: null,
}

test('the calendar shows lessons and attendance', async () => {
  const monday = mondayOf(today())
  serve({
    ...parent,
    [`GET ${child}/sessions?from=${monday}&to=${addDays(monday, 6)}`]: [
      [
        200,
        {
          sessions: [
            lesson,
            { ...lesson, id: 'l2', class_name: 'Văn', canceled: true, attendance: 'NOT_MARKED', makeup: null },
          ],
        },
      ],
    ],
    [`GET ${child}/sessions?from=${addDays(monday, 7)}&to=${addDays(monday, 13)}`]: [[200, { sessions: [] }]],
  })
  open('/con/c1/s1')

  expect(await screen.findByText('Vắng có phép')).toBeInTheDocument()
  expect(screen.getByText('Học bù 08:00 ngày 10/02/2027, Toán 6B')).toBeInTheDocument()
  expect(screen.getByText('Buổi này được nghỉ')).toBeInTheDocument()
  expect(screen.queryByText('Chưa điểm danh')).not.toBeInTheDocument()

  press('Tuần sau')
  expect(await screen.findByText('Tuần này em không có buổi học.')).toBeInTheDocument()
})

const tuition: ChildTuition = {
  owed: 500_000,
  overdue: 0,
  credit: 0,
  pending: 200_000,
  account: {
    id: 'a1',
    bank_bin: '970436',
    bank_name: 'Vietcombank',
    account_number: '0011',
    account_holder: 'NGUYEN THI DAO',
  },
  statements: [
    {
      id: 'p1',
      ref_code: 'HP123',
      due_on: '2027-02-10',
      overdue: 0,
      owed: 500_000,
      items: [{ name: 'Học phí tháng 2/2027, lớp Toán 6', amount: 500_000 }],
      qr_png: 'QUJD',
    },
  ],
  packages: [{ class_name: 'Văn', sessions_left: 3 }],
  refunds: [{ id: 'f1', amount: 70_000, method: 'CASH', refunded_on: '2026-12-22' }],
  payments: [
    { id: 't1', amount: 200_000, method: 'CASH', status: 'PENDING', received_on: '2027-02-01', ref_code: 'HP123' },
  ],
}

test('tuition shows what to pay and how', async () => {
  serve({ ...parent, [`GET ${child}/tuition`]: [[200, tuition]] })
  open('/con/c1/s1/hoc-phi')

  expect(await screen.findByText('Còn phải đóng 500.000đ')).toBeInTheDocument()
  expect(screen.getByAltText('Mã VietQR chuyển 500.000đ, nội dung HP123')).toBeInTheDocument()
  expect(screen.getByText(/đang chờ xác nhận/)).toBeInTheDocument()
  expect(screen.getByText('Còn 3 buổi')).toBeInTheDocument()
  expect(screen.getByText('Tiền mặt, hoàn ngày 22/12/2026')).toBeInTheDocument()
})

test('access that was taken away explains itself', async () => {
  serve({ ...parent, 'GET /v1/children': [[200, { places: [] }]] })
  open('/con/c1/s1')
  expect(await screen.findByText(/không còn quyền xem em này/)).toBeInTheDocument()
})

const mother: Guardian = {
  id: 'g1',
  full_name: 'Hoa',
  relation: 'MOTHER',
  phone: '0912345678',
  email: '',
  other_students: 0,
  access: 'NONE',
  invite_expires_at: '',
  account_name: '',
  sibling_access: false,
}
const student = (guardian: Partial<Guardian>): Student => ({
  id: 's1',
  code: 'HS0001',
  full_name: 'Nguyễn An',
  birth_date: '',
  address: '',
  archived: false,
  erased: false,
  consent: 'GRANTED',
  guardians: [{ ...mother, ...guardian }],
  consents: [],
  enrollments: [],
})
const staff = { ...center, permissions: ['student.view_own', 'student.view', 'student.manage'] } as typeof center
const api = '/v1/organizations/c1/students/s1'

test('the center invites a parent and gets the link once', async () => {
  serve({
    'GET /v1/me': [[200, me(staff)]],
    [`GET ${api}`]: [
      [200, student({})],
      [200, student({ access: 'INVITED', invite_expires_at: '2027-01-08T18:00:00Z' })],
    ],
    [`POST ${api}/guardians/g1/invitation`]: [
      [
        201,
        { link: 'http://app.test/loi-moi-phu-huynh#abc', expires_at: '2027-01-08T18:00:00Z', students: ['An', 'Bình'] },
      ],
    ],
  })
  open('/noi-day/c1/hoc-sinh/s1')

  fireEvent.click(await screen.findByRole('button', { name: 'Mời xem bằng tài khoản' }))
  expect(await screen.findByLabelText('Link mời phụ huynh')).toHaveValue('http://app.test/loi-moi-phu-huynh#abc')
  expect(screen.getByText('An, Bình')).toBeInTheDocument()
  expect(await screen.findByRole('button', { name: 'Hủy link mời' })).toBeInTheDocument()
})

test('taking access away asks first', async () => {
  const calls = serve({
    'GET /v1/me': [[200, me(staff)]],
    [`GET ${api}`]: [
      [200, student({ access: 'ACTIVE', account_name: 'Hoa Lê' })],
      [200, student({ access: 'REVOKED' })],
    ],
    [`DELETE ${api}/guardians/g1/access`]: [[200, student({ access: 'REVOKED' })]],
  })
  open('/noi-day/c1/hoc-sinh/s1')

  fireEvent.click(await screen.findByRole('button', { name: 'Thu hồi quyền xem' }))
  expect(calls.some((call) => call.route.startsWith('DELETE'))).toBe(false)
  press('Thu hồi')
  await waitFor(() => expect(screen.getByText('Đã thu hồi quyền xem')).toBeInTheDocument())
})

test('withdrawing a link that was just accepted says so', async () => {
  serve({
    'GET /v1/me': [[200, me(staff)]],
    [`GET ${api}`]: [
      [200, student({ access: 'INVITED', invite_expires_at: '2027-01-08T18:00:00Z' })],
      [200, student({ access: 'ACTIVE', account_name: 'Hoa Lê' })],
      [200, student({ access: 'REVOKED' })],
    ],
    [`DELETE ${api}/guardians/g1/invitation`]: [[409, { code: 'invitation_accepted' }]],
    [`DELETE ${api}/guardians/g1/access`]: [[200, student({ access: 'REVOKED' })]],
  })
  open('/noi-day/c1/hoc-sinh/s1')

  fireEvent.click(await screen.findByRole('button', { name: 'Hủy link mời' }))
  expect(await screen.findByText(/Đã có người nhận link này/)).toBeInTheDocument()
  fireEvent.click(await screen.findByRole('button', { name: 'Thu hồi quyền xem' }))
  press('Thu hồi')
  expect(await screen.findByText('Đã thu hồi quyền xem')).toBeInTheDocument()
  expect(screen.queryByText(/Đã có người nhận link này/)).not.toBeInTheDocument()
})

test('a link that archiving the student ended is no longer offered', async () => {
  const waiting = student({ access: 'INVITED', invite_expires_at: '2027-01-08T18:00:00Z' })
  serve({
    'GET /v1/me': [[200, me(staff)]],
    [`GET ${api}`]: [
      [200, student({})],
      [200, waiting],
      [200, { ...student({}), archived: true }],
    ],
    [`POST ${api}/guardians/g1/invitation`]: [
      [201, { link: 'http://app.test/x#abc', expires_at: '2027-01-08T18:00:00Z', students: ['An'] }],
    ],
    [`PATCH ${api}`]: [[200, { ...student({}), archived: true }]],
  })
  open('/noi-day/c1/hoc-sinh/s1')

  fireEvent.click(await screen.findByRole('button', { name: 'Mời xem bằng tài khoản' }))
  await screen.findByLabelText('Link mời phụ huynh')
  await screen.findByRole('button', { name: 'Hủy link mời' })
  press('Ngừng học')
  press('Xác nhận ngừng học')
  await waitFor(() => expect(screen.queryByLabelText('Link mời phụ huynh')).not.toBeInTheDocument())
  expect(screen.getByRole('button', { name: 'Mời xem bằng tài khoản' })).toBeInTheDocument()
})

test('someone who accepted in another tab is not sent away', async () => {
  serve({
    ...parent,
    'GET /v1/children': [
      [200, { places: [] }],
      [200, { places }],
    ],
  })
  open('/')
  await screen.findByRole('heading', { name: 'Bạn dạy theo cách nào?' })
  fireEvent.click(screen.getByRole('link', { name: 'Viettechno Edu' }))
  expect(await screen.findByRole('link', { name: /Nguyễn An/ })).toBeInTheDocument()
})
