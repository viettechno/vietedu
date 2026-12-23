import { onlineManager, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, expect, test, vi } from 'vitest'
import { App } from './App'
import { ApiError, type Me, type Membership, type StaffList } from './api/client'
import { createQueryClient, shouldRetry } from './lib/queryClient'

afterEach(() => onlineManager.setOnline(true))

const center: Membership = {
  organization_id: 'c1',
  organization_name: 'Trung tâm Hoa Mai',
  organization_kind: 'CENTER',
  suspended: false,
  role: 'OWNER',
  permissions: ['organization.manage', 'staff.manage'],
}

const me = (...memberships: Membership[]): Me => ({
  user: { id: 'u1', email: 'an@example.test', display_name: 'An', email_verified: true },
  memberships,
})

type Answer = [status: number, body?: unknown] | Error

/** Answers requests by "METHOD /path". A list is used up in order, and its last answer repeats. */
function serve(routes: Record<string, Answer[]>) {
  const calls: { route: string; body: unknown }[] = []
  vi.stubGlobal(
    'fetch',
    vi.fn((path: string, init: RequestInit) => {
      const route = `${init.method} ${path}`
      calls.push({ route, body: init.body && JSON.parse(init.body as string) })
      const answers = routes[route]
      if (!answers) throw new Error(`unexpected ${route}`)
      const answer = answers.length > 1 ? answers.shift()! : answers[0]
      if (answer instanceof Error) return Promise.reject(answer)
      const [status, body] = answer
      return Promise.resolve(new Response(body === undefined ? null : JSON.stringify(body), { status }))
    }),
  )
  return calls
}

const signedOut: Answer = [401, { code: 'unauthenticated' }]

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

const type = (label: string, value: string) => fireEvent.change(screen.getByLabelText(label), { target: { value } })
const press = (name: string) => fireEvent.click(screen.getByRole('button', { name }))

test('signing in returns to the page that was asked for', async () => {
  const calls = serve({
    'GET /v1/me': [signedOut],
    'POST /v1/auth/login': [
      [401, { code: 'wrong_credentials' }],
      [200, me(center)],
    ],
  })
  open('/noi-day/c1')

  await screen.findByRole('heading', { name: 'Đăng nhập' })
  type('Email', 'an@example.test')
  type('Mật khẩu', 'mat khau')
  press('Đăng nhập')
  expect(await screen.findByText('Email hoặc mật khẩu chưa đúng.')).toBeInTheDocument()

  press('Đăng nhập')
  expect(await screen.findByRole('heading', { name: 'Trung tâm Hoa Mai' })).toBeInTheDocument()
  expect(calls.at(-1)?.body).toEqual({ email: 'an@example.test', password: 'mat khau' })
})

test('a new user creates their first place', async () => {
  const calls = serve({ 'GET /v1/me': [[200, me()]], 'POST /v1/organizations': [[201, center]] })
  open('/')

  fireEvent.click(await screen.findByLabelText(/Giáo viên tự do/))
  type('Tên lớp hoặc tên bạn', 'Lớp cô An')
  press('Tạo')

  expect(await screen.findByRole('heading', { name: 'Trung tâm Hoa Mai' })).toBeInTheDocument()
  expect(calls.at(-1)?.body).toEqual({ kind: 'INDIVIDUAL', name: 'Lớp cô An' })
})

test('a refused field says why next to it', async () => {
  serve({ 'GET /v1/me': [signedOut], 'POST /v1/auth/register': [[409, { code: 'email_taken', field: 'email' }]] })
  open('/dang-ky')

  type('Họ và tên', 'An')
  type('Email', 'an@example.test')
  type('Mật khẩu', 'mat khau')
  press('Tạo tài khoản')

  await waitFor(() => expect(screen.getByLabelText('Email')).toBeInvalid())
  expect(screen.getByLabelText('Email')).toHaveAccessibleDescription('Email này đã có tài khoản. Hãy đăng nhập.')
  expect(screen.getAllByRole('alert')).toHaveLength(1)
})

