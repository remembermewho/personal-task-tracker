import { useMemo, useRef, useState } from 'react'
import { ChevronIcon } from './icons'
import { Popover } from './Popover'

const allZones: string[] = (() => {
  try {
    return Intl.supportedValuesOf('timeZone')
  } catch {
    return ['UTC', 'Asia/Bishkek', 'Asia/Almaty', 'Europe/Moscow']
  }
})()

function offsetLabel(zone: string): string {
  try {
    const part = new Intl.DateTimeFormat('en-US', { timeZone: zone, timeZoneName: 'shortOffset' })
      .formatToParts(new Date())
      .find((p) => p.type === 'timeZoneName')
    return part?.value.replace('GMT', 'UTC') ?? ''
  } catch {
    return ''
  }
}

export function TimezoneSelect({ value, onChange }: { value: string; onChange: (zone: string) => void }) {
  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState('')
  const anchorRef = useRef<HTMLButtonElement>(null)

  const zones = useMemo(() => {
    const q = query.trim().toLowerCase()
    const list = q ? allZones.filter((z) => z.toLowerCase().includes(q)) : allZones
    return list.slice(0, 80)
  }, [query])

  const close = () => {
    setOpen(false)
    setQuery('')
  }

  return (
    <>
      <button
        ref={anchorRef}
        type="button"
        aria-label={`Часовой пояс: ${value}`}
        aria-haspopup="dialog"
        aria-expanded={open}
        className="input flex items-center gap-2 text-left"
        onClick={() => (open ? close() : setOpen(true))}
      >
        <span className="min-w-0 flex-1 truncate">{value}</span>
        <span className="shrink-0 text-fg-muted tabular-nums">{offsetLabel(value)}</span>
        <ChevronIcon size={14} className="rotate-90 text-fg-subtle" />
      </button>
      {open && (
        <Popover anchorRef={anchorRef} role="dialog" label="Часовой пояс" matchWidth onClose={close}>
          <input
            className="input mb-1"
            aria-label="Поиск часового пояса"
            placeholder="Поиск: Bishkek, Moscow…"
            value={query}
            onChange={(event) => setQuery(event.target.value)}
          />
          {zones.length === 0 && <p className="px-2 py-1 text-body text-fg-muted">Ничего не найдено</p>}
          <div role="listbox" aria-label="Часовые пояса">
            {zones.map((zone) => (
              <button
                key={zone}
                type="button"
                role="option"
                aria-selected={zone === value}
                className="flex h-nav w-full items-center justify-between gap-3 rounded-md px-2 text-left text-body outline-none hover:bg-surface-hover focus:bg-surface-hover aria-selected:bg-surface-active"
                onClick={() => {
                  onChange(zone)
                  close()
                  anchorRef.current?.focus()
                }}
              >
                <span className="truncate">{zone}</span>
                <span className="shrink-0 text-meta text-fg-muted tabular-nums">{offsetLabel(zone)}</span>
              </button>
            ))}
          </div>
        </Popover>
      )}
    </>
  )
}
