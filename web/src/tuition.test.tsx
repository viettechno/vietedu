import { fireEvent, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import type {
  Calculation,
  Charge,
  ClassTuition,
  MonthLine,
  StudentTuition,
  TuitionMonth,
  TuitionPolicy,
  TuitionTasks,
} from './api/client'
import { addMonths, describePeriod, explain, money, suggestPeriodDay } from './lib/tuition'
import { center, me, open, press, serve, type } from './test/app'

const permissions = [
  'student.view_all',
  'student.view_own',
  'class.view_own',
  'tuition.manage',
] as typeof center.permissions
const signedIn = { 'GET /v1/me': [[200, me({ ...center, permissions })]] } satisfies Parameters<typeof serve>[0]
const api = '/v1/organizations/c1'

const calculation = (extra: Partial<Calculation> = {}): Calculation => ({
  method: 'MONTHLY',
  price: 800_000,
  discount_percent: 0,
  discount_amount: 0,
  from: '2026-12-01',
  to: '2026-12-31',
  lessons: 8,
  attends: 8,
  excused: 0,
  reduces_excused: false,
  sessions: 0,
  missed: 0,
  reserved: 0,
  on_leaving: '',
  installment: 0,
  installments: 0,
  note: '',
  amount: 800_000,
  ...extra,
})
const an = { student_id: 's1', code: 'HS0001', full_name: 'Nguyễn An', consent: 'GRANTED' as const }
const binh = { student_id: 's2', code: 'HS0002', full_name: 'Trần Bình', consent: 'PENDING' as const }
const chi = { student_id: 's3', code: 'HS0003', full_name: 'Lê Chi', consent: 'DECLINED' as const }

beforeEach(() => {
  vi.useFakeTimers({ now: new Date('2026-12-24T01:30:00Z'), toFake: ['Date'] })
})
afterEach(() => {
  vi.useRealTimers()
})

const sent = (calls: ReturnType<typeof serve>) =>
  calls.filter((call) => !call.route.startsWith('GET')).map((call) => [call.route, call.body])

test('explains amounts and periods', () => {
  expect(money(1_250_000)).toBe('1.250.000đ')
  expect(addMonths('2026-12', 1)).toBe('2027-01')
  expect(explain(calculation({ attends: 8, excused: 1, reduces_excused: true, discount_percent: 10 }))).toBe(
    '800.000đ × 7/8 buổi, giảm 10%, đã trừ 1 buổi vắng có phép',
  )
  expect(explain(calculation({ from: '2027-01-20', to: '2027-02-19' }))).toBe(
    '800.000đ × 8/8 buổi, kỳ 20/01/2027 đến 19/02/2027',
  )
  expect(explain(calculation({ method: 'COURSE', price: 3_000_000, sessions: 24, missed: 6 }))).toBe(
    'Khóa 24 buổi, 3.000.000đ, trừ 6 buổi em không học',
  )
  expect([suggestPeriodDay(''), suggestPeriodDay('2027-01-05'), suggestPeriodDay('2027-01-20')]).toEqual([1, 1, 20])
  expect(describePeriod(20)).toBe('từ ngày 20 đến ngày 19 tháng sau')
})

test('issues a month, leaving someone for later', async () => {
  const line = (student: typeof an | typeof binh | typeof chi, state: MonthLine['state']): MonthLine => ({
    ...student,
    enrollment_id: `e-${student.student_id}`,
    class_id: 'k1',
    class_name: 'Toán 6A',
    calculation: calculation(),
    state,
  })
  const month: TuitionMonth = {
    month: '2026-12',
    lines: [line(an, 'READY'), line(binh, 'READY'), line(chi, 'REFUSED')],
    classes: [{ class_id: 'k1', class_name: 'Toán 6A', unmarked: 2, no_policy: 0 }],
    issued_count: 0,
    issued_amount: 0,
    revision: 'r1',
  }
  const after: TuitionMonth = {
    ...month,
    lines: month.lines.slice(1),
    issued_count: 1,
    issued_amount: 800_000,
    revision: 'r2',
  }
  const url = `${api}/tuition-months/2026-12`
  const calls = serve({
    ...signedIn,
    [`GET ${api}/tuition-tasks`]: [[200, { to_charge: [], to_settle: [], changed: [] }]],
    [`GET ${url}`]: [
      [200, month],
      [200, month],
      [200, after],
    ],
    [`POST ${url}/issue`]: [
      [409, { code: 'tuition_changed' }],
      [200, after],
    ],
  })
  open('/noi-day/c1')
  fireEvent.click(await screen.findByRole('link', { name: 'Học phí và công nợ' }))
  expect(await screen.findByText('Không còn việc nào cần xử lý.')).toBeInTheDocument()
  fireEvent.click(screen.getByRole('link', { name: 'Chốt học phí tháng' }))

  expect(await screen.findByText('Còn 2 buổi chưa điểm danh xong.')).toBeInTheDocument()
  expect(screen.getByText('Chưa phát hành được (1)')).toBeInTheDocument()
  expect(screen.getAllByRole('checkbox')).toHaveLength(2)
  fireEvent.click(screen.getByRole('checkbox', { name: /Trần Bình/ }))
  press('Phát hành 1 khoản, 800.000đ')
  expect(await screen.findByText(/Số liệu vừa có thay đổi/)).toBeInTheDocument()

  press('Phát hành 1 khoản, 800.000đ')
  expect(await screen.findByText('Đã phát hành 1 khoản, tổng 800.000đ.')).toBeInTheDocument()
  expect(sent(calls)[1]).toEqual([`POST ${url}/issue`, { revision: 'r1', due_on: '2026-12-31', excluded: ['e-s2'] }])
})

test('works through what is left to do', async () => {
  const task = { class_id: 'k1', class_name: 'Toán 6A' }
  const tasks: TuitionTasks = {
    to_charge: [
      {
        ...an,
        ...task,
        enrollment_id: 'e1',
        method: 'PACKAGE',
        packages: 1,
        sessions_left: 2,
        reserved: 0,
        waits: false,
        sessions: 12,
        amount: 1_800_000,
      },
      {
        ...chi,
        ...task,
        enrollment_id: 'e3',
        method: 'PACKAGE',
        packages: 0,
        sessions_left: 0,
        reserved: 0,
        waits: false,
        sessions: 12,
        amount: 1_800_000,
      },
    ],
    to_settle: [
      {
        ...binh,
        ...task,
        enrollment_id: 'e2',
        method: 'PACKAGE',
        reason: 'LEFT',
        expires_on: '',
        sessions: 12,
        had: 5,
        unused: 7,
        reserved: 0,
        on_leaving: '',
        course_name: 'Toán 6',
        amount: 1_050_000,
        off_debt: 50_000,
        to_credit: 1_000_000,
      },
    ],
    changed: [
      {
        ...an,
        charge_id: 'h1',
        class_name: 'Văn 6',
        month: '2026-11',
        before: calculation(),
        after: calculation({ excused: 1, reduces_excused: true, amount: 700_000 }),
      },
    ],
  }
  const calls = serve({
    ...signedIn,
    [`GET ${api}/tuition-tasks`]: [[200, tasks]],
    [`POST ${api}/tuition-charges`]: [[200, tasks]],
    [`POST ${api}/enrollments/e2/settlement`]: [[200, {}]],
    [`POST ${api}/charges/h1/recalculation`]: [[200, {}]],
  })
  open('/noi-day/c1/hoc-phi')

  expect(await screen.findByText('Còn 2 buổi.')).toBeInTheDocument()
  // CON-04: nothing to tick for a student whose parent refused.
  const boxes = screen.getAllByRole('checkbox')
  expect(boxes).toHaveLength(1)
  fireEvent.click(boxes[0])
  press('Phát hành cho 1 em, 1.800.000đ')
  await waitFor(() => expect(sent(calls)).toHaveLength(1))

  press('Đóng gói, trả lại phần chưa học, Trần Bình, Toán 6A')
  expect(screen.getByText(/Giảm 50.000đ vào khoản còn nợ. Chuyển 1.000.000đ đã đóng vào số dư/)).toBeInTheDocument()
  press('Đóng gói')
  await waitFor(() => expect(sent(calls)).toHaveLength(2))

  press('Giảm 100.000đ')
  await waitFor(() => expect(sent(calls)).toHaveLength(3))
  expect(sent(calls)).toEqual([
    [`POST ${api}/tuition-charges`, { enrollments: [{ enrollment_id: 'e1', packages: 1, amount: 1_800_000 }] }],
    [`POST ${api}/enrollments/e2/settlement`, { amount: 1_050_000, leaving: 'REFUND' }],
    [`POST ${api}/charges/h1/recalculation`, { amount: 700_000, apply: true }],
  ])
})

const policy: TuitionPolicy = {
  id: 'p1',
  name: 'Toán 800',
  method: 'MONTHLY',
  current: {
    effective_from: '2026-12-01',
    amount: 800_000,
    monthly_due: 'START',
    excused_absence_reduces: false,
    package_sessions: 0,
    package_valid_days: 0,
    course_sessions: 0,
    on_leaving: 'NONE',
    installments: [],
  },
  upcoming: [],
}

test('adds a course in two installments', async () => {
  const calls = serve({
    ...signedIn,
    [`GET ${api}/tuition-policies`]: [[200, { policies: [policy] }]],
    [`POST ${api}/tuition-policies`]: [
      [400, { code: 'installments_mismatch', field: 'installments' }],
      [201, policy],
    ],
  })
  open('/noi-day/c1/hoc-phi/cach-tinh')
  expect(await screen.findByText('800.000đ một tháng, thu đầu tháng, không giảm khi vắng.')).toBeInTheDocument()

  press('Thêm cách tính')
  type('Tên', 'Luyện thi')
  type('Kiểu tính', 'COURSE')
  type('Học phí cả khóa', '3000000')
  expect(screen.getByLabelText('Học phí cả khóa')).toHaveValue('3.000.000')
  type('Số buổi của khóa', '24')
  type('Khi em nghỉ giữa khóa', 'RESERVE')
  press('Chia thêm một đợt')
  type('Số tiền đợt 1', '1500000')
  type('Số tiền đợt 2', '1000000')
  type('Hạn đợt 2', '2027-02-01')
  press('Lưu')
  expect(await screen.findByText(/cộng lại đúng bằng phí cả khóa/)).toBeInTheDocument()

  type('Số tiền đợt 2', '1500000')
  press('Lưu')
  expect(await screen.findByRole('button', { name: 'Thêm cách tính' })).toBeInTheDocument()
  expect(sent(calls)[1][1]).toEqual({
    name: 'Luyện thi',
    method: 'COURSE',
    terms: {
      amount: 3_000_000,
      course_sessions: 24,
      on_leaving: 'RESERVE',
      installments: [
        { amount: 1_500_000, due_on: '2026-12-24' },
        { amount: 1_500_000, due_on: '2027-02-01' },
      ],
    },
  })
})

test('charges a class from the day it opened, and one student less', async () => {
  const tuition: ClassTuition = {
    class_id: 'k1',
    class_name: 'Toán 6A',
    policy_id: null,
    period_day: 1,
    first_lesson: '2026-12-20',
    enrollments: [
      {
        ...an,
        enrollment_id: 'e1',
        status: 'ACTIVE',
        over: false,
        policy_id: null,
        method: '',
        packages: 0,
        sessions_left: 0,
        attended: 0,
        unpaid_package: 0,
        opening: null,
        can_carry: false,
        discount_percent: 0,
        discount_amount: 0,
        discount_reason: '',
        discount_until: '',
      },
    ],
  }
  const chosen: ClassTuition = { ...tuition, policy_id: 'p1', period_day: 20 }
  const calls = serve({
    ...signedIn,
    [`GET ${api}/tuition-policies`]: [[200, { policies: [policy] }]],
    [`GET ${api}/classes/k1/tuition`]: [
      [200, tuition],
      [200, chosen],
    ],
    [`PUT ${api}/classes/k1/tuition`]: [[200, chosen]],
    [`PUT ${api}/enrollments/e1/tuition`]: [[200, chosen]],
  })
  open('/noi-day/c1/lop/k1/hoc-phi')
  fireEvent.change(await screen.findByLabelText('Cách tính của lớp'), { target: { value: 'p1' } })
  expect(screen.getByLabelText('Kỳ học phí bắt đầu từ')).toHaveValue('20')
  press('Lưu cách tính')
  expect(await screen.findByText('Đã lưu cách tính.')).toBeInTheDocument()

  press('Giảm giá hoặc tính riêng: Nguyễn An')
  type('Giảm giá', 'amount')
  type('Giảm bao nhiêu tiền', '100000')
  type('Lý do giảm', 'Có chị cùng học')
  press('Lưu')
  await waitFor(() => expect(sent(calls)).toHaveLength(2))
  expect(sent(calls).map(([, body]) => body)).toEqual([
    { policy_id: 'p1', period_day: 20 },
    {
      policy_id: null,
      discount_percent: 0,
      discount_amount: 100_000,
      discount_reason: 'Có chị cùng học',
      discount_until: '',
    },
  ])
})

test('shows what a student owes and lowers a charge', async () => {
  const charge: Charge = {
    id: 'h1',
    class_name: 'Toán 6A',
    month: '2026-11',
    calculation: calculation(),
    original: 800_000,
    cost: 700_000,
    paid: 200_000,
    owed: 500_000,
    due_on: '2026-12-10',
    overdue: true,
    adjustments: [{ amount: -100_000, reason: 'Hỗ trợ', by: 'Lan', at: '2026-12-11T03:00:00Z' }],
  }
  const tuition: StudentTuition = {
    reserved: [],
    ...an,
    owed: 500_000,
    overdue: 500_000,
    credit: 0,
    enrollments: [],
    charges: [charge],
    statements: [
      {
        id: 't1',
        ref_code: 'VCABCDEFGH23',
        issued_on: '2026-12-01',
        due_on: '2026-12-10',
        amount: 800_000,
        owed: 500_000,
        charges: ['h1'],
      },
    ],
    settlements: [],
  }
  const calls = serve({
    ...signedIn,
    [`GET ${api}/debts`]: [
      [
        200,
        {
          students: [{ ...an, owed: 500_000, overdue: 500_000, credit: 0, due_on: '2026-12-10' }],
          owed: 500_000,
          overdue: 500_000,
          credit: 0,
        },
      ],
    ],
    [`GET ${api}/students/s1/tuition`]: [[200, tuition]],
    [`POST ${api}/charges/h1/adjustments`]: [
      [400, { code: 'invalid_amount', field: 'amount' }],
      [200, tuition],
    ],
  })
  open('/noi-day/c1/hoc-phi/cong-no')
  fireEvent.click(await screen.findByRole('link', { name: 'Nguyễn An' }))

  expect(await screen.findByText('Quá hạn 500.000đ. Hạn 10/12/2026.')).toBeInTheDocument()
  expect(screen.getByText('Mã VCABCDEFGH23. Hạn 10/12/2026.')).toBeInTheDocument()
  press('Điều chỉnh Học phí tháng 11/2026, Toán 6A')
  type('Số tiền', '900000')
  type('Lý do', 'Nhầm')
  press('Lưu')
  expect(await screen.findByText('Số tiền chưa đúng, hoặc nằm ngoài khoảng cho phép.')).toBeInTheDocument()
  type('Số tiền', '50000')
  press('Lưu')
  expect(await screen.findByText('Các khoản học phí')).toBeInTheDocument()
  expect(sent(calls)[1][1]).toEqual({ amount: -50_000, cost: 700_000, reason: 'Nhầm' })
})

test('is not offered to those who do not manage tuition', async () => {
  serve({ 'GET /v1/me': [[200, me({ ...center, role: 'TEACHER', permissions: ['class.view_own'] })]] })
  open('/noi-day/c1')
  expect(await screen.findByRole('link', { name: 'Lớp học' })).toBeInTheDocument()
  expect(screen.queryByRole('link', { name: 'Học phí và công nợ' })).not.toBeInTheDocument()
})

test('keeps the lessons that a student who left did not have', async () => {
  const student: StudentTuition = {
    ...an,
    owed: 3_000_000,
    overdue: 0,
    credit: 0,
    enrollments: [],
    charges: [],
    statements: [],
    settlements: [
      {
        ...an,
        enrollment_id: 'e1',
        class_id: 'k1',
        class_name: 'Toán 6A',
        course_name: 'Toán 6',
        method: 'COURSE',
        reason: 'KEPT',
        expires_on: '',
        sessions: 24,
        had: 10,
        unused: 14,
        reserved: 0,
        on_leaving: 'NONE',
        amount: 1_750_000,
        off_debt: 1_750_000,
        to_credit: 0,
      },
    ],
    reserved: [],
  }
  const reserved = [{ enrollment_id: 'e1', class_name: 'Toán 6A', course_name: 'Toán 6', sessions: 14 }]
  const calls = serve({
    ...signedIn,
    [`GET ${api}/students/s1/tuition`]: [
      [200, student],
      [200, { ...student, settlements: [], reserved }],
    ],
    [`POST ${api}/enrollments/e1/settlement`]: [[200, {}]],
  })
  open('/noi-day/c1/hoc-sinh/s1/hoc-phi')

  expect(await screen.findByText(/không trả lại khi nghỉ giữa khóa/)).toBeInTheDocument()
  press('Bảo lưu 14 buổi, Nguyễn An, Toán 6A')
  expect(screen.getByText(/lớp khác của khóa Toán 6. Không trả lại tiền, khoản còn nợ giữ nguyên/)).toBeInTheDocument()
  press('Bảo lưu')
  expect(await screen.findByText('Còn 14 buổi của Toán 6A')).toBeInTheDocument()
  expect(sent(calls)).toEqual([[`POST ${api}/enrollments/e1/settlement`, { amount: 1_750_000, leaving: 'RESERVE' }]])
})

test('enters what students owed before, once for each', async () => {
  const debt = { ...an, charge_id: 'n1', note: 'tháng 11', cost: 700_000, owed: 200_000, due_on: '2026-11-30' }
  const found = (student: typeof an | typeof chi, id: string) => ({
    ...student,
    id,
    birth_date: '',
    archived: false,
    guardians: [],
  })
  const calls = serve({
    ...signedIn,
    [`GET ${api}/opening-debts`]: [
      [200, { debts: [debt] }],
      [200, { debts: [debt, { ...debt, ...binh, charge_id: 'n2', note: '', cost: 50_000, owed: 50_000 }] }],
    ],
    [`GET ${api}/students?page=1&q=n`]: [
      [200, { total: 3, students: [found(an, 's1'), found({ ...binh, consent: 'GRANTED' }, 's2'), found(chi, 's3')] }],
    ],
    [`POST ${api}/opening-debts`]: [
      [400, { code: 'invalid_amount', field: 's2' }],
      [201, { debts: [] }],
    ],
  })
  open('/noi-day/c1/hoc-phi/no-cu')
  expect(await screen.findByText(/700\.000đ, tháng 11/)).toBeInTheDocument()
  expect(screen.getByText('Còn phải đóng 200.000đ.')).toBeInTheDocument()

  type('Tìm học sinh', 'n')
  fireEvent.click(await screen.findByRole('button', { name: 'Thêm Trần Bình, HS0002' }))
  expect(screen.queryByRole('button', { name: /Thêm Lê Chi/ })).not.toBeInTheDocument()
  type('Số tiền Trần Bình còn nợ', '0')
  press('Lưu nợ cũ của 1 em')
  expect(await screen.findByRole('alert')).toHaveTextContent('Số tiền chưa đúng')
  type('Số tiền Trần Bình còn nợ', '50000')
  type('Hạn đóng', '2026-12-31')
  press('Lưu nợ cũ của 1 em')
  expect(await screen.findByText('Đã nhập nợ cũ.')).toBeInTheDocument()
  expect(await screen.findByText('Đã nhập (2)')).toBeInTheDocument()
  expect(sent(calls).slice(1)).toEqual([
    [`POST ${api}/opening-debts`, { due_on: '2026-12-31', debts: [{ student_id: 's2', amount: 50_000, note: '' }] }],
  ])
})

test('enters what is left of packages bought elsewhere, and undoes it', async () => {
  const enrollment = {
    ...an,
    enrollment_id: 'e1',
    status: 'ACTIVE' as const,
    over: false,
    policy_id: null,
    method: 'PACKAGE' as const,
    packages: 1,
    sessions_left: 10,
    attended: 2,
    unpaid_package: 1_200_000,
    opening: null,
    can_carry: true,
    discount_percent: 0,
    discount_amount: 0,
    discount_reason: '',
    discount_until: '',
  }
  const before: ClassTuition = {
    class_id: 'k1',
    class_name: 'Toán 6A',
    policy_id: 'p1',
    period_day: 1,
    first_lesson: '2026-12-20',
    enrollments: [enrollment, { ...enrollment, ...binh, enrollment_id: 'e2', attended: 0 }],
  }
  const after: ClassTuition = {
    ...before,
    enrollments: [
      {
        ...enrollment,
        sessions_left: 3,
        unpaid_package: 0,
        opening: { id: 'g1', sessions: 5, left: 3, unit_price: 90_000 },
        can_carry: false,
      },
    ],
  }
  const calls = serve({
    ...signedIn,
    [`GET ${api}/tuition-policies`]: [
      [200, { policies: [{ ...policy, method: 'PACKAGE', current: { ...policy.current, amount: 100_000 } }] }],
    ],
    [`GET ${api}/classes/k1/tuition`]: [
      [200, before],
      [200, after],
    ],
    [`POST ${api}/classes/k1/opening-sessions`]: [[201, after]],
    [`POST ${api}/enrollments/e1/opening-sessions/g1/reversal`]: [[200, before]],
  })
  open('/noi-day/c1/lop/k1/hoc-phi')
  fireEvent.click(await screen.findByRole('button', { name: 'Nhập gói mang sang' }))
  expect(screen.getByText(/^Đã học 2 buổi/)).toBeInTheDocument()
  press('Lưu')
  expect(await screen.findByText('Chưa có em nào được nhập số buổi.')).toBeInTheDocument()
  type('Số buổi Nguyễn An còn lại', '5')
  press('Lưu')
  fireEvent.click(await screen.findByRole('button', { name: 'Hủy gói mang sang của Nguyễn An' }))
  expect(screen.getByText('Gói mang sang 5 buổi, 90.000đ một buổi, còn 3 buổi.')).toBeInTheDocument()
  press('Hủy gói này')
  await waitFor(() => expect(sent(calls)).toHaveLength(2))
  expect(sent(calls)).toEqual([
    [
      `POST ${api}/classes/k1/opening-sessions`,
      {
        students: [{ enrollment_id: 'e1', sessions: 5, unit_price: 100_000, packages: 1, unpaid_package: 1_200_000 }],
      },
    ],
    [`POST ${api}/enrollments/e1/opening-sessions/g1/reversal`, undefined],
  ])
})
