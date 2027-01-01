import { expect, test } from '@playwright/test'
import { password, Person, unique } from '../src/api'
import { linkMailedTo } from '../src/mail'

test('E2E-IAM-001 · Đăng ký và mở trung tâm', async ({ page }) => {
  await page.goto('/dang-ky')
  await page.getByLabel('Họ và tên').fill('Cô Mai')
  await page.getByLabel('Email').fill(unique('mai'))
  await page.getByLabel('Mật khẩu').fill(password)
  await page.getByRole('button', { name: 'Tạo tài khoản' }).click()

  await expect(page.getByRole('heading', { name: 'Bạn dạy theo cách nào?' })).toBeVisible()
  await page.getByRole('radio', { name: /^Trung tâm/ }).check()
  await page.getByLabel('Tên trung tâm').fill('Trung tâm Hoa Mai')
  await page.getByRole('button', { name: 'Tạo', exact: true }).click()

  await expect(page.getByRole('heading', { name: 'Trung tâm Hoa Mai' })).toBeVisible()
  await expect(page.getByText(/Vai trò của bạn: Chủ$/)).toBeVisible()
  await expect(page.getByRole('link', { name: 'Nhân viên' })).toBeVisible()
})

test('E2E-IAM-002 · Đăng nhập và đăng xuất', async ({ page }) => {
  const person = await Person.register('Cô Lan')
  await page.goto('/dang-nhap')
  await page.getByLabel('Email').fill(person.email)
  await page.getByLabel('Mật khẩu').fill('sai mat khau')
  await page.getByRole('button', { name: 'Đăng nhập' }).click()
  await expect(page.getByRole('alert')).toHaveText('Email hoặc mật khẩu chưa đúng.')

  await page.getByLabel('Mật khẩu').fill(password)
  await page.getByRole('button', { name: 'Đăng nhập' }).click()
  await page.getByRole('button', { name: 'Đăng xuất' }).click()
  await expect(page.getByRole('heading', { name: 'Đăng nhập' })).toBeVisible()

  // Signed out on the server, not only on this screen.
  await page.goto('/tao-moi')
  await expect(page.getByRole('heading', { name: 'Đăng nhập' })).toBeVisible()
})

test('E2E-IAM-004 · Quên mật khẩu', async ({ page }) => {
  const person = await Person.register('Cô Lan')
  await page.goto('/dang-nhap')
  await page.getByRole('link', { name: 'Quên mật khẩu?' }).click()
  // Until the next page is there, the field with the same label is the one of this page.
  await expect(page.getByRole('heading', { name: 'Quên mật khẩu' })).toBeVisible()
  await page.getByLabel('Email').fill(person.email)
  await page.getByRole('button', { name: 'Gửi link đặt lại' }).click()
  await expect(page.getByRole('status')).toContainText('bạn sẽ nhận được link đặt lại mật khẩu')

  await page.goto(await linkMailedTo(person.email, 'mật khẩu'))
  await page.getByLabel('Mật khẩu mới').fill('mat khau moi tinh')
  await page.getByRole('button', { name: 'Đổi mật khẩu' }).click()
  await expect(page.getByRole('heading', { name: 'Đã đổi mật khẩu' })).toBeVisible()

  await page.getByRole('link', { name: 'Đăng nhập' }).click()
  await page.getByLabel('Email').fill(person.email)
  await page.getByLabel('Mật khẩu').fill('mat khau moi tinh')
  await page.getByRole('button', { name: 'Đăng nhập' }).click()
  await expect(page.getByRole('button', { name: 'Đăng xuất' })).toBeVisible()
})

test('E2E-IAM-008 · Mở một trang khi chưa đăng nhập rồi quay lại đúng trang đó', async ({ page }) => {
  const owner = await Person.owner()
  await page.goto(`${owner.home}/hoc-sinh/them`)
  await page.getByLabel('Email').fill(owner.email)
  await page.getByLabel('Mật khẩu').fill(password)
  await page.getByRole('button', { name: 'Đăng nhập' }).click()

  await expect(page).toHaveURL(`${owner.home}/hoc-sinh/them`)
  await expect(page.getByRole('heading', { name: 'Thêm học sinh' })).toBeVisible()
})
