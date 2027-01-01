import { expect, test } from '@playwright/test'
import { Person } from '../src/api'
import { lastMonth } from '../src/dates'

test('E2E-TUI-001 · Chốt học phí một tháng', async ({ page }) => {
  const owner = await Person.owner()
  const student = await owner.student('Nguyễn An')
  await owner.enroll(await owner.pastClass('Toán 6A', 4, 1_200_000), [student])
  await owner.signIn(page)

  await page.goto(`${owner.home}/hoc-phi/thang/${lastMonth()}`)
  await expect(page.getByText('Còn 4 buổi chưa điểm danh xong.')).toBeVisible()
  await expect(page.getByRole('checkbox', { name: /Nguyễn An/ })).toBeChecked()
  await page.getByRole('button', { name: 'Phát hành 1 khoản, 1.200.000đ' }).click()

  await expect(page.getByText('Đã phát hành 1 khoản, tổng 1.200.000đ.')).toBeVisible()
  await expect(page.getByRole('button', { name: /^Phát hành/ })).toHaveCount(0)
  await page.goto(`${owner.home}/thu-tien`)
  await expect(page.getByText('Còn phải đóng 1.200.000đ')).toBeVisible()
})

test('E2E-PAY-001 · Ghi nhận học phí đã đóng đủ', async ({ page }) => {
  const owner = await Person.owner()
  await owner.owing('Nguyễn An', 1_200_000)
  await owner.signIn(page)

  await page.goto(`${owner.home}/thu-tien`)
  await page.getByRole('checkbox', { name: 'Nguyễn An: Đã nhận đủ 1.200.000đ' }).check()
  await page.getByRole('button', { name: 'Xác nhận 1 phiếu, 1.200.000đ' }).click()
  await page.getByLabel('Hình thức').selectOption({ label: 'Tiền mặt' })
  await page.getByRole('button', { name: 'Đã nhận tiền' }).click()

  await expect(page.getByRole('heading', { name: 'Còn phải thu (0)' })).toBeVisible()
  await page.getByText('Các khoản gần đây').click()
  await expect(page.getByText(/Tiền mặt/)).toBeVisible()
})

test('E2E-PAY-007 · Soạn tin nhắc phí có mã QR', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write'])
  const owner = await Person.owner()
  await owner.useAccount()
  await owner.owing('Nguyễn An', 1_200_000)
  await owner.signIn(page)

  await page.goto(`${owner.home}/thu-tien`)
  await page.getByRole('link', { name: 'Nhắc phí Nguyễn An, 1.200.000đ' }).click()
  const code = page.getByRole('img', { name: /^Mã VietQR chuyển 1\.200\.000đ/ })
  await expect(code).toBeVisible()
  expect(await code.evaluate((image: HTMLImageElement) => image.naturalWidth)).toBeGreaterThan(200)
  const text = page.getByLabel('Tin nhắn')
  await expect(text).toHaveValue(/Nguyễn An[^]*1\.200\.000/)

  await page.getByRole('button', { name: 'Sao chép tin nhắn' }).click()
  await expect(page.getByRole('status')).toContainText('Đã sao chép tin nhắn.')
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(await text.inputValue())

  await page.getByRole('link', { name: 'Thu tiền và nhắc phí' }).click()
  await expect(page.getByText(/^Đã mở tin để gửi ngày/)).toBeVisible()
})
