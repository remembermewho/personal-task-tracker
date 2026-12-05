import { useEffect, useRef, useState, type KeyboardEvent } from 'react'
import { addMonths } from '../lib/datetime'
import { addDays } from '../lib/dates'
import { Button, IconButton } from './Button'
import { ChevronIcon } from './icons'

const WEEKDAYS = ['пн', 'вт', 'ср', 'чт', 'пт', 'сб', 'вс']
const monthName = new Intl.DateTimeFormat('ru-RU', { month: 'long', timeZone: 'UTC' })
const dayName = new Intl.DateTimeFormat('ru-RU', { day: 'numeric', month: 'long', year: 'numeric', timeZone: 'UTC' })

const utc = (ymd: string) => {
  const [y, m, d] = ymd.split('-').map(Number)
  return new Date(Date.UTC(y, m - 1, d))
}

type CalendarProps = {
  value: string | null
  today: string
  min?: string
  clearable: boolean
  onSelect: (value: string | null) => void
}

export function Calendar({ value, today, min, clearable, onSelect }: CalendarProps) {
  const start = value ?? (min && today < min ? min : today)
  const [focused, setFocused] = useState(start)
  const gridRef = useRef<HTMLDivElement>(null)
  const moveFocus = useRef(true)

  useEffect(() => {
    if (!moveFocus.current) return
    moveFocus.current = false
    gridRef.current?.querySelector<HTMLElement>('[tabindex="0"]')?.focus()
  }, [focused])

  const month = focused.slice(0, 7)
  const first = `${month}-01`
  const offset = (utc(first).getUTCDay() + 6) % 7
  const length = utc(addMonths(first, 1)).getTime() - utc(first).getTime()
  const days = Array.from({ length: Math.round(length / 86400000) }, (_, i) => addDays(first, i))
  const clamp = (ymd: string) => (min && ymd < min ? min : ymd)
  const title = monthName.format(utc(first))

  const go = (next: string, focus: boolean) => {
    moveFocus.current = focus
    setFocused(clamp(next))
  }

  const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    const steps: Record<string, () => string> = {
      ArrowLeft: () => addDays(focused, -1),
      ArrowRight: () => addDays(focused, 1),
      ArrowUp: () => addDays(focused, -7),
      ArrowDown: () => addDays(focused, 7),
      Home: () => addDays(focused, -((utc(focused).getUTCDay() + 6) % 7)),
      End: () => addDays(focused, 6 - ((utc(focused).getUTCDay() + 6) % 7)),
      PageUp: () => addMonths(focused, -1),
      PageDown: () => addMonths(focused, 1),
    }
    const step = steps[event.key]
    if (!step) return
    event.preventDefault()
    event.stopPropagation()
    go(step(), true)
  }

  return (
    <div className="w-[17rem] p-2 max-md:w-full">
      <div className="mb-1 flex items-center justify-between">
        <IconButton label="Предыдущий месяц" disabled={!!min && first <= min} onClick={() => go(addMonths(focused, -1), false)}>
          <ChevronIcon className="rotate-180" />
        </IconButton>
        <span aria-live="polite" className="text-body font-medium">
          {title} {first.slice(0, 4)}
        </span>
        <IconButton label="Следующий месяц" onClick={() => go(addMonths(focused, 1), false)}>
          <ChevronIcon />
        </IconButton>
      </div>
      <div className="grid grid-cols-7 text-center text-group text-fg-muted">
        {WEEKDAYS.map((day) => (
          <span key={day} className="py-1.5">
            {day}
          </span>
        ))}
      </div>
      <div ref={gridRef} role="group" aria-label={`${title} ${first.slice(0, 4)}`} className="grid grid-cols-7 gap-y-0.5" onKeyDown={onKeyDown}>
        {Array.from({ length: offset }, (_, i) => (
          <span key={`gap-${i}`} />
        ))}
        {days.map((day) => {
          const selected = day === value
          const disabled = !!min && day < min
          return (
            <button
              key={day}
              type="button"
              tabIndex={day === focused ? 0 : -1}
              disabled={disabled}
              aria-label={dayName.format(utc(day))}
              aria-pressed={selected}
              aria-current={day === today ? 'date' : undefined}
              onFocus={() => setFocused(day)}
              onClick={() => onSelect(day)}
              className={`mx-auto flex h-8 w-8 items-center justify-center rounded-md text-body tabular-nums transition-colors max-md:h-10 max-md:w-10 disabled:cursor-not-allowed disabled:opacity-30 ${
                selected ? 'bg-accent font-medium text-on-accent' : 'not-disabled:hover:bg-surface-hover'
              } ${day === today && !selected ? 'border border-fg-muted' : ''}`}
            >
              {Number(day.slice(8))}
            </button>
          )
        })}
      </div>
      <div className="mt-2 flex justify-between border-t border-line pt-2">
        <Button size="sm" variant="ghost" disabled={!!min && today < min} onClick={() => onSelect(today)}>
          Сегодня
        </Button>
        {clearable && (
          <Button size="sm" variant="ghost" onClick={() => onSelect(null)}>
            Очистить
          </Button>
        )}
      </div>
    </div>
  )
}
