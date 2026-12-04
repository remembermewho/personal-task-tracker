import { useRef, useState, type ReactNode } from 'react'
import { IconButton } from './Button'
import { DotsIcon } from './icons'
import { Popover } from './Popover'

type MenuItem = {
  label: string
  icon: ReactNode
  onSelect: () => void
  danger?: boolean
}

export function Menu({ items, label }: { items: MenuItem[]; label: string }) {
  const [open, setOpen] = useState(false)
  const anchorRef = useRef<HTMLButtonElement>(null)

  return (
    <>
      <IconButton ref={anchorRef} label={label} aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen((v) => !v)}>
        <DotsIcon />
      </IconButton>
      {open && (
        <Popover anchorRef={anchorRef} role="menu" label={label} align="end" onClose={() => setOpen(false)}>
          {items.map((item) => (
            <button
              key={item.label}
              type="button"
              role="menuitem"
              className={`flex h-nav w-full items-center gap-2 rounded-md px-2 text-left text-body whitespace-nowrap outline-none hover:bg-surface-hover focus:bg-surface-hover ${
                item.danger ? 'text-danger-text' : 'text-fg'
              }`}
              onClick={() => {
                setOpen(false)
                anchorRef.current?.focus()
                item.onSelect()
              }}
            >
              <span className={item.danger ? '' : 'text-fg-subtle'}>{item.icon}</span>
              {item.label}
            </button>
          ))}
        </Popover>
      )}
    </>
  )
}
