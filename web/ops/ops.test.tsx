import { QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { expect, test } from 'vitest'
import { createQueryClient } from '../src/lib/queryClient'
import { press, serve, signedOut, type } from '../src/test/app'
import { App } from './App'
import type { GroupList, Me, Organization, Permission, PlanHistory, StaffMember, SupportAccess } from './client'

const all: Permission[] = [
  'staff.manage',
  'group.manage',
  'organization.view',
  'organization.suspend',
  'support.view_learning',
  'support.view_finance',
  'audit.view',
]
const support: Permission[] = ['organization.view', 'support.view_learning', 'support.view_finance']

const me = (permissions: Permission[], ...accesses: SupportAccess[]): Me => ({
  staff: { id: 's1', email: 'mai@example.test', display_name: 'Mai' },
  permissions,
  accesses,
})

const place: Organization = {
  id: 'c1',
  name: 'Trung tâm Hoa Mai',
  kind: 'CENTER',
  created_at: '2027-01-05T03:00:00Z',
  suspended_at: null,
  accesses: [],
}

const access = (minutes: number, scope: SupportAccess['scope'] = 'LEARNING'): SupportAccess => ({
  id: 'a1',
  organization_id: 'c1',
  organization_name: 'Trung tâm Hoa Mai',
  scope,
  reason: 'Khách báo điểm danh sai',
  // Long ago on this device's clock, which may be wrong.
  opened_at: '2020-01-06T03:00:00Z',
  expires_at: '2020-01-06T04:00:00Z',
  seconds_left: minutes * 60,
})

const admin: StaffMember = {
  id: 's1',
  email: 'mai@example.test',
  display_name: 'Mai',
  status: 'ACTIVE',
  group_ids: ['g1'],
  editable: true,
  is_self: true,
}

const groups: GroupList = {
  groups: [
    { id: 'g1', name: 'Quản trị', description: '', role_ids: ['r1'], member_ids: ['s1'], editable: true },
    { id: 'g2', name: 'Hỗ trợ', description: '', role_ids: ['r2'], member_ids: [], editable: true },
  ],
  roles: [
    { id: 'r1', code: 'SYSTEM_ADMIN', name: 'Quản trị hệ thống', permissions: all, assignable: true },
    { id: 'r2', code: 'SUPPORT', name: 'Hỗ trợ khách hàng', permissions: support, assignable: true },
  ],
}

function open(path: string) {
  const client = createQueryClient()
  client.setDefaultOptions({ queries: { ...client.getDefaultOptions().queries, retry: false } })
  render(
    <QueryClientProvider client={client}>
      <MemoryRouter initialEntries={[path]}>
        <App />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

test('signing in needs a code, and support staff see no staff pages', async () => {
  const calls = serve({
    'GET /v1/me': [signedOut],
    'POST /v1/auth/login': [
      [401, { code: 'wrong_credentials' }],
      [200, me(support)],
    ],
    'GET /v1/organizations': [[200, { organizations: [place], total: 1 }]],
  })
  open('/')

  await screen.findByRole('heading', { name: 'Đăng nhập nội bộ' })
  type('Email', 'mai@example.test')
  type('Mật khẩu', 'mat khau dai')
  type('Mã 6 số', '123 456')
  press('Đăng nhập')
  expect(await screen.findByText(/Mỗi mã chỉ dùng được một lần/)).toBeInTheDocument()
  press('Đăng nhập')

  expect(await screen.findByRole('link', { name: /Hoa Mai/ })).toHaveAttribute('href', '/trung-tam/c1')
  expect(calls.find(({ route }) => route.endsWith('login'))?.body).toEqual({
    email: 'mai@example.test',
    password: 'mat khau dai',
    code: '123 456',
  })
  for (const name of ['Nhân viên', 'Nhóm', 'Nhật ký']) expect(screen.queryByRole('link', { name })).toBeNull()
})

test('a setup link is looked up once, since each look makes a new secret', async () => {
  const calls = serve({
    'GET /v1/me': [signedOut],
    'POST /v1/setup/lookup': [
      [200, { email: 'mai@example.test', display_name: 'Mai', secret: 'ABCDEFGH', qr_png: 'AAAA' }],
    ],
    'POST /v1/setup': [
      [400, { code: 'wrong_code', field: 'code' }],
      [200, me([])],
    ],
  })
  open('/thiet-lap#bi-mat')

  await screen.findByRole('heading', { name: 'Chào Mai' })
  expect(screen.getByText('ABCD EFGH')).toBeInTheDocument()
  type('Mật khẩu mới', 'mat khau dai')
  type('Mã 6 số', '000000')
  press('Hoàn tất')
  await waitFor(() => expect(screen.getByLabelText('Mã 6 số')).toBeInvalid())
  type('Mã 6 số', '111111')
  press('Hoàn tất')

  expect(await screen.findByText(/chưa được xem danh sách trung tâm/)).toBeInTheDocument()
  expect(calls.filter(({ route }) => route.endsWith('lookup')).map(({ body }) => body)).toEqual([{ token: 'bi-mat' }])
  expect(calls.filter(({ route }) => route === 'POST /v1/setup').at(-1)?.body).toEqual({
    token: 'bi-mat',
    password: 'mat khau dai',
    code: '111111',
  })
})

test('data is opened with a reason and hidden once the look is closed', async () => {
  const calls = serve({
    'GET /v1/me': [[200, me(support)]],
    'GET /v1/organizations/c1': [[200, place]],
    'POST /v1/organizations/c1/support-accesses': [
      [400, { code: 'reason_too_short', field: 'reason' }],
      [201, access(60)],
    ],
    'GET /v1/support-accesses/a1': [[200, access(60)]],
    'GET /v1/support-accesses/a1/classes': [
      [
        200,
        {
          classes: [
            {
              id: 'k1',
              name: 'Toán 6A',
              subject: 'Toán',
              course: 'Toán 6',
              status: 'ACTIVE',
              students: 12,
              schedule: [],
            },
          ],
        },
      ],
    ],
    'POST /v1/support-accesses/a1/close': [[204]],
  })
  open('/trung-tam/c1')

  await screen.findByRole('heading', { name: 'Trung tâm Hoa Mai' })
  expect(screen.queryByRole('button', { name: /Tạm khóa/ })).toBeNull()
  type('Lý do', 'ngắn')
  press('Bắt đầu xem')
  await waitFor(() => expect(screen.getByLabelText('Lý do')).toBeInvalid())
  type('Lý do', 'Khách báo điểm danh sai')
  press('Bắt đầu xem')

  expect(await screen.findByRole('link', { name: /Toán 6A/ })).toHaveAttribute('href', '/xem/a1/lop/k1')
  expect(screen.getByText(/còn 60 phút/)).toBeInTheDocument()
  expect(calls.filter(({ route }) => route.endsWith('support-accesses')).at(-1)?.body).toEqual({
    scope: 'LEARNING',
    reason: 'Khách báo điểm danh sai',
  })
  // Each look is a line in the log, so it is read once.
  expect(calls.filter(({ route }) => route.endsWith('/classes'))).toHaveLength(1)

  press('Xem xong, đóng lại')
  expect(await screen.findByRole('heading', { name: 'Trung tâm Hoa Mai' })).toBeInTheDocument()
  expect(screen.queryByText(/Toán 6A/)).toBeNull()
})

test('nothing is shown after the hour is over', async () => {
  serve({ 'GET /v1/me': [[200, me(support)]], 'GET /v1/support-accesses/a1': [[200, access(-1)]] })
  open('/xem/a1')
  expect(await screen.findByRole('heading', { name: 'Lượt xem đã kết thúc' })).toBeInTheDocument()
})

test('an administrator suspends a place with a reason', async () => {
  const calls = serve({
    'GET /v1/me': [[200, me(all)]],
    'GET /v1/organizations/c1': [[200, place]],
    'PUT /v1/organizations/c1/suspension': [[200, { ...place, suspended_at: '2027-01-06T03:00:00Z' }]],
  })
  open('/trung-tam/c1')

  fireEvent.click(await screen.findByRole('button', { name: 'Tạm khóa…' }))
  type('Lý do', 'Chủ trung tâm yêu cầu')
  press('Tạm khóa')

  expect(await screen.findByText(/Đang tạm khóa từ/)).toBeInTheDocument()
  expect(calls.at(-1)?.body).toEqual({ suspended: true, reason: 'Chủ trung tâm yêu cầu' })
})

test('a place that a colleague has suspended meanwhile is not reopened by trying again', async () => {
  serve({
    'GET /v1/me': [[200, me(all)]],
    'GET /v1/organizations/c1': [
      [200, place],
      [200, { ...place, suspended_at: '2027-01-06T03:00:00Z' }],
    ],
    'PUT /v1/organizations/c1/suspension': [[409, { code: 'conflict' }]],
  })
  open('/trung-tam/c1')

  fireEvent.click(await screen.findByRole('button', { name: 'Tạm khóa…' }))
  type('Lý do', 'Chủ trung tâm yêu cầu')
  press('Tạm khóa')

  expect(await screen.findByRole('button', { name: 'Mở lại…' })).toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Mở lại' })).toBeNull()
  expect(screen.getByText(/Không đổi được ở trạng thái hiện tại/)).toBeInTheDocument()
})

test('a new member of staff gets a link that is shown once', async () => {
  const calls = serve({
    'GET /v1/me': [[200, me(all)]],
    'GET /v1/staff': [[200, { staff: [admin] }]],
    'GET /v1/groups': [[200, groups]],
    'POST /v1/staff': [
      [
        201,
        {
          ...admin,
          id: 's2',
          display_name: 'Lan',
          status: 'INVITED',
          link: 'https://noi-bo.test/thiet-lap#x',
          expires_at: '2027-01-08T03:00:00Z',
        },
      ],
    ],
  })
  open('/nhan-vien')

  await screen.findByRole('heading', { name: 'Thêm nhân viên' })
  type('Họ và tên', 'Lan')
  type('Email', 'lan@example.test')
  fireEvent.click(screen.getByLabelText('Hỗ trợ'))
  press('Thêm và tạo link thiết lập')

  expect(await screen.findByLabelText('Link thiết lập')).toHaveValue('https://noi-bo.test/thiet-lap#x')
  expect(calls.find(({ route }) => route === 'POST /v1/staff')?.body).toEqual({
    email: 'lan@example.test',
    display_name: 'Lan',
    group_ids: ['g2'],
  })
})

test('the last administrator cannot be taken out of the group', async () => {
  const calls = serve({
    'GET /v1/me': [[200, me(all)]],
    'GET /v1/staff': [[200, { staff: [admin] }]],
    'GET /v1/groups': [[200, groups]],
    'DELETE /v1/groups/g1/members/s1': [[409, { code: 'last_admin' }]],
    'PUT /v1/groups/g2/members/s1': [
      [200, { ...groups, groups: [groups.groups[0], { ...groups.groups[1], member_ids: ['s1'] }] }],
    ],
  })
  open('/nhom')

  await screen.findByRole('heading', { name: 'Quản trị' })
  press('Bỏ Mai')
  expect(calls.some(({ route }) => route.startsWith('DELETE'))).toBe(false)
  press('Bỏ khỏi nhóm Mai')
  expect(await screen.findByText(/ít nhất một quản trị hệ thống/)).toBeInTheDocument()

  const card = screen.getByRole('heading', { name: 'Hỗ trợ' }).closest('li')!
  fireEvent.change(within(card).getByLabelText('Thêm người'), { target: { value: 's1' } })
  fireEvent.click(within(card).getAllByRole('button', { name: 'Thêm' }).at(-1)!)
  expect(await within(card).findByRole('button', { name: 'Bỏ Mai' })).toBeInTheDocument()
})

test('the log reads as sentences and loads older pages', async () => {
  const entry = {
    id: 'l1',
    at: '2027-01-05T03:00:00Z',
    staff_name: 'Mai',
    organization_id: 'c1',
    organization_name: 'Trung tâm Hoa Mai',
    subject_name: '',
    object_name: '',
  }
  serve({
    'GET /v1/me': [[200, me(all)]],
    'GET /v1/audit-logs': [
      [
        200,
        {
          entries: [{ ...entry, action: 'support.open', details: { scope: 'FINANCE', reason: 'Khách báo sai tiền' } }],
          next: 'l1',
        },
      ],
    ],
    'GET /v1/audit-logs?before=l1': [
      [200, { entries: [{ ...entry, id: 'l0', action: 'support.view', details: { screen: 'class' } }], next: '' }],
    ],
  })
  open('/nhat-ky')

  expect(await screen.findByText(/bắt đầu xem học phí và thanh toán của Trung tâm Hoa Mai/)).toBeInTheDocument()
  expect(screen.getByText('Lý do: Khách báo sai tiền')).toBeInTheDocument()
  press('Xem cũ hơn')
  expect(await screen.findByText(/mở một lớp của Trung tâm Hoa Mai/)).toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Xem cũ hơn' })).toBeNull()
})

const accountant: Permission[] = ['organization.view', 'subscription.manage']
const trial: PlanHistory['periods'][number] = {
  id: 'p1',
  plan_name: 'Dùng thử miễn phí',
  kind: 'TRIAL',
  state: 'CURRENT',
  first_day: '2027-01-24',
  last_day: '2027-04-24',
  stopped_at: null,
}
const history: PlanHistory = {
  status: 'ACTIVE',
  active_students: 120,
  student_limit: 300,
  limited_from: '2027-05-09',
  free_from: '2027-04-25',
  periods: [trial],
}
const plans = {
  plans: [
    ['t', 'TRIAL', 'Dùng thử miễn phí', 300, 0, false],
    ['c', 'CENTER', 'Trung tâm', 150, 299000, true],
  ].map(([id, code, name, student_limit, monthly_price, on_sale]) => ({
    id,
    code,
    name,
    student_limit,
    monthly_price,
    on_sale,
    features: [],
  })),
  features: [],
}

test('an accountant finds who is about to run out and turns a plan on after the trial', async () => {
  const calls = serve({
    'GET /v1/me': [[200, me(accountant)]],
    'GET /v1/subscriptions?state=ENDING': [
      [
        200,
        {
          subscriptions: [
            {
              organization: place,
              status: 'ACTIVE',
              plan_name: 'Dùng thử miễn phí',
              last_day: '2027-04-24',
              student_limit: 300,
              active_students: 120,
            },
          ],
          total: 1,
        },
      ],
    ],
    'GET /v1/organizations/c1': [[200, place]],
    'GET /v1/plans': [[200, plans]],
    'GET /v1/organizations/c1/periods': [[200, history]],
    'POST /v1/organizations/c1/periods': [
      [409, { code: 'plan_overlaps' }],
      [
        201,
        {
          ...history,
          periods: [
            { ...trial, id: 'p2', plan_name: 'Trung tâm', kind: 'PAID', state: 'PLANNED', first_day: '2027-04-25' },
            trial,
          ],
        },
      ],
    ],
  })
  open('/goi')

  const link = await screen.findByRole('link', { name: /Hoa Mai/ })
  expect(link).toHaveTextContent('đến hết 24/04/2027')
  expect(link).toHaveTextContent('120/300 học sinh')
  fireEvent.click(link)
  expect(await screen.findByText(/Từ 09\/05\/2027 không thêm được học sinh/)).toBeInTheDocument()
  press('Bật gói…')
  expect(await screen.findByLabelText('Ngày bắt đầu')).toHaveValue('2027-04-25')
  expect(screen.getByLabelText('Gói')).toHaveValue('c')
  type('Số tháng', '3')
  type('Lý do', 'Khách chuyển khoản ngày 05/03')
  press('Lưu')
  expect(await screen.findByText(/Khoảng ngày này đã có gói khác/)).toBeInTheDocument()
  press('Lưu')

  expect(await screen.findByText('Đã bật gói.')).toBeInTheDocument()
  expect(screen.getByText('Trung tâm, trả tiền')).toBeInTheDocument()
  expect(screen.queryByText(/không thêm được học sinh/)).toBeNull()
  expect(calls.filter(({ route }) => route.startsWith('POST')).at(-1)?.body).toEqual({
    plan_id: 'c',
    kind: 'PAID',
    first_day: '2027-04-25',
    months: 3,
    reason: 'Khách chuyển khoản ngày 05/03',
  })
})

test('a plan that a colleague has stopped meanwhile is shown as they left it', async () => {
  serve({
    'GET /v1/me': [[200, me(accountant)]],
    'GET /v1/organizations/c1': [[200, place]],
    'GET /v1/organizations/c1/periods': [
      [200, history],
      [200, { ...history, status: 'EXPIRED', periods: [{ ...trial, state: 'STOPPED' }] }],
    ],
    'POST /v1/organizations/c1/periods/p1/stop': [[409, { code: 'conflict' }]],
  })
  open('/trung-tam/c1')

  fireEvent.click(await screen.findByRole('button', { name: 'Dừng gói…' }))
  type('Lý do', 'Bật nhầm trung tâm khác')
  press('Dừng gói')

  expect(await screen.findByText(/Đã dừng sớm/)).toBeInTheDocument()
  expect(screen.getByText(/Không đổi được ở trạng thái hiện tại/)).toBeInTheDocument()
  expect(screen.queryByRole('button', { name: /Dừng gói/ })).toBeNull()
})
