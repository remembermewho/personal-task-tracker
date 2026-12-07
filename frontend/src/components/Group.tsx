import { useState, type ReactNode } from 'react'
import { ChevronIcon } from './icons'

function readOpen(storageKey: string) {
  try {
    return localStorage.getItem(storageKey) !== 'closed'
  } catch {
    return true
  }
}

type GroupProps = {
  title: string
  icon: ReactNode
  count: number
  storageKey: string
  children: ReactNode
}

export function Group({ title, icon, count, storageKey, children }: GroupProps) {
  const [open, setOpen] = useState(() => readOpen(storageKey))

  const toggle = () => {
    const next = !open
    setOpen(next)
    try {
      if (next) localStorage.removeItem(storageKey)
      else localStorage.setItem(storageKey, 'closed')
    } catch {
      return
    }
  }

  return (
    <section className="mt-5">
      <h2 className="mb-1">
        <button
          type="button"
          aria-expanded={open}
          className="flex h-8 w-full items-center gap-2 rounded-md bg-group-bar pl-2 pr-2 text-left text-fixed font-semibold text-fg"
          onClick={toggle}
        >
          <ChevronIcon size={14} className={`text-fg-subtle transition-[rotate] ${open ? 'rotate-90' : ''}`} />
          {icon}
          {title}
          <span className="inline-flex h-5 min-w-5 items-center justify-center rounded-sm bg-group-badge px-1.5 text-tiny font-medium text-fg-muted tabular-nums">
            {count}
          </span>
        </button>
      </h2>
      {open && children}
    </section>
  )
}
