// Takes every screenshot of the guide from a local stack with an empty or a used database: each run
// makes its own center, with made-up people. See README.md.
import { mkdirSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { chromium } from 'playwright'

const web = process.env.WEB_URL ?? 'http://127.0.0.1:8091'
const only = process.env.ONLY // a part of a path, to write only some of the images
const assets = join(import.meta.dirname, '../../src/assets')
const run = Date.now().toString(36)
const password = `mat-khau-gia-${run}`

const browser = await chromium.launch({
  executablePath: process.env.CHROMIUM_PATH,
  // Date and time fields follow the language of the browser, not of the page.
  args: ['--lang=vi'],
  env: { ...process.env, LANGUAGE: 'vi' },
})
const phone = {
  baseURL: web,
  viewport: { width: 390, height: 780 },
  deviceScaleFactor: 2,
  locale: 'vi-VN',
  timezoneId: 'Asia/Ho_Chi_Minh',
}

// Dates as the app writes them: YYYY-MM-DD, in Vietnam.
const today = new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Ho_Chi_Minh' }).format(new Date())
const addDays = (date, days) => new Date(Date.parse(date) + days * 86_400_000).toISOString().slice(0, 10)
const weekday = (date) => ((new Date(date).getUTCDay() + 6) % 7) + 1
const month = today.slice(0, 7)
const lastMonth = addDays(`${month}-01`, -1).slice(0, 7)

/** Someone with their own browser, signed in once they have registered. */
async function person() {
  const context = await browser.newContext(phone)
  const page = await context.newPage()
  const call = async (method, path, data) => {
    const response = await context.request.fetch(path, { method, data })
    if (!response.ok()) throw new Error(`${method} ${path}: ${response.status()} ${await response.text()}`)
    return response.status() === 204 ? undefined : response.json()
  }
  const open = async (path) => {
    await page.goto(path)
    await page.waitForLoadState('networkidle')
  }
  return { context, page, call, open }
}

/** Writes src/assets/<path>.png: `height` of the screen, from the top or from the element `from`. */
async function shot(page, path, { from, height = 780 } = {}) {
  if (only && !path.includes(only)) return
  const file = join(assets, `${path}.png`)
  mkdirSync(dirname(file), { recursive: true })
  await page.evaluate((run) => {
    document.activeElement?.blur()
    // Addresses are new in each run, which the images need not show.
    const texts = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT)
    while (texts.nextNode()) texts.currentNode.data = texts.currentNode.data.replace(`.${run}@`, '@')
  }, run)
  // Tall enough to show everything, so that nothing sticks to the bottom over the content.
  await page.setViewportSize({ width: 390, height: 4000 })
  const top = from ? (await from.first().boundingBox()).y - 12 : 0
  const end = await page.evaluate(() => document.querySelector('main').lastElementChild.getBoundingClientRect().bottom)
  await page.screenshot({
    path: file,
    clip: { x: 0, y: top, width: 390, height: Math.min(height, end + 24 - top) },
    animations: 'disabled',
  })
  await page.setViewportSize(phone.viewport)
  console.log(path)
}

/** Covers the middle of a payment code: one that works must not be on a public page. */
async function spoilCode(page) {
  await page
    .getByRole('img', { name: /^Mã VietQR/ })
    .first()
    .evaluate(async (code) => {
      const canvas = document.createElement('canvas')
      canvas.width = canvas.height = 512
      const draw = canvas.getContext('2d')
      draw.drawImage(code, 0, 0, 512, 512)
      draw.fillStyle = '#fff'
      draw.fillRect(0, 176, 512, 160)
      draw.fillStyle = '#0f766e'
      draw.font = '600 60px sans-serif'
      draw.textAlign = 'center'
      draw.fillText('Mã QR mẫu', 256, 276)
      code.src = canvas.toDataURL()
      await code.decode()
    })
}

const button = (page, name) => page.getByRole('button', { name })
const heading = (page, name) => page.getByRole('heading', { name })

// ---------------------------------------------------------------- Accounts and the center

