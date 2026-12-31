import { fireEvent, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import type { Calculation, OpenStatement, Payment, Reminder, StudentPayments } from './api/client'
import { center, me, open, press, serve, type } from './test/app'

const api = '/v1/organizations/c1'
const signedInWith = (...permissions: string[]) => ({
  'GET /v1/me': [[200, me({ ...center, permissions: permissions as typeof center.permissions })]] as [
    number,
    unknown,
  ][],
})
const accountant = signedInWith('payment.record', 'payment.confirm')
const receptionist = signedInWith('payment.record')

const an = { student_id: 's1', code: 'HS0001', full_name: 'Nguyễn An', consent: 'GRANTED' as const }
const binh = { student_id: 's2', code: 'HS0002', full_name: 'Trần Bình', consent: 'GRANTED' as const }
const calculation = { method: 'MONTHLY' } as Calculation

const statement = (extra: Partial<OpenStatement> = {}): OpenStatement => ({
  ...an,
  id: 'p1',
  ref_code: 'VCAAAA',
  due_on: '2026-12-20',
  overdue: 800_000,
  owed: 800_000,
  charges: [{ class_name: 'Toán 6A', month: '2026-12', calculation, owed: 800_000, due_on: '2026-12-20' }],
  pending: 0,
  credit: 0,
  reminded_at: '',
  revision: 'r1',
  ...extra,
})
const payment = (extra: Partial<Payment> = {}): Payment => ({
  ...an,
  id: 'm1',
  amount: 800_000,
  method: 'BANK_TRANSFER',
  status: 'PENDING',
  received_on: '2026-12-24',
  ref_code: 'VCAAAA',
  recorded_by: 'Lan',
  recorded_at: '2026-12-24T01:00:00Z',
  mine: false,
  confirmed_by: '',
  closed_by: '',
  closed_reason: '',
  ...extra,
})

beforeEach(() => {
  vi.useFakeTimers({ now: new Date('2026-12-24T01:30:00Z'), toFake: ['Date'] })
})
afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

const sent = (calls: ReturnType<typeof serve>) =>
  calls.filter((call) => !call.route.startsWith('GET')).map((call) => [call.route, call.body])

test('confirms several statements at once, and only those that are shown', async () => {
  const second = statement({ ...binh, id: 'p2', overdue: 0, due_on: '2026-12-28', owed: 500_000, revision: 'r2' })
  const waiting = statement({ id: 'p3', pending: 100_000 })
  const calls = serve({
    ...accountant,
    [`GET ${api}/open-statements`]: [
      [200, { statements: [statement(), second, waiting] }],
      [200, { statements: [] }],
    ],
    [`GET ${api}/payments`]: [[200, { payments: [] }]],
    [`POST ${api}/payments`]: [[201, { payments: [] }]],
  })
  open('/noi-day/c1/thu-tien')

  // One that waits to be confirmed cannot be confirmed a second time.
  expect(await screen.findAllByRole('checkbox')).toHaveLength(2)
  fireEvent.click(screen.getByRole('checkbox', { name: /Nguyễn An/ }))
  fireEvent.click(screen.getByRole('checkbox', { name: /Trần Bình/ }))
  expect(screen.getByRole('button', { name: 'Xác nhận 2 phiếu, 1.300.000đ' })).toBeInTheDocument()
  fireEvent.change(screen.getByLabelText('Lọc'), { target: { value: 'soon' } })
  expect(screen.queryByText('Nguyễn An')).not.toBeInTheDocument()
  press('Xác nhận 1 phiếu, 500.000đ')

  fireEvent.change(screen.getByLabelText('Hình thức'), { target: { value: 'CASH' } })
  press('Đã nhận tiền')
  expect(await screen.findByText('Không có phiếu nào.')).toBeInTheDocument()
  expect(sent(calls)).toEqual([
    [
      `POST ${api}/payments`,
      {
        confirmed: true,
        method: 'CASH',
        received_on: '2026-12-24',
        payments: [{ student_id: 's2', statement_id: 'p2', amount: 500_000, revision: 'r2' }],
      },
    ],
  ])
})

test('a receptionist records, and leaves confirming to others', async () => {
  const before: StudentPayments = {
    ...an,
    erased: false,
    owed: 800_000,
    credit: 50_000,
    revision: 'r1',
    statements: [statement()],
    payments: [payment({ id: 'm0', amount: 10_000 })],
    refunds: [],
  }
  const after = { ...before, revision: 'r2', payments: [payment({ mine: true }), ...before.payments] }
  const calls = serve({
    ...receptionist,
    [`GET ${api}/students/s1/payments`]: [
      [200, before],
      [200, { ...before, owed: 700_000, revision: 'r1b', statements: [statement({ owed: 700_000 })] }],
      [200, after],
    ],
    [`POST ${api}/payments`]: [
      [409, { code: 'tuition_changed' }],
      [201, { payments: [] }],
    ],
  })
  open('/noi-day/c1/hoc-sinh/s1/thu-tien')
  press((await screen.findByRole('button', { name: 'Ghi tiền đã nhận' })).textContent)
  expect(screen.queryByRole('button', { name: /vào khoản còn nợ/ })).not.toBeInTheDocument()
  expect(screen.queryByRole('button', { name: /Đã nhận/ })).not.toBeInTheDocument()
  expect(screen.getByLabelText('Số tiền')).toHaveValue('800.000')
  press('Ghi lại')

  // Someone was faster: the reason stays on screen, with the new amount.
  expect(await screen.findByRole('button', { name: 'Đã xem lại' })).toBeInTheDocument()
  expect(screen.getByText(/Số liệu vừa có thay đổi/)).toBeInTheDocument()
  expect(screen.getByLabelText('Số tiền')).toHaveValue('700.000')
  expect(screen.getByRole('button', { name: 'Ghi lại' })).toBeDisabled()
  press('Đã xem lại')
  type('Số tiền', '300000')
  press('Ghi lại')

  // They can take back only what they recorded themselves.
  expect(await screen.findByRole('button', { name: 'Bỏ 800.000đ của Nguyễn An' })).toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Bỏ 10.000đ của Nguyễn An' })).not.toBeInTheDocument()
  expect(sent(calls)[1][1]).toEqual({
    confirmed: false,
    method: 'BANK_TRANSFER',
    received_on: '2026-12-24',
    payments: [{ student_id: 's1', statement_id: 'p1', amount: 300_000, revision: 'r1b' }],
  })
})

test('confirms, takes back and uses credit', async () => {
  const of: StudentPayments = {
    ...an,
    erased: false,
    owed: 800_000,
    credit: 50_000,
    revision: 'r1',
    statements: [],
    payments: [payment(), payment({ id: 'm2', status: 'CONFIRMED', amount: 200_000 })],
    refunds: [],
  }
  const calls = serve({
    ...accountant,
    [`GET ${api}/students/s1/payments`]: [[200, of]],
    [`POST ${api}/payments/m1/decision`]: [[200, payment()]],
    [`POST ${api}/payments/m2/decision`]: [[200, payment()]],
    [`POST ${api}/students/s1/credit-use`]: [[200, of]],
  })
  open('/noi-day/c1/hoc-sinh/s1/thu-tien')
  fireEvent.click(await screen.findByRole('button', { name: 'Đã nhận 800.000đ của Nguyễn An' }))
  press('Hủy xác nhận 200.000đ của Nguyễn An')
  type('Lý do', 'Nhầm em')
  press('Hủy xác nhận')
  press('Trừ 50.000đ vào khoản còn nợ')
  await waitFor(() => expect(sent(calls)).toHaveLength(3))
  expect(sent(calls)).toEqual([
    [`POST ${api}/payments/m1/decision`, { action: 'CONFIRM', reason: '' }],
    [`POST ${api}/payments/m2/decision`, { action: 'REVERSE', reason: 'Nhầm em' }],
    [`POST ${api}/students/s1/credit-use`, { revision: 'r1' }],
  ])
})

test('dropping a payment does not turn into reversing one that was confirmed meanwhile', async () => {
  const of = (one: Payment): StudentPayments => ({
    ...an,
    erased: false,
    owed: 0,
    credit: 0,
    revision: 'r1',
    statements: [],
    payments: [one],
    refunds: [],
  })
  const calls = serve({
    ...accountant,
    [`GET ${api}/students/s1/payments`]: [
      [200, of(payment())],
      [200, of(payment({ status: 'CONFIRMED' }))],
    ],
    [`POST ${api}/payments/m1/decision`]: [[409, { code: 'tuition_changed' }]],
  })
  open('/noi-day/c1/hoc-sinh/s1/thu-tien')
  fireEvent.click(await screen.findByRole('button', { name: 'Bỏ 800.000đ của Nguyễn An' }))
  type('Lý do', 'Nhầm em')
  press('Bỏ khoản này')
  expect(await screen.findByRole('button', { name: 'Hủy xác nhận 800.000đ của Nguyễn An' })).toBeInTheDocument()
  expect(screen.queryByLabelText('Lý do')).not.toBeInTheDocument()
  expect(sent(calls)).toHaveLength(1)
})

const reminder = (extra: Partial<Reminder> = {}): Reminder => ({
  statement: statement(),
  text: 'Chào anh/chị',
  account: {
    id: 'b1',
    bank_bin: '970436',
    bank_name: 'Vietcombank',
    account_number: '0011002233',
    account_holder: 'NGUYEN THI HOA',
  },
  qr_content: '000201',
  qr_png: btoa('png'),
  ...extra,
})

test('shares a reminder and logs that it was opened once', async () => {
  const writeText = vi.fn(() => Promise.resolve())
  const share = vi.fn(() => Promise.resolve())
  vi.stubGlobal('navigator', Object.assign(navigator, { clipboard: { writeText }, share, canShare: () => true }))
  const url = `${api}/statements/p1/reminder`
  const calls = serve({
    ...receptionist,
    [`GET ${url}`]: [[200, reminder()]],
    [`POST ${url}`]: [[204]],
  })
  open('/noi-day/c1/thu-tien/p1')
  expect(await screen.findByRole('img', { name: 'Mã VietQR chuyển 800.000đ, nội dung VCAAAA' })).toBeInTheDocument()
  type('Tin nhắn', 'Chào chị Hoa')
  press('Chia sẻ qua Zalo')
  expect(await screen.findByText(/Đã sao chép tin nhắn/)).toBeInTheDocument()
  press('Sao chép tin nhắn')
  expect(share).toHaveBeenCalledWith({
    text: 'Chào chị Hoa',
    files: [expect.objectContaining({ name: 'hoc-phi-VCAAAA.png' })],
  })
  expect(writeText).toHaveBeenCalledTimes(2)
  expect(sent(calls)).toEqual([[`POST ${url}`, { amount: 800_000 }]])
})

test('logs a reminder when only the code is downloaded', async () => {
  const url = `${api}/statements/p1/reminder`
  const calls = serve({ ...receptionist, [`GET ${url}`]: [[200, reminder()]], [`POST ${url}`]: [[204]] })
  open('/noi-day/c1/thu-tien/p1')
  fireEvent.click(await screen.findByRole('link', { name: 'Tải ảnh QR' }))
  await waitFor(() => expect(sent(calls)).toEqual([[`POST ${url}`, { amount: 800_000 }]]))
})

test('never leaves an old code on screen', async () => {
  const url = `${api}/statements/p1/reminder`
  serve({
    ...receptionist,
    [`GET ${url}`]: [
      [200, reminder({ account: null, qr_content: '', qr_png: '' })],
      [409, { code: 'tuition_changed' }],
    ],
    [`POST ${url}`]: [[409, { code: 'tuition_changed' }]],
  })
  open('/noi-day/c1/thu-tien/p1')
  expect(await screen.findByText(/Nhờ chủ trung tâm/)).toBeInTheDocument()
  press('Sao chép tin nhắn')
  expect(await screen.findByText(/đã đóng đủ, hoặc đã được gộp/)).toBeInTheDocument()
  expect(screen.queryByLabelText('Tin nhắn')).not.toBeInTheDocument()
})

test('sets where the money goes', async () => {
  const banks = [{ bin: '970436', name: 'Vietcombank' }]
  const url = `${api}/payment-account`
  const calls = serve({
    ...signedInWith('payment.record', 'organization.manage'),
    [`GET ${url}`]: [
      [200, { account: null, banks }],
      [200, { account: reminder().account, banks }],
    ],
    [`PUT ${url}`]: [
      [400, { code: 'invalid_account_number', field: 'account_number' }],
      [200, { account: reminder().account, banks }],
    ],
  })
  open('/noi-day/c1/cai-dat/tai-khoan')
  fireEvent.click(await screen.findByRole('button', { name: 'Thêm tài khoản' }))
  fireEvent.change(screen.getByLabelText('Ngân hàng'), { target: { value: '970436' } })
  type('Số tài khoản', '1')
  type('Tên chủ tài khoản', 'Nguyễn Thị Hoa')
  press('Lưu')
  expect(await screen.findByText(/4 đến 19 chữ số/)).toBeInTheDocument()
  type('Số tài khoản', '0011002233')
  press('Lưu')
  expect(await screen.findByText('NGUYEN THI HOA')).toBeInTheDocument()
  expect(sent(calls)[1][1]).toEqual({
    bank_bin: '970436',
    account_number: '0011002233',
    account_holder: 'Nguyễn Thị Hoa',
  })
})

test('hands credit back, and undoes one entered by mistake', async () => {
  const of: StudentPayments = {
    ...an,
    erased: false,
    owed: 0,
    credit: 300_000,
    revision: 'r1',
    statements: [],
    payments: [],
    refunds: [
      {
        id: 'f1',
        amount: 100_000,
        method: 'CASH',
        refunded_on: '2026-12-20',
        reason: 'Đóng dư',
        refunded_by: 'Lan',
        reversed: false,
        reversed_by: '',
        reversed_reason: '',
      },
    ],
  }
  const calls = serve({
    ...signedInWith('payment.record', 'payment.confirm', 'payment.refund'),
    [`GET ${api}/students/s1/payments`]: [[200, of]],
    [`POST ${api}/refunds/f1/reversal`]: [[200, of]],
    [`POST ${api}/students/s1/refunds`]: [[200, of]],
  })
  open('/noi-day/c1/hoc-sinh/s1/thu-tien')
  fireEvent.click(await screen.findByRole('button', { name: /^Hủy lần hoàn 100.000đ/ }))
  type('Lý do', 'Chưa trả')
  press('Hủy hoàn tiền')
  await waitFor(() => expect(sent(calls)).toHaveLength(1))
  await waitFor(() => expect(screen.queryByLabelText('Lý do')).not.toBeInTheDocument())

  press('Hoàn tiền')
  type('Số tiền hoàn', '250000')
  type('Lý do', 'Em nghỉ học')
  press('Đã trả tiền')
  await waitFor(() => expect(sent(calls)).toHaveLength(2))
  expect(sent(calls)).toEqual([
    [`POST ${api}/refunds/f1/reversal`, { reason: 'Chưa trả' }],
    [
      `POST ${api}/students/s1/refunds`,
      { amount: 250_000, method: 'CASH', refunded_on: '2026-12-24', reason: 'Em nghỉ học', revision: 'r1' },
    ],
  ])
})

test('takes no more money for a student who was erased', async () => {
  const of: StudentPayments = {
    ...an,
    full_name: 'Học sinh đã xóa',
    erased: true,
    owed: 0,
    credit: 0,
    revision: 'r1',
    statements: [],
    payments: [],
    refunds: [],
  }
  serve({ ...signedInWith('payment.record', 'payment.confirm'), [`GET ${api}/students/s1/payments`]: [[200, of]] })
  open('/noi-day/c1/hoc-sinh/s1/thu-tien')
  expect(await screen.findByText(/không ghi thêm tiền được/)).toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Ghi tiền đã nhận' })).not.toBeInTheDocument()
})