test('staff cannot see what they may not do', async () => {
  serve({ 'GET /v1/me': [[200, me({ ...center, role: 'TEACHER', permissions: ['class.view_own'] })]] })
  open('/noi-day/c1')

  await screen.findByRole('heading', { name: 'Trung tâm Hoa Mai' })
  expect(screen.queryByRole('link', { name: 'Nhân viên' })).not.toBeInTheDocument()
  expect(screen.queryByRole('link', { name: 'Cài đặt' })).not.toBeInTheDocument()
})

const staff: StaffList = {
  members: [
    {
      id: 'm1',
      display_name: 'An',
      email: 'an@example.test',
      role: 'OWNER',
      status: 'ACTIVE',
      is_self: true,
      editable: false,
    },
    {
      id: 'm2',
      display_name: 'Bình',
      email: 'binh@example.test',
      role: 'TEACHER',
      status: 'ACTIVE',
      is_self: false,
      editable: true,
    },
  ],
  invitations: [],
  assignable_roles: ['ADMIN', 'ACCOUNTANT', 'RECEPTIONIST', 'TEACHER'],
}

test('inviting shows the link once', async () => {
  const link = 'http://app.test/loi-moi#abc'
  const calls = serve({
    'GET /v1/me': [[200, me(center)]],
    'GET /v1/organizations/c1/staff': [[200, staff]],
    'POST /v1/organizations/c1/invitations': [
      [
        201,
        {
          invitation: {
            id: 'i1',
            email: 'chi@example.test',
            role: 'RECEPTIONIST',
            expires_at: '2027-01-08T18:00:00Z',
            expired: false,
          },
          link,
          email_queued: false,
        },
      ],
    ],
  })
  open('/noi-day/c1/nhan-vien')

  const form = (await screen.findByRole('heading', { name: 'Mời nhân viên' })).closest('form')!
  fireEvent.change(within(form).getByLabelText('Email'), { target: { value: 'chi@example.test' } })
  fireEvent.change(within(form).getByLabelText('Vai trò'), { target: { value: 'RECEPTIONIST' } })
  press('Tạo lời mời')

  expect(await screen.findByLabelText('Link lời mời')).toHaveValue(link)
  expect(screen.getByText(/đến 01:00 9\/1\/27/)).toBeInTheDocument() // Vietnam's date, not UTC's.
  expect(calls.find((call) => call.route.startsWith('POST'))?.body).toEqual({
    email: 'chi@example.test',
    role: 'RECEPTIONIST',
  })
})

test('stopping someone asks first', async () => {
  const calls = serve({
    'GET /v1/me': [[200, me(center)]],
    'GET /v1/organizations/c1/staff': [[200, staff]],
    'PATCH /v1/organizations/c1/staff/m2': [[200, staff.members[1]]],
  })
  open('/noi-day/c1/nhan-vien')

  fireEvent.click(await screen.findByRole('button', { name: 'Ngừng làm việc' }))
  expect(calls.some((call) => call.route.startsWith('PATCH'))).toBe(false)
  press('Ngừng')
  await waitFor(() =>
    expect(calls).toContainEqual({ route: 'PATCH /v1/organizations/c1/staff/m2', body: { status: 'REVOKED' } }),
  )
})

test('the next person on a shared phone starts from home', async () => {
  serve({
    'GET /v1/me': [[200, me(center)]],
    'POST /v1/auth/logout': [[204]],
    'POST /v1/auth/login': [[200, me({ ...center, organization_id: 'c2', organization_name: 'Trung tâm khác' })]],
  })
  open('/noi-day/c1')

  fireEvent.click(await screen.findByRole('button', { name: 'Đăng xuất' }))
  await screen.findByRole('heading', { name: 'Đăng nhập' })
  type('Email', 'binh@example.test')
  type('Mật khẩu', 'mat khau')
  press('Đăng nhập')

  expect(await screen.findByText('Trung tâm khác')).toBeInTheDocument()
})

