/** Days as the server sees them: in Vietnam, wherever the tests run. */
const inVietnam = new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Ho_Chi_Minh' })

export const today = () => inVietnam.format(new Date())

export function addDays(date: string, days: number) {
  const moved = new Date(`${date}T00:00:00Z`)
  moved.setUTCDate(moved.getUTCDate() + days)
  return moved.toISOString().slice(0, 10)
}

/** The last month is over, so amounts are the same on every day of the year. */
export const lastMonth = () => addDays(`${today().slice(0, 7)}-01`, -1).slice(0, 7)

export const firstOfLastMonth = (later = 0) => addDays(`${lastMonth()}-01`, later)

/** As the app writes it: 05/01/2027. */
export const shown = (date: string) => date.split('-').reverse().join('/')
