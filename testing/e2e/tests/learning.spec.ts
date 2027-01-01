import { readFile } from 'node:fs/promises'
import { expect, test } from '@playwright/test'
import { Person, phone } from '../src/api'
import { addDays, firstOfLastMonth, shown, today } from '../src/dates'

test('E2E-STU-001 · Thêm học sinh với ít thông tin nhất', async ({ page }) => {
  const owner = await Person.owner()
  await owner.signIn(page)
  await page.goto(owner.home)
  await page.getByRole('link', { name: 'Học sinh', exact: true }).click()
  await page.getByRole('link', { name: 'Thêm học sinh' }).first().click()
  await page.getByLabel('Họ và tên học sinh').fill('Nguyễn An')
  await page.getByLabel('Tên phụ huynh').fill('Nguyễn Thị Hoa')
  await page.getByLabel('Quan hệ với học sinh').selectOption({ label: 'Mẹ' })
  await page.getByLabel('Số điện thoại').fill(phone())
  await page.getByRole('button', { name: 'Thêm học sinh' }).click()

  await expect(page.getByRole('heading', { name: 'Nguyễn An' })).toBeVisible()
  await expect(page.getByText('Nguyễn Thị Hoa', { exact: true })).toBeVisible()
  await expect(page.getByText('Chưa có đồng ý')).toBeVisible()
})

test('E2E-STU-003 · Nhập học sinh từ Excel', async ({ page }) => {
  const owner = await Person.owner()
  await owner.signIn(page)
  await page.goto(`${owner.home}/hoc-sinh/nhap-excel`)
  await page.locator('input[type=file]').setInputFiles('fixtures/hoc-sinh.xlsx')

  await expect(page.getByRole('heading', { name: 'Xem trước' })).toBeVisible()
  await expect(page.getByText('1 dòng có lỗi, sẽ bị bỏ qua')).toBeVisible()
  await expect(page.getByRole('listitem').filter({ hasText: 'Lê Chi' }).first()).toContainText('dòng 4')
  await page.getByRole('button', { name: 'Nhập 2 học sinh' }).click()

  await expect(page.getByRole('heading', { name: 'Đã nhập 2 học sinh' })).toBeVisible()
  await page.getByRole('link', { name: 'Xem danh sách' }).click()
  await expect(page.getByText('Nguyễn An')).toBeVisible()
  await expect(page.getByText('Trần Bình')).toBeVisible()
  await expect(page.getByText('Lê Chi')).toHaveCount(0)
})