const owner = await person()
{
  const { page, open } = owner
  await open('/dang-ky')
  await page.getByLabel('Họ và tên').fill('Trần Thu Hà')
  await page.getByLabel('Email').fill('ha@example.com')
  await page.getByLabel('Mật khẩu').fill(password)
  await shot(page, 'bat-dau/tai-khoan/01-tao-tai-khoan')
  await page.getByLabel('Email').fill(`ha.${run}@example.com`)
  await button(page, 'Tạo tài khoản').click()

  await heading(page, 'Bạn dạy theo cách nào?').waitFor()
  await page.getByLabel('Tên trung tâm').fill('Trung tâm Toán Hoa Mai')
  await shot(page, 'bat-dau/tao-noi-day/01-chon-cach-day')
  await button(page, 'Tạo').click()
  await heading(page, 'Trung tâm Toán Hoa Mai').waitFor()
  await shot(page, 'bat-dau/tao-noi-day/02-trang-chinh')
}
const id = owner.page.url().split('/noi-day/')[1]
const home = `/noi-day/${id}`
const api = `/v1/organizations/${id}`

{
  const visitor = await person()
  await visitor.open('/dang-nhap')
  await shot(visitor.page, 'bat-dau/tai-khoan/02-dang-nhap')
  await visitor.open('/quen-mat-khau')
  await visitor.page.getByLabel('Email').fill('ha@example.com')
  await shot(visitor.page, 'bat-dau/tai-khoan/03-quen-mat-khau')
  await visitor.open('/dat-lai-mat-khau')
  await visitor.page.getByLabel('Mật khẩu mới').fill(password)
  await shot(visitor.page, 'bat-dau/tai-khoan/04-mat-khau-moi')
  await visitor.context.close()
}

const teacher = await person()
{
  const { page, open } = owner
  const email = `binh.${run}@example.com`
  await open(`${home}/nhan-vien`)
  await page.getByLabel('Email').fill('binh@example.com')
  await shot(page, 'bat-dau/nhan-vien/01-moi-nhan-vien')
  await page.getByLabel('Email').fill(email)
  await button(page, 'Tạo lời mời').click()
  const link = page.getByLabel('Link lời mời')
  const url = new URL(await link.inputValue())
  // The image shows neither the address of this stack nor a link that works.
  await link.evaluate((input) => (input.value = 'https://…/loi-moi#…'))
  await shot(page, 'bat-dau/nhan-vien/02-gui-link', { height: 455 })

  await teacher.open(url.pathname + url.hash)
  await teacher.page.getByLabel('Họ và tên').fill('Nguyễn Văn Bình')
  await teacher.page.getByLabel('Đặt mật khẩu').fill(password)
  await shot(teacher.page, 'bat-dau/nhan-vien/03-nhan-loi-moi')
  await button(teacher.page, 'Tạo tài khoản và tham gia').click()
  await heading(teacher.page, 'Chào Nguyễn Văn Bình').waitFor()
}

const receptionist = await person()
{
  const email = `dao.${run}@example.com`
  const { link } = await owner.call('POST', `${api}/invitations`, { email, role: 'RECEPTIONIST' })
  await receptionist.call('POST', '/v1/invitations/accept', {
    token: new URL(link).hash.slice(1),
    display_name: 'Phan Thị Đào',
    password,
  })
}

// ---------------------------------------------------------------- Students