test('losing the role leaves the page', async () => {
  serve({
    'GET /v1/me': [
      [200, me(center)],
      [200, me()],
    ],
    'GET /v1/organizations/c1/staff': [[404, { code: 'not_found' }]],
  })
  open('/noi-day/c1/nhan-vien')

  expect(await screen.findByRole('heading', { name: 'Không mở được' })).toBeInTheDocument()
})

const preview = { organization_name: 'Hoa Mai', email: 'chi@example.test', role: 'TEACHER', has_account: false }

test('an invited newcomer joins with a new account', async () => {
  const calls = serve({
    'GET /v1/me': [signedOut],
    'POST /v1/invitations/lookup': [[200, preview]],
    'POST /v1/invitations/accept': [[200, me({ ...center, role: 'TEACHER' })]],
  })
  open('/loi-moi#abc')

  await screen.findByRole('heading', { name: 'Tham gia Hoa Mai' })
  type('Họ và tên', 'Chi')
  type('Đặt mật khẩu', 'mat khau')
  press('Tạo tài khoản và tham gia')

  expect(await screen.findByText('Nơi bạn làm việc')).toBeInTheDocument()
  expect(calls.at(-1)?.body).toEqual({ token: 'abc', display_name: 'Chi', password: 'mat khau' })
})

test('someone with an account signs in, then returns to the invitation', async () => {
  serve({
    'GET /v1/me': [signedOut],
    'POST /v1/invitations/lookup': [[200, { ...preview, email: 'an@example.test', has_account: true }]],
    'POST /v1/auth/login': [[200, me()]],
  })
  open('/loi-moi#abc')

  fireEvent.click(await screen.findByRole('link', { name: 'Đăng nhập để nhận lời mời' }))
  type('Email', 'an@example.test')
  type('Mật khẩu', 'mat khau')
  press('Đăng nhập')

  expect(await screen.findByRole('button', { name: 'Nhận lời mời' })).toBeInTheDocument()
})

test('an invitation for another email asks to sign out', async () => {
  serve({ 'GET /v1/me': [[200, me()]], 'POST /v1/invitations/lookup': [[200, preview]] })
  open('/loi-moi#abc')

  expect(await screen.findByText(/Bạn đang đăng nhập bằng/)).toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Nhận lời mời' })).not.toBeInTheDocument()
})

test('a spent link explains itself', async () => {
  serve({ 'GET /v1/me': [signedOut], 'POST /v1/invitations/lookup': [[404, { code: 'link_invalid' }]] })
  open('/loi-moi#abc')
  expect(await screen.findByText('Lời mời không còn dùng được')).toBeInTheDocument()
})

test('recovers when the server comes back', async () => {
  serve({ 'GET /v1/me': [new TypeError('offline'), [200, me(center)]] })
  onlineManager.setOnline(false)
  open('/')

  expect(await screen.findByText(/Không kết nối được máy chủ/)).toBeInTheDocument()
  onlineManager.setOnline(true)
  if (screen.queryByRole('button', { name: 'Thử lại' })) press('Thử lại')
  expect(await screen.findByRole('heading', { name: 'Chào An' })).toBeInTheDocument()
})

test('unknown address', async () => {
  serve({ 'GET /v1/me': [signedOut] })
  open('/khong-co')
  expect(await screen.findByText('Không tìm thấy trang này.')).toBeInTheDocument()
})

test('retries failures but not refusals', () => {
  expect(shouldRetry(0, new TypeError('offline'))).toBe(true)
  expect(shouldRetry(0, new ApiError(503))).toBe(true)
  expect(shouldRetry(2, new ApiError(503))).toBe(false)
  expect(shouldRetry(0, new ApiError(403))).toBe(false)
})
