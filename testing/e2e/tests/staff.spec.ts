import { expect, test } from '@playwright/test'
import { password, Person } from '../src/api'
import { opsURL } from '../src/settings'
import { administrator, codeOf } from '../src/staff'

test.use({ baseURL: opsURL })

test('E2E-ADM-001 · Thiết lập tài khoản nội bộ và đăng nhập hai bước', async ({ page }) => {
  const { email, secret } = await administrator(page)
  await page.getByRole('button', { name: 'Đăng xuất' }).click()

  await page.getByLabel('Email').fill(email)
  await page.getByLabel('Mật khẩu').fill(password)
  await page.getByLabel('Mã 6 số').fill('000000')
  await page.getByRole('button', { name: 'Đăng nhập' }).click()
  await expect(page.getByRole('alert')).toBeVisible()

  // Each code works once, so the one of the setup is spent.
  await page.getByLabel('Mã 6 số').fill(codeOf(secret, 1))
  await page.getByRole('button', { name: 'Đăng nhập' }).click()
  await expect(page.getByRole('heading', { name: 'Trung tâm', level: 1 })).toBeVisible()
})

test('E2E-ADM-002 · Mở dữ liệu của trung tâm để hỗ trợ', async ({ page }) => {
  const center = `Trung tâm ${Date.now()}`
  const owner = await Person.owner(center)
  await owner.pastClass('Toán 6A', 1)
  await administrator(page)

  await page.getByLabel('Tìm theo tên').fill(center)
  await page.getByRole('link', { name: center }).click()
  await page.getByLabel('Cần xem').selectOption({ label: 'Lớp, lịch và điểm danh' })
  await page.getByLabel('Lý do').fill('Cô chủ báo buổi học bị sai giờ')
  await page.getByRole('button', { name: 'Bắt đầu xem' }).click()

  await expect(page.getByText(`Đang xem dữ liệu của ${center}`)).toBeVisible()
  await expect(page.getByText(/Chỉ xem, còn (59|60) phút/)).toBeVisible()
  await expect(page.getByRole('link', { name: /Toán 6A/ })).toBeVisible()
  const opened = page.url()
  await page.getByRole('button', { name: 'Xem xong, đóng lại' }).click()
  await expect(page.getByRole('heading', { name: center })).toBeVisible()

  await page.goto(opened)
  await expect(page.getByRole('heading', { name: 'Lượt xem đã kết thúc' })).toBeVisible()
})
