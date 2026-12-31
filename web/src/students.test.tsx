import { cleanup, fireEvent, screen, waitFor, within } from '@testing-library/react'
import { expect, test } from 'vitest'
import type { ImportPreview, Student, StudentPage } from './api/client'
import { ApiError } from './api/client'
import { errorMessage } from './api/messages'
import { center, me, open, press, serve, type } from './test/app'

const manager = {
  ...center,
  permissions: [...center.permissions, 'student.view_own', 'student.view', 'student.manage'],
}
const signedIn = { 'GET /v1/me': [[200, me(manager as typeof center)]] } satisfies Parameters<typeof serve>[0]
const api = '/v1/organizations/c1'

const noAccess = { access: 'NONE', invite_expires_at: '', account_name: '', sibling_access: false } as const
const an: Student = {
  id: 's1',
  code: 'HS0001',
  full_name: 'Nguyễn An',
  birth_date: '2015-09-30',
  address: '',
  archived: false,
  erased: false,
  consent: 'PENDING',
  guardians: [
    { id: 'g1', full_name: 'Hoa', relation: 'MOTHER', phone: '0912345678', email: '', other_students: 1, ...noAccess },
    {
      id: 'g2',
      full_name: 'Bà Sáu',
      relation: 'OTHER',
      phone: '0900000001',
      email: '',
      other_students: 0,
      ...noAccess,
    },
  ],
  consents: [],
  enrollments: [],
}
const page = (...students: StudentPage['students']): StudentPage => ({
  students,
  total: students.length,
  missing_consent: students.length,
})

test('finds a student and comes back to the same search', async () => {
  serve({
    ...signedIn,
    [`GET ${api}/students?page=1`]: [[200, page(an, { ...an, id: 's2', full_name: 'Trần Bình' })]],
    [`GET ${api}/students?page=1&q=an`]: [[200, page(an)]],
    [`GET ${api}/students/s1`]: [[200, an]],
  })
  open('/noi-day/c1/hoc-sinh')

  await screen.findByText('Trần Bình')
  expect(screen.getByRole('button', { name: 'Cần xin đồng ý (2)' })).toBeInTheDocument()
  type('Tìm học sinh', 'an')
  await waitFor(() => expect(screen.queryByText('Trần Bình')).not.toBeInTheDocument())

  fireEvent.click(screen.getByRole('link', { name: /Nguyễn An/ }))
  expect(await screen.findByRole('heading', { name: 'Nguyễn An' })).toBeInTheDocument()
  expect(screen.getByText('30/09/2015')).toBeInTheDocument()
  expect(screen.getByText('Chưa có đồng ý')).toBeInTheDocument()
})

test('those who may only look get no buttons', async () => {
  serve({
    'GET /v1/me': [[200, me({ ...center, role: 'TEACHER', permissions: ['student.view_own'] })]],
    [`GET ${api}/students?page=1`]: [[200, page()]],
    [`GET ${api}/students/s1`]: [[200, an]],
  })
  open('/noi-day/c1/hoc-sinh')
  await screen.findByText('Bạn chưa được xếp lớp nào có học sinh.')
  expect(screen.queryByRole('link', { name: 'Thêm học sinh' })).not.toBeInTheDocument()
})

test('a possible duplicate can still be added, once confirmed', async () => {
  const calls = serve({
    ...signedIn,
    [`POST ${api}/students`]: [
      [409, { code: 'possible_duplicate' }],
      [201, an],
    ],
  })
  open('/noi-day/c1/hoc-sinh/them')

  await screen.findByRole('heading', { name: 'Thêm học sinh' })
  type('Họ và tên học sinh', 'Nguyễn An')
  type('Tên phụ huynh', 'Hoa')
  type('Quan hệ với học sinh', 'MOTHER')
  type('Số điện thoại', '0912345678')
  press('Thêm học sinh')
  expect(await screen.findByText(/Có thể em này đã có hồ sơ/)).toBeInTheDocument()

  // Other details make it another question.
  type('Số điện thoại', '0912345679')
  expect(await screen.findByRole('button', { name: 'Thêm học sinh' })).toBeInTheDocument()
  press('Thêm học sinh')

  expect(await screen.findByRole('heading', { name: 'Nguyễn An' })).toBeInTheDocument()
  expect(calls.filter((call) => call.route.startsWith('POST')).map((call) => call.body)).toEqual([
    expect.objectContaining({ full_name: 'Nguyễn An', allow_duplicate: false }),
    expect.objectContaining({
      guardian: { full_name: 'Hoa', relation: 'MOTHER', phone: '0912345679', email: '' },
      allow_duplicate: false,
    }),
  ])
})

