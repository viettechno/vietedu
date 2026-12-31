import { screen, waitFor, within } from '@testing-library/react'
import { expect, test } from 'vitest'
import type { Subscription } from './api/client'
import { addDays } from './lib/dates'
import { today } from './lib/students'
import { endText, fullText } from './lib/subscription'
import { center, me, open, press, serve, type } from './test/app'

const plan = (code: string, name: string, limit: number, price: number, all = true): Subscription['plans'][number] => ({
  code,
  name,
  student_limit: limit,
  monthly_price: price,
  features: all ? ['parent_accounts', 'owed_makeups'] : [],
})
const trial = plan('TRIAL', 'Dùng thử miễn phí', 300, 0)
const teacher = plan('TEACHER', 'Giáo viên', 50, 79_000, false)
const small = plan('CENTER', 'Trung tâm', 150, 299_000)

const subscription = (extra: Partial<Subscription> = {}): Subscription => ({
  status: 'ACTIVE',
  current: { plan: trial, kind: 'TRIAL', first_day: '2027-01-24', last_day: '2027-04-24' },
  active_students: 120,
  limited_from: '2027-05-09',
  next: null,
  plans: [teacher, small],
  features: [
    { code: 'parent_accounts', name: 'Tài khoản phụ huynh' },
    { code: 'owed_makeups', name: 'Danh sách buổi còn nợ bù' },
  ],
  ...extra,
})
const owner = {
  ...center,
  permissions: ['organization.manage', 'subscription.view', 'student.manage'] as typeof center.permissions,
}

test('the end of a plan is announced two weeks ahead, unless another follows', () => {
  const next = { plan: small, kind: 'PAID' as const, first_day: '2027-04-25', last_day: '2027-05-24' }
  expect(endText(subscription(), '2027-04-10', 14)).toBeNull()
  expect(endText(subscription(), '2027-04-11', 14)).toMatch(/đến hết ngày 24\/04\/2027.*từ 09\/05\/2027/)
  expect(endText(subscription({ next }), '2027-04-24', 14)).toBeNull()
  expect(endText(subscription({ next }), '2027-04-24')).toBe('Gói Trung tâm bắt đầu từ 25/04/2027.')
  // A later start leaves days on which nobody can be added.
  const late = { ...next, first_day: '2027-05-20' }
  expect(endText(subscription({ next: late }), '2027-04-24', 14)).toMatch(/bắt đầu từ 20\/05\/2027.*từ 09\/05\/2027/)
  expect(endText(subscription({ status: 'GRACE' }), '2027-04-25', 14)).toMatch(/đã hết hạn ngày 24\/04\/2027/)
  expect(endText(subscription({ status: 'EXPIRED', current: null, limited_from: null }), '2027-04-25', 14)).toMatch(
    /^Nơi này chưa có gói dịch vụ.*Điểm danh và thu học phí vẫn làm được/,
  )
})

test('a nearly full plan is announced from nine tenths', () => {
  expect(fullText(subscription({ active_students: 269 }))).toBeNull()
  expect(fullText(subscription({ active_students: 270 }))).toBe(
    'Đang có 270 học sinh, gói Dùng thử miễn phí cho tối đa 300.',
  )
  expect(fullText(subscription({ active_students: 300, status: 'EXPIRED' }))).toBeNull()
})

test('the owner is reminded on the main page and compares the plans', async () => {
  const last = addDays(today(), 3)
  serve({
    'GET /v1/me': [[200, me(owner)]],
    'GET /v1/organizations/c1/subscription': [
      [200, subscription({ current: { plan: trial, kind: 'TRIAL', first_day: '2026-12-01', last_day: last } })],
    ],
  })
  open('/noi-day/c1')

  expect(await screen.findByText(/^Gói Dùng thử miễn phí dùng đến hết ngày/)).toBeInTheDocument()
  screen.getAllByRole('link', { name: /gói dịch vụ/i })[0].click()

  expect(await screen.findByText('120 trên 300 học sinh')).toBeInTheDocument()
  const cards = screen.getAllByText('mỗi tháng', { exact: false, selector: 'p' }).map((price) => price.closest('li')!)
  expect(screen.getByRole('link', { name: 'Nhắn Zalo' })).toHaveAttribute('href', 'https://zalo.me/0938038621')
  expect(within(cards[0]).getByText('79.000đ')).toBeInTheDocument()
  expect(within(cards[0]).getByText(/Không có: tài khoản phụ huynh/)).toBeInTheDocument()
  expect(within(cards[1]).getByText(/Tài khoản phụ huynh/)).toBeInTheDocument()
  expect(within(cards[1]).getByText('Tối đa 150 học sinh')).toBeInTheDocument()
})

test('others are not asked about the plan, but are told why something was refused', async () => {
  const calls = serve({
    'GET /v1/me': [[200, me({ ...center, permissions: ['student.view', 'student.view_own', 'student.manage'] })]],
    'POST /v1/organizations/c1/students': [[409, { code: 'subscription_expired' }]],
  })
  open('/noi-day/c1/hoc-sinh/them')

  await screen.findByLabelText('Họ và tên học sinh')
  type('Họ và tên học sinh', 'Nguyễn An')
  type('Tên phụ huynh', 'Hoa')
  type('Quan hệ với học sinh', 'MOTHER')
  type('Số điện thoại', '0912345678')
  press('Thêm học sinh')
  expect(await screen.findByText(/Gói dịch vụ đã hết hạn/)).toBeInTheDocument()
  expect(screen.queryByRole('link', { name: 'Xem gói dịch vụ' })).toBeNull()
  expect(calls.some(({ route }) => route.endsWith('/subscription'))).toBe(false)
})

test('the owner gets from the refusal to the plan', async () => {
  serve({
    'GET /v1/me': [[200, me(owner)]],
    'POST /v1/organizations/c1/students': [[409, { code: 'student_limit_reached', limit: 50, used: 50 }]],
    'GET /v1/organizations/c1/subscription': [[200, subscription()]],
  })
  open('/noi-day/c1/hoc-sinh/them')

  await screen.findByLabelText('Họ và tên học sinh')
  type('Họ và tên học sinh', 'Nguyễn An')
  type('Tên phụ huynh', 'Hoa')
  type('Quan hệ với học sinh', 'MOTHER')
  type('Số điện thoại', '0912345678')
  press('Thêm học sinh')
  ;(await screen.findByRole('link', { name: 'Xem gói dịch vụ' })).click()
  await waitFor(() => expect(screen.getByRole('heading', { name: 'Gói dịch vụ' })).toBeInTheDocument())
})

test('the owner downloads all data from the settings', async () => {
  serve({ 'GET /v1/me': [[200, me(owner)]] })
  open('/noi-day/c1/cai-dat')

  expect(await screen.findByRole('link', { name: 'Tải học sinh, lớp và điểm danh' })).toHaveAttribute(
    'href',
    '/v1/organizations/c1/exports/learning',
  )
  expect(screen.getByRole('link', { name: 'Tải học phí và tiền đã nhận' })).toHaveAttribute(
    'href',
    '/v1/organizations/c1/exports/finance',
  )
})