const form = await owner.call('GET', `${api}/consent-form`)
const people = [
  ['Nguyễn Minh An', '2015-09-30', 'Trần Thị Hoa', 'MOTHER', 'GRANTED'],
  ['Lê Hoàng Bách', '2015-02-14', 'Lê Văn Cường', 'FATHER', 'GRANTED'],
  ['Phạm Thảo Chi', '2015-06-21', 'Ngô Thị Dung', 'MOTHER', 'GRANTED'],
  ['Hoàng Tuấn Dũng', '2015-12-05', 'Hoàng Thị Em', 'MOTHER', null],
  ['Trịnh Khánh Linh', '2014-08-19', 'Trịnh Văn Phú', 'FATHER', 'GRANTED'],
  ['Đặng Quang Minh', '2014-04-02', 'Đặng Thị Quyên', 'MOTHER', 'GRANTED'],
]
const students = {}
for (const [index, [full_name, birth_date, parent, relation, decision]] of people.entries()) {
  const student = await owner.call('POST', `${api}/students`, {
    full_name,
    birth_date,
    guardian: { full_name: parent, relation, phone: `090000000${index + 1}`, email: '' },
  })
  students[full_name] = student.id
  if (!decision) continue
  await owner.call('POST', `${api}/students/${student.id}/consents`, {
    guardian_id: student.guardians[0].id,
    decision,
    method: 'MESSAGE',
    decided_on: today,
    evidence_note: 'Zalo của trung tâm',
    form_version: form.version,
  })
}
{
  const { page, open } = owner
  await open(`${home}/hoc-sinh`)
  await shot(page, 'hoc-sinh/them-hoc-sinh/01-danh-sach', { height: 700 })
  await open(`${home}/hoc-sinh/them`)
  await page.getByLabel('Họ và tên học sinh').fill('Vũ Gia Hân')
  await page.getByLabel('Tên phụ huynh').fill('Vũ Quốc Tuấn')
  await page.getByLabel('Quan hệ với học sinh').selectOption('FATHER')
  await page.getByLabel('Số điện thoại').fill('0900000011')
  await shot(page, 'hoc-sinh/them-hoc-sinh/02-them-hoc-sinh', { height: 1100 })

  await open(`${home}/hoc-sinh/nhap-excel`)
  await shot(page, 'hoc-sinh/nhap-excel/01-chon-file')
  await page.locator('input[type=file]').setInputFiles(join(import.meta.dirname, 'hoc-sinh.xlsx'))
  await heading(page, 'Xem trước').waitFor()
  await shot(page, 'hoc-sinh/nhap-excel/02-xem-truoc', { height: 1010 })

  await open(`${home}/hoc-sinh/${students['Hoàng Tuấn Dũng']}`)
  await shot(page, 'hoc-sinh/ho-so/01-ho-so', { height: 1050 })
  await button(page, 'Ghi câu trả lời của phụ huynh').click()
  await heading(page, 'Mẫu xin đồng ý').waitFor()
  await shot(page, 'hoc-sinh/dong-y-phu-huynh/01-mau-xin-dong-y', { height: 375 })
  await page.getByLabel('Đồng ý', { exact: true }).check()
  await page.getByLabel('Trả lời qua').selectOption('MESSAGE')
  await page.getByLabel('Bằng chứng ở đâu').fill('Tin nhắn Zalo của cô Hà')
  await shot(page, 'hoc-sinh/dong-y-phu-huynh/02-ghi-cau-tra-loi', { from: heading(page, 'Ghi lại câu trả lời') })

  await open(`${home}/hoc-sinh/${students['Hoàng Tuấn Dũng']}`)
  await button(page, 'Ngừng học').click()
  await shot(page, 'hoc-sinh/ho-so/02-ngung-hoc', { height: 520 })
}

// ---------------------------------------------------------------- Classes and lessons

const { teachers } = await owner.call('GET', `${api}/class-options`)
const binh = teachers.find((one) => one.display_name === 'Nguyễn Văn Bình').membership_id
const from = `${lastMonth}-01`
// The first class has a lesson today, which has begun or not; the second one yesterday.
const packageStart = addDays(today, -34) // ten lessons ago, which leaves 2 of a package of 12
const newClass = (name, course, needs_approval, days, start_time, starts = from) =>
  owner.call('POST', `${api}/classes`, {
    name,
    subject: 'Toán',
    course,
    needs_approval,
    teachers: [{ membership_id: binh, role: 'MAIN' }],
    schedule: {
      from: starts,
      to: '',
      slots: days.map((day) => ({ weekday: weekday(addDays(today, day)), start_time, duration_minutes: 90 })),
    },
  })
const toan6a = await newClass('Toán 6A', 'Toán 6', false, [0, 3], '18:00')
const toan6b = await newClass('Toán 6B', 'Toán 6', true, [-1, 2], '18:00', packageStart)
const luyen = await newClass('Luyện thi 10', 'Luyện thi vào 10', false, [1, 4], '19:30', addDays(today, -28))

{
  const { page, open } = owner
  await open(`${home}/lop/them`)
  await page.getByLabel('Tên lớp').fill('Toán 6A')
  await page.getByLabel('Môn').fill('Toán')
  await page.getByLabel('Khóa (không bắt buộc)').fill('Toán 6')
  await page.getByLabel('Người thứ 1', { exact: true }).selectOption({ label: 'Nguyễn Văn Bình' })
  await shot(page, 'lop/tao-lop/01-tao-lop', { height: 785 })
  await shot(page, 'lop/tao-lop/02-lich-hang-tuan', { from: heading(page, 'Lịch hằng tuần'), height: 860 })

  await open(`${home}/lop/nhap-excel`)
  await shot(page, 'lop/nhap-excel/01-chon-file')
  // Its dates must be within a year of today.
  await page.locator('input[type=file]').setInputFiles(join(import.meta.dirname, 'lop.xlsx'))
  await heading(page, 'Xem trước').waitFor()
  await shot(page, 'lop/nhap-excel/02-xem-truoc', { height: 1400 })

  await open(`${home}/lop/${toan6a.id}/ghi-danh`)
  for (const name of ['Nguyễn Minh An', 'Lê Hoàng Bách']) await page.getByLabel(name).check()
  await shot(page, 'lop/ghi-danh/01-chon-hoc-sinh', { height: 900 })
}