test('confirming a possible duplicate says so to the server', async () => {
  const calls = serve({
    ...signedIn,
    [`POST ${api}/students`]: [
      [409, { code: 'possible_duplicate' }],
      [201, an],
    ],
  })
  open('/noi-day/c1/hoc-sinh/them')
  await screen.findByRole('heading', { name: 'Thêm học sinh' })
  type('Họ và tên học sinh', 'An')
  type('Tên phụ huynh', 'Hoa')
  type('Quan hệ với học sinh', 'MOTHER')
  press('Thêm học sinh')
  fireEvent.click(await screen.findByRole('button', { name: 'Vẫn thêm hồ sơ mới' }))
  await screen.findByRole('heading', { name: 'Nguyễn An' })
  expect(calls.filter((call) => call.route.startsWith('POST'))[1].body).toMatchObject({ allow_duplicate: true })
})

test('records what a parent answered', async () => {
  const calls = serve({
    ...signedIn,
    [`GET ${api}/students/s1`]: [[200, an]],
    [`GET ${api}/consent-form`]: [[200, { version: 3, purpose: 'X', body: 'Nội dung mẫu' }]],
    [`POST ${api}/students/s1/consents`]: [[201, { ...an, consent: 'GRANTED' }]],
  })
  open('/noi-day/c1/hoc-sinh/s1')

  fireEvent.click(await screen.findByRole('button', { name: 'Ghi câu trả lời của phụ huynh' }))
  await screen.findByRole('heading', { name: 'Câu trả lời của phụ huynh' })
  expect(within(screen.getByLabelText('Người trả lời')).getAllByRole('option')).toHaveLength(1) // Not the grandmother.
  expect(screen.getByLabelText('Đồng ý')).not.toBeChecked()

  fireEvent.click(screen.getByLabelText('Đồng ý'))
  type('Trả lời qua', 'MESSAGE')
  type('Ngày trả lời', '2026-12-20')
  type('Bằng chứng ở đâu', 'Zalo cô Lan')
  press('Lưu')

  expect(await screen.findByText('Đã đồng ý')).toBeInTheDocument()
  expect(calls.find((call) => call.route.startsWith('POST'))?.body).toEqual({
    guardian_id: 'g1',
    decision: 'GRANTED',
    method: 'MESSAGE',
    decided_on: '2026-12-20',
    evidence_note: 'Zalo cô Lan',
    form_version: 3,
  })
})

test('saving a student sends only what was changed', async () => {
  const calls = serve({
    ...signedIn,
    [`GET ${api}/students/s1`]: [[200, an]],
    [`PATCH ${api}/students/s1`]: [[200, { ...an, address: 'Huế' }]],
  })
  open('/noi-day/c1/hoc-sinh/s1')
  fireEvent.click(await screen.findByRole('button', { name: 'Sửa hồ sơ' }))
  type('Địa chỉ (không bắt buộc)', 'Huế')
  press('Lưu')
  expect(await screen.findByText('Huế')).toBeInTheDocument()
  expect(calls.find((call) => call.route.startsWith('PATCH'))?.body).toEqual({ address: 'Huế' })
})

