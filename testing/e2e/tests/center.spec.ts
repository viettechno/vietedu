import { expect, test } from '@playwright/test'
import { password, Person, unique } from '../src/api'

test('E2E-ORG-002 · Mời giáo viên vào làm', async ({ page, browser }) => {
  const owner = await Person.owner('Trung tâm Sao Mai')
  await owner.signIn(page)
  const email = unique('giaovien')

  await page.goto(`${owner.home}/nhan-vien`)
  await page.getByLabel('Email').fill(email)
  await page.getByLabel('Vai trò').selectOption({ label: 'Giáo viên' })
  await page.getByRole('button', { name: 'Tạo lời mời' }).click()
  const link = await page.getByLabel('Link lời mời').inputValue()
  await expect(page.getByRole('heading', { name: 'Lời mời đang chờ' })).toBeVisible()

  const phone = await browser.newContext()
  const teacher = await phone.newPage()
  await teacher.goto(link)
  await expect(teacher.getByRole('heading', { name: 'Tham gia Trung tâm Sao Mai' })).toBeVisible()
  await teacher.getByLabel('Họ và tên').fill('Thầy Nam')
  await teacher.getByLabel('Đặt mật khẩu').fill(password)
  await teacher.getByRole('button', { name: 'Tạo tài khoản và tham gia' }).click()
  await teacher.getByRole('link', { name: /Trung tâm Sao Mai/ }).click()

  await expect(teacher.getByText('Vai trò của bạn: Giáo viên')).toBeVisible()
  await expect(teacher.getByRole('link', { name: 'Lịch học và điểm danh' })).toBeVisible()
  await expect(teacher.getByRole('link', { name: /Học phí|Nhân viên|Cài đặt/ })).toHaveCount(0)
  await phone.close()

  await page.reload()
  await expect(page.getByRole('listitem').filter({ hasText: email })).toContainText('Thầy Nam')
})

test('E2E-SYS-003 · Màn hình điện thoại không tràn ngang, nút đủ lớn để bấm', async ({ page }) => {
  const owner = await Person.owner()
  const student = await owner.owing('Nguyễn Thị Phương Anh Thảo', 1_500_000)
  await owner.useAccount()
  const [opened] = (await owner.get<{ classes: { id: string }[] }>('/classes')).classes
  await owner.signIn(page)
  // The narrowest phones that are still in use.
  await page.setViewportSize({ width: 360, height: 640 })

  const pages = [
    '',
    '/nhan-vien',
    '/hoc-sinh',
    '/hoc-sinh/them',
    '/hoc-sinh/nhap-excel',
    `/hoc-sinh/${student.id}`,
    `/hoc-sinh/${student.id}/hoc-phi`,
    `/hoc-sinh/${student.id}/thu-tien`,
    '/lop',
    '/lop/them',
    `/lop/${opened.id}`,
    '/lich',
    '/hoc-bu',
    '/hoc-phi',
    '/hoc-phi/cong-no',
    '/thu-tien',
    '/goi-dich-vu',
    '/cai-dat',
    '/cai-dat/tai-khoan',
  ]
  for (const path of pages) {
    await page.goto(owner.home + path)
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
    await expect(page.getByText('Đang tải…')).toHaveCount(0)
    const problems = await page.evaluate(() => {
      const found: string[] = []
      const { scrollWidth, clientWidth } = document.documentElement
      if (scrollWidth > clientWidth) found.push(`rộng ${scrollWidth}px trên màn hình ${clientWidth}px`)
      for (const button of document.querySelectorAll('button, summary, select')) {
        const { height } = button.getBoundingClientRect()
        // Zero is not shown.
        if (height > 0 && height < 43.5) found.push(`"${button.textContent}" cao ${height}px`)
      }
      return found
    })
    expect(problems, path).toEqual([])
  }
})
