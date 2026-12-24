// The sample fee calculation of the hero. It must give what backend/internal/finance/formula.go gives
// for a monthly class whose centre takes one session off for each excused absence.

/** x: present, K: absent without notice, P: excused, null: the student had not joined yet. */
export type Mark = 'x' | 'K' | 'P' | null

export const marks = {
  x: 'có mặt',
  K: 'vắng không phép',
  P: 'vắng có phép',
}

const cycle = { x: 'P', P: 'K', K: 'x' } as const

export const nextMark = (mark: keyof typeof marks) => cycle[mark]

export function monthlyFee(price: number, row: Mark[]) {
  const total = row.length
  const billed = row.filter((mark) => mark === 'x' || mark === 'K').length
  const amount = billed === total ? price : Math.floor((price * billed) / total / 1000 + 0.5) * 1000
  return { amount, billed, total }
}

export const money = (amount: number) => `${amount.toString().replace(/\B(?=(\d{3})+$)/g, '.')}đ`

export function explain(price: number, row: Mark[]) {
  const { billed, total } = monthlyFee(price, row)
  const excused = row.filter((mark) => mark === 'P').length
  const joined = row.filter((mark) => mark === null).length
  const notes = [
    joined > 0 && `vào lớp sau ${joined} buổi`,
    excused > 0 && `trừ ${excused} buổi có phép`,
    row.includes('K') && 'vắng không phép không giảm',
  ].filter(Boolean)
  return [`${money(price)} × ${billed}/${total} buổi`, ...notes].join(', ')
}
