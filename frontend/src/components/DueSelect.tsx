import { useState } from 'react'
import { addDays, formatDate, todayIn } from '../lib/dates'
import { CalendarIcon } from './icons'
import { Select, type SelectOption } from './Select'

const PICK = 'pick'

type DueSelectProps = {
  value: string | null
  onChange: (value: string | null) => void
  timezone: string
}

export function DueSelect({ value, onChange, timezone }: DueSelectProps) {
  const [picking, setPicking] = useState(false)
  const today = todayIn(timezone)
  const icon = <CalendarIcon size={14} className="text-fg-subtle" />
  const options: SelectOption<string>[] = [
    { value: '', label: 'Без срока', icon },
    { value: today, label: 'Сегодня', icon },
    { value: addDays(today, 1), label: 'Завтра', icon },
    { value: addDays(today, 7), label: 'Через неделю', icon },
  ]
  if (value && !options.some((o) => o.value === value)) {
    options.push({ value, label: formatDate(value, timezone), icon })
  }
  options.push({ value: PICK, label: 'Выбрать дату…', icon })

  if (picking) {
    return (
      <input
        type="date"
        aria-label="Срок"
        autoFocus
        className="input-frame h-chip px-2 tabular-nums"
        value={value ?? ''}
        onChange={(event) => onChange(event.target.value || null)}
        onBlur={() => setPicking(false)}
      />
    )
  }

  return (
    <Select
      variant="chip"
      label="Срок"
      value={value ?? ''}
      options={options}
      onChange={(next) => (next === PICK ? setPicking(true) : onChange(next || null))}
    />
  )
}
