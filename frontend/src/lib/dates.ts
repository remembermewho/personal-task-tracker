const MONTHS_SHORT = ['янв', 'фев', 'мар', 'апр', 'мая', 'июн', 'июл', 'авг', 'сен', 'окт', 'ноя', 'дек']

const partsCache = new Map<string, Intl.DateTimeFormat>()

function formatter(timeZone: string) {
  let f = partsCache.get(timeZone)
  if (!f) {
    f = new Intl.DateTimeFormat('en-GB', {
      timeZone,
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
      hourCycle: 'h23',
    })
    partsCache.set(timeZone, f)
  }
  return f
}

export function zonedParts(date: Date, timeZone: string) {
  const parts = Object.fromEntries(formatter(timeZone).formatToParts(date).map((p) => [p.type, p.value]))
  return {
    date: `${parts.year}-${parts.month}-${parts.day}`,
    time: `${parts.hour}:${parts.minute}`,
  }
}

export function todayIn(timeZone: string): string {
  return zonedParts(new Date(), timeZone).date
}

export function addDays(ymd: string, days: number): string {
  const [y, m, d] = ymd.split('-').map(Number)
  const date = new Date(Date.UTC(y, m - 1, d + days))
  return date.toISOString().slice(0, 10)
}

export function formatDate(ymd: string, timeZone: string): string {
  const [y, m, d] = ymd.split('-').map(Number)
  const currentYear = Number(todayIn(timeZone).slice(0, 4))
  const base = `${d} ${MONTHS_SHORT[m - 1]}`
  return y === currentYear ? base : `${base} ${y}`
}

export function formatRelativeDate(ymd: string, timeZone: string): string {
  const today = todayIn(timeZone)
  if (ymd === today) return 'Сегодня'
  if (ymd === addDays(today, 1)) return 'Завтра'
  if (ymd === addDays(today, -1)) return 'Вчера'
  return formatDate(ymd, timeZone)
}

export function formatDateTime(iso: string, timeZone: string): string {
  const { date, time } = zonedParts(new Date(iso), timeZone)
  return `${formatRelativeDate(date, timeZone)}, ${time}`
}

export function formatTime(iso: string, timeZone: string): string {
  return zonedParts(new Date(iso), timeZone).time
}

export function isOverdue(ymd: string | null, timeZone: string): boolean {
  return ymd !== null && ymd < todayIn(timeZone)
}

export function pluralize(n: number, one: string, few: string, many: string): string {
  const mod10 = n % 10
  const mod100 = n % 100
  if (mod10 === 1 && mod100 !== 11) return one
  if (mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14)) return few
  return many
}