test('E2E-STU-007 · Tải rồi xóa hồ sơ học sinh', async ({ page }) => {
  const owner = await Person.owner()
  const student = await owner.student('Nguyễn An')
  await owner.signIn(page)
  await page.goto(`${owner.home}/hoc-sinh/${student.id}/xoa`)

  const download = page.waitForEvent('download')
  await page.getByRole('link', { name: 'Tải hồ sơ của em trước khi xóa' }).click()
  expect((await readFile(await (await download).path())).length).toBeGreaterThan(0)

  const code = page.getByLabel(`Gõ mã ${student.code} để xác nhận`)
  await code.fill('SAI')
  await page.getByRole('button', { name: 'Xóa vĩnh viễn' }).click()
  await expect(page.getByRole('alert')).toBeVisible()
  await code.fill(student.code)
  await page.getByRole('button', { name: 'Xóa vĩnh viễn' }).click()
  await expect(page.getByText('Hồ sơ của em đã được xóa hẳn.')).toBeVisible()

  await page.getByRole('link', { name: 'Danh sách học sinh' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
  await expect(page.getByText('Đang tải…')).toHaveCount(0)
  await expect(page.getByText('Nguyễn An')).toHaveCount(0)
})

test('E2E-CLS-001 · Tạo lớp có lịch hằng tuần và thêm học sinh', async ({ page }) => {
  const owner = await Person.owner()
  await owner.student('Nguyễn An')
  await owner.signIn(page)
  await page.goto(`${owner.home}/lop/them`)
  await page.getByLabel('Tên lớp').fill('Toán 6A')
  await page.getByLabel('Môn').fill('Toán')
  await page.getByLabel('Buổi 1', { exact: true }).selectOption({ label: 'Thứ Ba' })
  await page.getByLabel('Giờ bắt đầu buổi 1').fill('18:00')
  await page.getByLabel('Thời lượng buổi 1').selectOption('90')
  await page.getByLabel('Học từ ngày').fill(firstOfLastMonth())
  await page.getByRole('button', { name: 'Tạo lớp' }).click()
  await expect(page.getByRole('heading', { name: 'Toán 6A' })).toBeVisible()

  await page.getByRole('link', { name: 'Thêm học sinh' }).click()
  await page.getByRole('checkbox', { name: /Nguyễn An/ }).check()
  await page.getByRole('button', { name: 'Thêm 1 học sinh' }).click()
  await expect(page.getByRole('heading', { name: 'Toán 6A' })).toBeVisible()
  await expect(page.getByText('Nguyễn An').first()).toBeVisible()

  // One lesson a week, on the day that was chosen.
  await page.goto(`${owner.home}/lich`)
  await expect(page.getByRole('heading', { name: /^Thứ Ba/ })).toBeVisible()
  await expect(page.getByText('18:00', { exact: false })).toHaveCount(1)
})

test('E2E-ATT-001 · Điểm danh một buổi', async ({ page }) => {
  const owner = await Person.owner()
  const students = [await owner.student('Nguyễn An'), await owner.student('Trần Bình')]
  const opened = await owner.pastClass('Toán 6A', 1)
  await owner.enroll(opened, students)
  await owner.signIn(page)

  await page.goto(`${owner.home}/lich?tuan=${firstOfLastMonth()}`)
  await page.getByRole('link', { name: /^Điểm danh: Toán 6A/ }).click()
  await expect(page.getByText(shown(firstOfLastMonth()))).toBeVisible()
  await page.getByRole('button', { name: 'Tất cả có mặt' }).click()
  const binh = page.getByRole('group', { name: 'Trần Bình' })
  await binh.getByRole('button', { name: 'Vắng' }).click()
  await page.getByRole('button', { name: 'Lưu điểm danh 2 em' }).click()
  await expect(page.getByText('Đã lưu điểm danh.')).toBeVisible()

  await page.reload()
  const an = page.getByRole('group', { name: 'Nguyễn An' })
  await expect(an.getByRole('button', { name: 'Có mặt' })).toHaveAttribute('aria-pressed', 'true')
  await expect(binh.getByRole('button', { name: 'Vắng' })).toHaveAttribute('aria-pressed', 'true')
})

test('E2E-ATT-009 · Nhắc học phí quá hạn khi điểm danh', async ({ page, browser }) => {
  const owner = await Person.owner()
  const [an, binh] = [await owner.student('Nguyễn An'), await owner.student('Trần Bình')]
  const opened = await owner.pastClass('Toán 6A', 1)
  await owner.enroll(opened, [an, binh])
  await owner.owingFromBefore(an, 500_000, addDays(today(), -1))
  await owner.owingFromBefore(binh, 500_000, addDays(today(), 7))
  const [lesson] = await owner.lessons(opened)
  const sheet = `${owner.home}/lich/${lesson.id}/diem-danh`

  const teacher = await owner.hire('TEACHER', 'Cô Hoa')
  await owner.assign(lesson, teacher)
  const phoneOfTeacher = await browser.newContext()
  const theirs = await phoneOfTeacher.newPage()
  await teacher.signIn(theirs)
  await theirs.goto(sheet)
  // Exactly once and without an amount: only An is overdue.
  await expect(theirs.getByText('Quá hạn học phí', { exact: true })).toBeVisible()
  await expect(theirs.getByText('500.000đ')).toHaveCount(0)
  await expect(theirs.getByRole('link', { name: /Xem khoản cần thu/ })).toHaveCount(0)
  await theirs.getByRole('group', { name: 'Nguyễn An' }).getByRole('button', { name: 'Có mặt' }).click()
  await theirs.getByRole('button', { name: 'Lưu điểm danh 1 em' }).click()
  await expect(theirs.getByText('Đã lưu điểm danh.')).toBeVisible()
  await phoneOfTeacher.close()

  const receptionist = await owner.hire('RECEPTIONIST', 'Lễ tân')
  await receptionist.signIn(page)
  await page.goto(sheet)
  await expect(page.getByText('1 em có học phí quá hạn.')).toBeVisible()
  await expect(page.getByText('Quá hạn học phí 500.000đ')).toBeVisible()
  await page.getByRole('link', { name: 'Xem khoản cần thu: Nguyễn An' }).click()
  await expect(page.getByRole('heading', { name: 'Thu tiền của Nguyễn An' })).toBeVisible()
  await expect(page.getByText('Còn nợ 500.000đ')).toBeVisible()
})
