import { useRef, useState, type ReactNode } from 'react'
import { CheckIcon, ChevronIcon } from './icons'
import { Popover } from './Popover'

export type SelectOption<T> = {
  value: T
  label: string
  chipLabel?: string
  icon?: ReactNode
}

type SelectProps<T> = {
  label: string
  value: T
  options: SelectOption<T>[]
  onChange: (value: T) => void
  variant?: 'chip' | 'field'
}

const triggers = {
  chip: 'h-chip gap-1.5 rounded-md border border-border px-2 text-meta text-fg-muted transition-colors hover:border-border-hover hover:text-fg aria-expanded:border-border-hover aria-expanded:text-fg',
  field: 'input gap-2 text-left',
}

export function Select<T extends string | number>({ label, value, options, onChange, variant = 'field' }: SelectProps<T>) {
  const [open, setOpen] = useState(false)
  const anchorRef = useRef<HTMLButtonElement>(null)
  const selected = options.find((o) => o.value === value)

  return (
    <>
      <button
        ref={anchorRef}
        type="button"
        aria-label={`${label}: ${selected?.label ?? ''}`}
        aria-haspopup="listbox"
        aria-expanded={open}
        className={`inline-flex max-w-full min-w-0 items-center ${triggers[variant]}`}
        onClick={() => setOpen((v) => !v)}
        onKeyDown={(event) => {
          if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
            event.preventDefault()
            setOpen(true)
          }
        }}
      >
        {selected?.icon}
        <span className="min-w-0 flex-1 truncate">{(variant === 'chip' && selected?.chipLabel) || selected?.label}</span>
        {variant === 'field' && <ChevronIcon size={14} className="rotate-90 text-fg-subtle" />}
      </button>
      {open && (
        <Popover anchorRef={anchorRef} role="listbox" label={label} matchWidth={variant === 'field'} onClose={() => setOpen(false)}>
          {options.map((option) => (
            <button
              key={option.value}
              type="button"
              role="option"
              aria-selected={option.value === value}
              className="flex h-nav w-full items-center gap-2 rounded-md px-2 text-left text-body outline-none hover:bg-surface-hover focus:bg-surface-hover"
              onClick={() => {
                setOpen(false)
                anchorRef.current?.focus()
                onChange(option.value)
              }}
            >
              {option.icon}
              <span className="max-w-64 min-w-0 flex-1 truncate">{option.label}</span>
              {option.value === value && <CheckIcon size={14} className="text-fg-muted" />}
            </button>
          ))}
        </Popover>
      )}
    </>
  )
}