test('editing a shared contact warns about the other students', async () => {
  const calls = serve({
    ...signedIn,
    [`GET ${api}/students/s1`]: [[200, an]],
    [`PATCH ${api}/students/s1/guardians/g1`]: [[200, an]],
  })
  open('/noi-day/c1/hoc-sinh/s1')
  fireEvent.click((await screen.findAllByRole('button', { name: 'Sửa liên hệ' }))[0])
  expect(screen.getByText(/dùng chung với 1 học sinh khác/)).toBeInTheDocument()
  type('Số điện thoại', '0987654321')
  press('Lưu')
  await screen.findByRole('heading', { name: 'Nguyễn An' })
  expect(calls.find((call) => call.route.startsWith('PATCH'))?.body).toEqual({ phone: '0987654321' })
})

const blank = { birth_date: '', guardian_name: 'Hoa', phone: '0912345678', email: '', consent: false, errors: [] }
const imported: ImportPreview = {
  already_imported: false,
  rows: [
    { ...blank, row: 2, status: 'READY', full_name: 'Bình' },
    {
      ...blank,
      row: 3,
      status: 'DUPLICATE',
      full_name: 'An',
      duplicate_of: { full_name: 'Nguyễn An', code: 'HS0001', certain: false },
    },
    {
      ...blank,
      row: 4,
      status: 'ERROR',
      full_name: 'Chi',
      phone: 'sai',
      errors: [{ column: 'phone', code: 'invalid_phone' }],
    },
  ],
}

test('an Excel file is previewed, then imported with the chosen duplicates', async () => {
  const calls = serve({
    ...signedIn,
    [`POST ${api}/student-imports/preview`]: [[200, imported]],
    [`POST ${api}/student-imports?add_duplicates=3`]: [[201, { added: 2, duplicates_skipped: 0, errors_skipped: 1 }]],
  })
  open('/noi-day/c1/hoc-sinh/nhap-excel')

  const file = new File(['PK'], 'lop6a.xlsx')
  fireEvent.change(await screen.findByLabelText('Chọn file Excel'), { target: { files: [file] } })

  expect(await screen.findByText(/lop6a.xlsx: 3 dòng/)).toBeInTheDocument()
  expect(screen.getByText(/Số điện thoại phụ huynh: Số điện thoại chưa đúng/)).toBeInTheDocument()
  expect(screen.getByRole('button', { name: 'Nhập 1 học sinh' })).toBeInTheDocument()

  fireEvent.click(screen.getByLabelText('Vẫn thêm dòng 3'))
  press('Nhập 2 học sinh')
  expect(await screen.findByRole('heading', { name: 'Đã nhập 2 học sinh' })).toBeInTheDocument()
  expect(calls.at(-1)?.body).toBe(calls.at(-2)?.body)
  expect(calls.at(-1)?.body).toBeInstanceOf(Blob)
})

test('a file without a needed column names it', async () => {
  serve({
    ...signedIn,
    [`POST ${api}/student-imports/preview`]: [[400, { code: 'missing_columns', field: 'consent' }]],
  })
  open('/noi-day/c1/hoc-sinh/nhap-excel')
  fireEvent.change(await screen.findByLabelText('Chọn file Excel'), { target: { files: [new File(['PK'], 'a.xlsx')] } })
  expect(await screen.findByText(/Cột cần sửa: Phụ huynh đã đồng ý/)).toBeInTheDocument()
})

test('a full plan says how many places are left', () => {
  const refused = (used: number) => errorMessage(new ApiError(409, { code: 'student_limit_reached', limit: 50, used }))
  expect(refused(41)).toBe(
    'Gói dịch vụ cho tối đa 50 học sinh, trung tâm đang có 41, chỉ còn chỗ cho 9 em. Hãy chọn bớt học sinh, hoặc đổi gói lớn hơn.',
  )
  expect(refused(50)).toContain('đang có 50, nên không thêm được')
})

const owner = { ...manager, permissions: [...manager.permissions, 'payment.record', 'tuition.manage'] }
const asOwner = { 'GET /v1/me': [[200, me(owner as typeof center)]] } satisfies Parameters<typeof serve>[0]

