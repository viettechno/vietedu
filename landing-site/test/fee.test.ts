import assert from 'node:assert/strict'
import { test } from 'node:test'
import { explain, type Mark, money, monthlyFee, nextMark } from '../src/fee.ts'

const row = (text: string) => [...text].map((one) => (one === '-' ? null : one)) as Mark[]

test('monthly fee follows the attendance row', () => {
  const cases: [string, number][] = [
    ['xxxxxxxx', 800_000],
    ['xxKxxxxx', 800_000], // absent without notice takes nothing off
    ['xxxPxxxx', 700_000],
    ['---xxxxx', 500_000], // the example in the guide
    ['---xxxxP', 400_000],
    ['xxxxxxxxP', 711_000], // rounded to 1.000đ, as in the guide's screenshot
    ['PPPPPPPP', 0],
  ]
  for (const [text, amount] of cases) assert.equal(monthlyFee(800_000, row(text)).amount, amount, text)
})

test('explanation names every reason', () => {
  assert.equal(explain(800_000, row('xxxxxxxx')), '800.000đ × 8/8 buổi')
  assert.equal(explain(800_000, row('---xxxxP')), '800.000đ × 4/8 buổi, vào lớp sau 3 buổi, trừ 1 buổi có phép')
})

test('marks cycle and money is grouped', () => {
  assert.equal(nextMark(nextMark(nextMark('x'))), 'x')
  assert.equal(money(2_800_000), '2.800.000đ')
  assert.equal(money(0), '0đ')
})
