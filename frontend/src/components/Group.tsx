import { useState, type ReactNode } from 'react'
import { ChevronIcon } from './icons'

export function Group({ title, icon, count, children }: { title: string; icon: ReactNode; count: number; children: ReactNode }) {
  const [open, setOpen] = useState(true)
  return (
    <section className="mt-4">
      <h2>
        <button
          type="button"
          aria-expanded={open}
          className="group/head flex h-8 w-full items-center gap-2 rounded-md text-group font-medium text-fg-muted"
          onClick={() => setOpen((v) => !v)}
        >
          <span className="flex w-5 shrink-0 justify-center">{icon}</span>
          {title}
          <span className="font-normal tabular-nums">{count}</span>
          <ChevronIcon
            size={14}
            className={`text-fg-subtle transition-[opacity,rotate] ${open ? 'rotate-90 opacity-0 group-hover/head:opacity-100 group-focus-visible/head:opacity-100' : ''}`}
          />
        </button>
      </h2>
      {open && children}
    </section>
  )
}