test('the owner erases a student after typing the code', async () => {
  const calls = serve({
    ...asOwner,
    [`GET ${api}/students/s1`]: [[200, an]],
    [`GET ${api}/students/s1/erasure`]: [
      [200, { outcome: 'ANONYMIZE', blockers: [], reserved_sessions: 3, uncharged: true }],
    ],
    [`POST ${api}/students/s1/erasure`]: [
      [400, { code: 'wrong_code', field: 'code' }],
      [200, { outcome: 'ANONYMIZE', blockers: [], reserved_sessions: 3, uncharged: true }],
    ],
  })
  const client = open('/noi-day/c1/hoc-sinh/s1')
  const draft = ['attendance-draft', 'c1', 'lesson']
  client.setQueryData(draft, { s2: { status: 'PRESENT', version: 0 } })
  expect(await screen.findByRole('link', { name: 'Tải hồ sơ của em' })).toHaveAttribute(
    'href',
    `${api}/students/s1/export`,
  )
  fireEvent.click(screen.getByRole('link', { name: 'Xóa hồ sơ của em' }))

  await screen.findByRole('heading', { name: 'Xóa hồ sơ của Nguyễn An' })
  expect(screen.getByText(/đang bảo lưu 3 buổi/)).toBeInTheDocument()
  expect(screen.getByText(/buổi đã học mà chưa tính tiền/)).toBeInTheDocument()
  expect(screen.getByText(/Liên hệ dùng chung với anh chị em/)).toBeInTheDocument()
  type('Gõ mã HS0001 để xác nhận', 'HS1')
  press('Xóa vĩnh viễn')
  await screen.findByText('Chưa đúng mã của em này.')
  type('Gõ mã HS0001 để xác nhận', 'HS0001')
  press('Xóa vĩnh viễn')
  expect(await screen.findByRole('heading', { name: 'Đã xóa hồ sơ' })).toBeInTheDocument()
  expect(client.getQueryData(['student', 'c1', 's1'])).toBeUndefined()
  expect(client.getQueryData(draft), 'not saved anywhere else').toBeDefined()
  expect(calls.filter((call) => call.route.startsWith('POST')).map((call) => call.body)).toEqual([
    { code: 'HS1' },
    { code: 'HS0001' },
  ])
})

test('what is unfinished comes before erasing', async () => {
  serve({
    ...asOwner,
    [`GET ${api}/students/s1`]: [[200, an]],
    [`GET ${api}/students/s1/erasure`]: [
      [200, { outcome: 'ANONYMIZE', blockers: ['ENROLLED', 'OWED'], reserved_sessions: 0, uncharged: false }],
    ],
  })
  open('/noi-day/c1/hoc-sinh/s1/xoa')
  expect(await screen.findByRole('link', { name: 'Xem học phí của em' })).toHaveAttribute(
    'href',
    '/noi-day/c1/hoc-sinh/s1/hoc-phi',
  )
  expect(screen.queryByRole('button', { name: 'Xóa vĩnh viễn' })).not.toBeInTheDocument()
})

test('an erased student cannot be changed, and others are not offered to erase', async () => {
  serve({
    ...signedIn,
    'GET /v1/me': [
      [200, me({ ...manager, role: 'ADMIN', permissions: ['student.view_own', 'student.manage'] } as typeof center)],
    ],
    [`GET ${api}/students/s1`]: [
      [200, an],
      [200, { ...an, full_name: 'Học sinh đã xóa', archived: true, erased: true, guardians: [] }],
    ],
  })
  open('/noi-day/c1/hoc-sinh/s1')
  await screen.findByRole('heading', { name: 'Nguyễn An' })
  expect(screen.queryByRole('link', { name: 'Xóa hồ sơ của em' })).not.toBeInTheDocument()
  cleanup()
  open('/noi-day/c1/hoc-sinh/s1')
  await screen.findByRole('heading', { name: 'Học sinh đã xóa' })
  expect(screen.queryByRole('button', { name: 'Sửa hồ sơ' })).not.toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Cho học lại' })).not.toBeInTheDocument()
})
