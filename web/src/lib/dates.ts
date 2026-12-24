// Dates are strings such as 2027-01-05, in Vietnam. They are computed in UTC,
// so that the time zone of the phone never shifts them.
const parse = (date: string) => new Date(`${date}T00:00:00Z`)

export function addDays(date: string, days: number) {
  const moved = parse(date)
  moved.setUTCDate(moved.getUTCDate() + days)
  return moved.toISOString().slice(0, 10)
}

/** 1 is Monday, 7 is Sunday. */
export const weekdayOf = (date: string) => ((parse(date).getUTCDay() + 6) % 7) + 1

export const mondayOf = (date: string) => addDays(date, 1 - weekdayOf(date))

export const isDate = (text: string) => /^\d{4}-\d{2}-\d{2}$/.test(text) && !Number.isNaN(parse(text).getTime())

export const weekdayNames = ['Thứ Hai', 'Thứ Ba', 'Thứ Tư', 'Thứ Năm', 'Thứ Sáu', 'Thứ Bảy', 'Chủ nhật']

/** 18:30 and 90 minutes become 18:30–20:00. */
export function showTime(start: string, minutes: number) {
  const [hour, minute] = start.split(':').map(Number)
  const end = hour * 60 + minute + minutes
  const two = (value: number) => String(value).padStart(2, '0')
  return `${start}–${two(Math.floor(end / 60) % 24)}:${two(end % 60)}`
}

/** A moment as its date and time in Vietnam. */
export const moment = new Intl.DateTimeFormat('vi-VN', {
  dateStyle: 'short',
  timeStyle: 'short',
  timeZone: 'Asia/Ho_Chi_Minh',
})
