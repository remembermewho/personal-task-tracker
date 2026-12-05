import { useState } from 'react'

type Parsed = { value: string } | { error: string }

function maskParts(raw: string, previous: string, sizes: number[], separator: string) {
  if (raw.length < previous.length) {
    const digits = raw.replace(/\D/g, '')
    const parts: string[] = []
    let rest = digits
    for (const size of sizes) {
      if (!rest) break
      parts.push(rest.slice(0, size))
      rest = rest.slice(size)
    }
    return parts.join(separator)
  }

  const parts = ['']
  for (const char of raw) {
    const index = parts.length - 1
    if (/\d/.test(char)) {
      if (parts[index].length < sizes[index]) {
        parts[index] += char
      } else if (parts.length < sizes.length) {
        parts.push(char)
      }
    } else if (parts[index].length > 0 && parts.length < sizes.length) {
      parts[index] = parts[index].padStart(sizes[index], '0')
      parts.push('')
    }
  }
  let text = parts.join(separator)
  const last = parts.length - 1
  if (parts.length < sizes.length && parts[last].length === sizes[last]) {
    text += separator
  }
  return text
}

export const DATE_MASK_LENGTH = 10
export const TIME_MASK_LENGTH = 5

export function maskDate(raw: string, previous: string) {
  return maskParts(raw, previous, [2, 2, 4], '.')
}

export function maskTime(raw: string, previous: string) {
  return maskParts(raw, previous, [2, 2], ':')
}

export function formatDateInput(ymd: string | null) {
  if (!ymd) return ''
  const [y, m, d] = ymd.split('-')
  return `${d}.${m}.${y}`
}

export function parseDateInput(text: string): Parsed {
  const match = /^(\d{2})\.(\d{2})\.(\d{4})$/.exec(text)
  if (!match) return { error: 'Введите дату полностью: ДД.ММ.ГГГГ' }
  const [, d, m, y] = match
  const date = new Date(Date.UTC(Number(y), Number(m) - 1, Number(d)))
  const valid =
    Number(y) >= 1900 && date.getUTCFullYear() === Number(y) && date.getUTCMonth() === Number(m) - 1 && date.getUTCDate() === Number(d)
  return valid ? { value: `${y}-${m}-${d}` } : { error: 'Такой даты нет' }
}

export function parseTimeInput(text: string): Parsed {
  const match = /^(\d{2}):(\d{2})$/.exec(text)
  if (!match) return { error: 'Введите время полностью: ЧЧ:ММ' }
  const [, h, m] = match
  return Number(h) <= 23 && Number(m) <= 59 ? { value: text } : { error: 'Такого времени нет' }
}

export function addMonths(ymd: string, months: number) {
  const [y, m, d] = ymd.split('-').map(Number)
  const lastDay = new Date(Date.UTC(y, m - 1 + months + 1, 0)).getUTCDate()
  const date = new Date(Date.UTC(y, m - 1 + months, Math.min(d, lastDay)))
  return date.toISOString().slice(0, 10)
}

export function useDraft(value: string | null) {
  const [edit, setEdit] = useState<{ text: string; committed: boolean } | null>(null)
  const [seen, setSeen] = useState(value)
  if (seen !== value) {
    setSeen(value)
    if (edit?.committed) setEdit(null)
  }
  return {
    edit,
    type: (text: string) => setEdit({ text, committed: false }),
    commit: (text: string) => setEdit({ text, committed: true }),
    reset: () => setEdit(null),
  }
}
