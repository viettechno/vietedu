import { expect, test } from '@playwright/test'
import { password, Person, unique } from '../src/api'

test('E2E-PAR-001 · Phụ huynh nhận link mời và xem học phí của con', async ({ page }) => {
  const owner = await Person.owner('Trung tâm Sao Mai')
  await owner.useAccount()
  const student = await owner.owing('Nguyễn An', 1_200_000)
  const link = await owner.parentLink(student)

  await page.goto(link)
  await expect(page.getByRole('heading', { name: 'Trung tâm Sao Mai mời phụ huynh' })).toBeVisible()
  // Whoever has the link does not learn whose it is.
  await expect(page.getByText('Nguyễn An')).toHaveCount(0)
  await page.getByRole('link', { name: 'Tạo tài khoản' }).click()
  await page.getByLabel('Họ và tên').fill('Mẹ An')
  await page.getByLabel('Email').fill(unique('me'))
  await page.getByLabel('Mật khẩu').fill(password)
  await page.getByRole('button', { name: 'Tạo tài khoản' }).click()

  const contact = page.getByLabel('Số điện thoại hoặc email của bạn')
  await contact.fill('0999999999')
  await page.getByRole('button', { name: 'Nhận quyền xem' }).click()
  await expect(page.getByRole('alert')).toContainText('Không khớp với liên hệ trung tâm đang lưu.')
  await contact.fill(student.guardians[0].phone)
  await page.getByRole('button', { name: 'Nhận quyền xem' }).click()

  await page.getByRole('link', { name: /Nguyễn An/ }).click()
  await page.getByRole('link', { name: 'Học phí' }).click()
  await expect(page.getByText('Còn phải đóng 1.200.000đ')).toBeVisible()
  await expect(page.getByRole('img', { name: /^Mã VietQR chuyển 1\.200\.000đ/ })).toBeVisible()

  await page.goto(link)
  await expect(page.getByRole('heading', { name: 'Link mời không còn dùng được' })).toBeVisible()
})
