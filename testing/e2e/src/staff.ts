import { execFileSync } from 'node:child_process'
import { createHmac } from 'node:crypto'
import { expect, type Page } from '@playwright/test'
import { password, unique } from './api'
import { createAdmin, opsURL } from './settings'

const alphabet = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'

/** What an authenticator app shows (RFC 6238), now or some periods later. */
export function codeOf(secret: string, later = 0) {
  const bits = [...secret].map((char) => alphabet.indexOf(char).toString(2).padStart(5, '0')).join('')
  const key = Buffer.from(bits.match(/.{8}/g)!.map((byte) => parseInt(byte, 2)))
  const counter = Buffer.alloc(8)
  counter.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30_000) + later))
  const sum = createHmac('sha1', key).update(counter).digest()
  const number = sum.readUInt32BE(sum[19] & 15) & 0x7fffffff
  return String(number % 1_000_000).padStart(6, '0')
}

/** Makes an administrator as whoever runs the server does, and sets the account up in the browser. */
export async function administrator(page: Page) {
  if (!createAdmin) throw new Error('E2E_CREATE_ADMIN is not set; `make e2e-test` sets it')
  const email = unique('quantri')
  const [command, ...args] = createAdmin.split(/\s+/)
  const output = execFileSync(command, [...args, email, 'Quản trị'], { encoding: 'utf8', stdio: 'pipe' })
  const link = output.split(/\s+/).find((word) => word.startsWith(`${opsURL}/thiet-lap#`))
  if (!link) throw new Error('no link in the output of E2E_CREATE_ADMIN')

  await page.goto(link)
  await page.getByText('Không quét được?').click()
  const secret = (await page.getByText(/^([A-Z2-7]{4} ?)+$/).innerText()).replaceAll(' ', '')
  await page.getByLabel('Mật khẩu mới').fill(password)
  await page.getByLabel('Mã 6 số').fill(codeOf(secret))
  await page.getByRole('button', { name: 'Hoàn tất' }).click()
  await expect(page.getByRole('heading', { name: 'Trung tâm', level: 1 })).toBeVisible()
  return { email, secret }
}