// ---------------------------------------------------------------- Ways to charge, then enrollments

const policy = (name, method, terms) => owner.call('POST', `${api}/tuition-policies`, { name, method, terms })
const monthly = await policy('Toán 6, theo tháng', 'MONTHLY', {
  amount: 800_000,
  monthly_due: 'START',
  excused_absence_reduces: true,
})
const byPackage = await policy('Gói 12 buổi', 'PACKAGE', { amount: 150_000, package_sessions: 12 })
const byCourse = await policy('Luyện thi 24 buổi', 'COURSE', {
  amount: 3_000_000,
  course_sessions: 24,
  on_leaving: 'RESERVE',
  installments: [
    { amount: 1_500_000, due_on: addDays(today, -21) },
    { amount: 1_500_000, due_on: addDays(today, 21) },
  ],
})
const charge = (of, chosen) =>
  owner.call('PUT', `${api}/classes/${of.id}/tuition`, { policy_id: chosen.id, period_day: 1 })
await charge(toan6a, monthly)
await charge(toan6b, byPackage)
await charge(luyen, byCourse)

const enroll = (of, names, starts_on) =>
  owner.call('POST', `${api}/classes/${of.id}/enrollments`, {
    student_ids: names.map((name) => students[name]),
    starts_on,
  })
await enroll(toan6a, ['Nguyễn Minh An', 'Lê Hoàng Bách', 'Phạm Thảo Chi', 'Hoàng Tuấn Dũng'], from)
await enroll(luyen, ['Trịnh Khánh Linh', 'Đặng Quang Minh'], addDays(today, -28))
const waiting = await enroll(toan6b, ['Lê Hoàng Bách'], packageStart)
{
  const { page, open } = owner
  await open(`${home}/lop/${toan6b.id}`)
  await shot(page, 'lop/ghi-danh/02-duyet', { from: heading(page, /^Học sinh \(/), height: 420 })
}
await owner.call('POST', `${api}/classes/${toan6b.id}/enrollments/${waiting.enrollments[0].id}/changes`, {
  action: 'APPROVE',
})

// ---------------------------------------------------------------- Attendance

const lessons = []
// The API gives at most 42 days at a time.
for (let start = from < packageStart ? from : packageStart; start <= addDays(today, 7); start = addDays(start, 42)) {
  lessons.push(...(await owner.call('GET', `${api}/sessions?from=${start}&to=${addDays(start, 41)}`)).sessions)
}
const lessonsOf = (of) => lessons.filter((one) => one.class_id === of.id)
/** Marks everyone as in `except`, or present. */
async function markLesson(lesson, except = {}) {
  const path = `${api}/sessions/${lesson.id}/attendance`
  const sheet = await owner.call('GET', path)
  const marks = sheet.students
    .filter((student) => student.markable)
    .map(({ student_id, version, full_name }) => ({ student_id, version, status: except[full_name] ?? 'PRESENT' }))
  if (marks.length > 0) await owner.call('POST', path, { marks })
}
const past = (of) => lessonsOf(of).filter((one) => one.date < today)
const missed = past(toan6a).at(-1)
// Left unmarked, so that closing the month always has something to warn about, whatever the time of day.
const forgotten = past(toan6a)
  .filter((one) => one.date >= `${month}-01`)
  .at(-4)
for (const lesson of past(toan6a).filter((one) => one !== forgotten))
  await markLesson(lesson, lesson === missed ? { 'Phạm Thảo Chi': 'EXCUSED' } : {})
for (const lesson of past(toan6b).slice(-10)) await markLesson(lesson)
for (const lesson of past(luyen)) await markLesson(lesson)
{
  const { page, open } = teacher
  const now = lessonsOf(toan6a).find((one) => one.date === today)
  await open(`${home}/lich`)
  await shot(page, 'lop/lich-hoc/01-lich-tuan', { height: 900 })
  await open(`${home}/lich/${now.id}/diem-danh`)
  await button(page, 'Tất cả có mặt').click()
  await page.getByRole('group', { name: 'Lê Hoàng Bách' }).getByRole('button', { name: 'Đi muộn' }).click()
  await page.getByRole('group', { name: 'Phạm Thảo Chi' }).getByRole('button', { name: 'Vắng' }).click()
  await shot(page, 'diem-danh/diem-danh/01-diem-danh', { height: 1000 })
  // Starlight cuts the picture of the home page to a square.
  await shot(page, 'trang-chu/diem-danh', { height: 390 })

  await open(`${home}/lich/${missed.id}/diem-danh`)
  await page.getByRole('group', { name: 'Nguyễn Minh An' }).getByRole('button', { name: 'Đi muộn' }).click()
  await page.getByLabel('Lý do sửa').fill('Bấm nhầm')
  await shot(page, 'diem-danh/diem-danh/02-ly-do-sua', {
    from: page.getByLabel('Lý do sửa').locator('..'),
    height: 180,
  })
  // Taken back, or the page asks before leaving.
  await page.getByRole('group', { name: 'Nguyễn Minh An' }).getByRole('button', { name: 'Có mặt' }).click()
  await button(page, /^Xếp học bù/).waitFor()
  await shot(page, 'diem-danh/hoc-bu/01-xep-hoc-bu', { from: page.getByText('Phạm Thảo Chi'), height: 190 })
  await button(page, /^Xếp học bù/).click()
  await page.getByText('Toán 6B').first().waitFor()
  await shot(page, 'diem-danh/hoc-bu/02-chon-buoi', { height: 640 })
}

{
  const { page, open } = owner
  const next = lessonsOf(toan6a).find((one) => one.date > today)
  await open(`${home}/lich?tuan=${addDays(next.date, 1 - weekday(next.date))}&lop=${toan6a.id}`)
  await button(page, /^Dời hoặc hủy/)
    .last()
    .click()
  await shot(page, 'lop/lich-hoc/02-doi-hoac-huy', { height: 860 })

  await open(`${home}/lop/${toan6a.id}`)
  await shot(page, 'lop/tao-lop/03-trang-lop', { height: 860 })
  await button(page, 'Đổi lịch').click()
  await shot(page, 'lop/lich-hoc/03-doi-lich', { height: 1300 })
  await open(`${home}/lop/${toan6a.id}`)
  await button(page, 'Thay đổi: Phạm Thảo Chi').click()
  await shot(page, 'lop/chuyen-lop-tam-nghi/01-thay-doi', { height: 640 })
  await open(`${home}/lop/${toan6a.id}`)
  await button(page, 'Kết thúc lớp').click()
  await shot(page, 'lop/ket-thuc-lop/01-ket-thuc-lop')
}

// ---------------------------------------------------------------- Tuition

{
  const { page, open } = owner
  await open(`${home}/hoc-phi/cach-tinh`)
  await shot(page, 'hoc-phi/cach-tinh/01-danh-sach', { height: 900 })
  await button(page, 'Thêm cách tính').click()
  await page.getByLabel('Tên').fill('Toán 6, theo tháng')
  await page.getByLabel('Học phí một tháng').fill('800000')
  await shot(page, 'hoc-phi/cach-tinh/02-theo-thang', { height: 700 })

  await open(`${home}/lop/${toan6a.id}/hoc-phi`)
  await shot(page, 'hoc-phi/hoc-phi-cua-lop/01-cach-tinh-cua-lop', { height: 640 })
  await button(page, /^Giảm giá hoặc tính riêng: Lê Hoàng Bách/).click()
  await page.getByLabel('Giảm giá', { exact: true }).selectOption('percent')
  await page.getByLabel('Giảm bao nhiêu phần trăm').fill('10')
  await page.getByLabel('Lý do giảm').fill('Học hai lớp')
  await shot(page, 'hoc-phi/hoc-phi-cua-lop/02-giam-gia', { height: 900 })
  await button(page, 'Lưu').click()
  await heading(page, 'Học phí Toán 6A').waitFor()

  await open(`${home}/hoc-phi/thang/${month}`)
  await shot(page, 'hoc-phi/chot-thang/01-xem-truoc', { height: 1400 })
  await button(page, /^Phát hành/).click()
  await page.getByText('Đã phát hành.').waitFor()
}
// Changed after the month was issued: Chi's excused absence is now An's too.
{
  const inMonth = past(toan6a).filter((one) => one.date >= `${month}-01`)[0]
  if (inMonth) {
    const path = `${api}/sessions/${inMonth.id}/attendance`
    const an = (await owner.call('GET', path)).students.find((one) => one.full_name === 'Nguyễn Minh An')
    await owner.call('POST', path, {
      marks: [{ student_id: an.student_id, version: an.version, status: 'EXCUSED' }],
      reason: 'Phụ huynh báo trước',
    })
  } else console.warn('Đầu tháng chưa có buổi nào, nên thiếu ảnh học phí bị lệch')
  const linh = (await owner.call('GET', `${api}/classes/${luyen.id}`)).enrollments.find(
    (one) => one.full_name === 'Trịnh Khánh Linh',
  )
  await owner.call('POST', `${api}/classes/${luyen.id}/enrollments/${linh.id}/changes`, {
    action: 'WITHDRAW',
    on: addDays(today, -1),
  })

  const { page, open } = owner
  await open(`${home}/hoc-phi`)
  await page.getByLabel(/Thu 12 buổi/).check()
  await shot(page, 'hoc-phi/goi-buoi-va-khoa/01-can-thu', { height: 690 })
  await open(`${home}/lop/${toan6b.id}/hoc-phi`)
  await button(page, 'Nhập gói mang sang').click()
  await page
    .getByLabel(/^Số buổi .* còn lại$/)
    .first()
    .fill('5')
  await shot(page, 'hoc-phi/goi-buoi-va-khoa/02-mang-sang', { height: 690 })
  await open(`${home}/hoc-phi`)
  await shot(page, 'hoc-phi/nghi-giua-chung/01-con-buoi-chua-hoc', {
    from: heading(page, /^Còn buổi chưa học/),
    height: 425,
  })
  if (inMonth)
    await shot(page, 'hoc-phi/chot-thang/02-bi-lech', { from: heading(page, /^Học phí bị lệch/), height: 420 })

  await open(`${home}/hoc-phi/cong-no`)
  await shot(page, 'hoc-phi/cong-no/01-cong-no', { height: 750 })
  await open(`${home}/goi-dich-vu`)
  await shot(page, 'bat-dau/goi-dich-vu/01-goi-dich-vu', { height: 1100 })
  await open(`${home}/hoc-sinh/${students['Lê Hoàng Bách']}/hoc-phi`)
  await shot(page, 'hoc-phi/cong-no/02-hoc-phi-cua-em', { height: 970 })
  await button(page, /^Điều chỉnh Học phí tháng/).click()
  await page.getByLabel('Số tiền').fill('50000')
  await page.getByLabel('Lý do').fill('Bớt cho em học hai lớp')
  await shot(page, 'hoc-phi/cong-no/03-dieu-chinh', { height: 640 })
}

// ---------------------------------------------------------------- Money coming in

{
  const { page, open } = owner
  await open(`${home}/cai-dat/tai-khoan`)
  await button(page, 'Thêm tài khoản').click()
  await page.getByLabel('Ngân hàng').selectOption({ label: 'Vietcombank' })
  await page.getByLabel('Số tài khoản').fill('0000000000')
  await page.getByLabel('Tên chủ tài khoản').fill('TRAN THU HA')
  await shot(page, 'hoc-phi/tai-khoan-nhan-tien/01-them-tai-khoan')
  await button(page, 'Lưu').click()
  await button(page, 'Đổi tài khoản').waitFor()

  // What the receptionist wrote down, waiting for the owner.
  const { statements } = await owner.call('GET', `${api}/open-statements`)
  const paid = statements.find((one) => one.full_name === 'Phạm Thảo Chi')
  await receptionist.call('POST', `${api}/payments`, {
    confirmed: false,
    method: 'CASH',
    received_on: today,
    payments: [{ student_id: paid.student_id, statement_id: paid.id, amount: paid.owed, revision: paid.revision }],
  })
  await open(`${home}/thu-tien`)
  await shot(page, 'hoc-phi/ghi-tien/01-cho-xac-nhan', { height: 480 })
  await shot(page, 'hoc-phi/nhac-phi/01-con-phai-thu', { from: heading(page, /^Còn phải thu/), height: 760 })
  for (const name of ['Nguyễn Minh An', 'Đặng Quang Minh']) await page.getByLabel(`${name}: Đã nhận đủ`).first().check()
  await button(page, /^Xác nhận 2 phiếu/).click()
  await shot(page, 'hoc-phi/ghi-tien/02-nhan-nhieu-phieu')

  const minh = statements.find((one) => one.full_name === 'Nguyễn Minh An')
  await open(`${home}/thu-tien/${minh.id}`)
  await spoilCode(page)
  await shot(page, 'hoc-phi/nhac-phi/02-tin-nhac', { height: 1050 })

  await open(`${home}/hoc-sinh/${students['Lê Hoàng Bách']}/thu-tien`)
  await button(page, 'Ghi tiền đã nhận').click()
  await shot(page, 'hoc-phi/ghi-tien/03-ghi-tien', { height: 695 })
}

// ---------------------------------------------------------------- A parent

const parent = await person()
{
  const { page, open } = owner
  await open(`${home}/hoc-sinh/${students['Nguyễn Minh An']}`)
  await button(page, 'Mời xem bằng tài khoản').click()
  const link = page.getByLabel('Link mời phụ huynh')
  const url = new URL(await link.inputValue())
  await link.evaluate((input) => (input.value = 'https://…/loi-moi-phu-huynh#…'))
  await shot(page, 'hoc-sinh/moi-phu-huynh/01-gui-link', { from: heading(page, 'Liên hệ'), height: 648 })

  await parent.open(url.pathname + url.hash)
  await shot(parent.page, 'phu-huynh/nhan-link/01-mo-link')
  await parent.page.getByRole('link', { name: 'Tạo tài khoản' }).click()
  await parent.page.getByLabel('Họ và tên').fill('Trần Thị Hoa')
  await parent.page.getByLabel('Email').fill(`hoa.${run}@example.com`)
  await parent.page.getByLabel('Mật khẩu').fill(password)
  await button(parent.page, 'Tạo tài khoản').click()
  await parent.page.getByLabel('Số điện thoại hoặc email của bạn').fill('0900000001')
  await shot(parent.page, 'phu-huynh/nhan-link/02-nhap-so-dien-thoai')
  await button(parent.page, 'Nhận quyền xem').click()
  await heading(parent.page, 'Con của bạn').waitFor()
}
{
  const { page, open } = parent
  await shot(page, 'phu-huynh/nhan-link/03-con-cua-ban')
  await page.getByRole('link', { name: /Nguyễn Minh An/ }).click()
  await page.getByRole('link', { name: 'Lịch học' }).waitFor()
  // Last week, which shows what attendance looks like.
  await open(`${new URL(page.url()).pathname}?tuan=${addDays(today, -7)}`)
  await shot(page, 'phu-huynh/xem-lich-va-hoc-phi/01-lich-hoc', { height: 800 })
  await page.getByRole('link', { name: 'Học phí' }).click()
  await page.getByRole('img', { name: /^Mã VietQR/ }).waitFor()
  await spoilCode(page)
  await shot(page, 'phu-huynh/xem-lich-va-hoc-phi/02-hoc-phi', { height: 900 })
}

// ------------------------------------------------- A make-up that is dropped

// Last, because the notice then shows on the main page and in the calendar.
{
  const { page, open, call } = owner
  const extra = lessonsOf(toan6b).find((one) => one.date > today)
  await call('PUT', `${api}/sessions/${missed.id}/attendance/${students['Phạm Thảo Chi']}/makeup`, {
    session_id: extra.id,
    replaces: null,
  })
  await call('POST', `${api}/sessions/${extra.id}/cancel`, { reason: 'Mất điện' })
  await open(home)
  await page.getByRole('link', { name: 'Xem các em bị bỏ lượt bù' }).waitFor()
  await shot(page, 'diem-danh/hoc-bu/03-thong-bao', { height: 560 })
  await page.getByRole('link', { name: 'Xem các em bị bỏ lượt bù' }).click()
  await page
    .getByRole('link', { name: /^Xếp học bù/ })
    .first()
    .waitFor()
  await shot(page, 'diem-danh/hoc-bu/04-con-no-buoi-bu', { height: 900 })
}

await browser.close()
