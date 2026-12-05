import { useEffect, useLayoutEffect, useRef, type KeyboardEvent, type ReactNode, type RefObject } from 'react'
import { createPortal } from 'react-dom'
import { useEscape } from '../lib/escape'

const GAP = 4
const EDGE = 8
const MAX_HEIGHT = 320

type PopoverProps = {
  anchorRef: RefObject<HTMLElement | null>
  role: 'menu' | 'listbox' | 'dialog'
  label: string
  align?: 'start' | 'end'
  matchWidth?: boolean
  onClose: () => void
  children: ReactNode
}

export function Popover({ anchorRef, role, label, align = 'start', matchWidth = false, onClose, children }: PopoverProps) {
  const panelRef = useRef<HTMLDivElement>(null)

  useEscape(() => {
    onClose()
    anchorRef.current?.focus()
  })

  useLayoutEffect(() => {
    const panel = panelRef.current
    const anchor = anchorRef.current
    if (!panel || !anchor) return

    const place = () => {
      const rect = anchor.getBoundingClientRect()
      if (matchWidth) panel.style.minWidth = `${rect.width}px`
      panel.style.maxHeight = `${MAX_HEIGHT}px`
      const below = window.innerHeight - rect.bottom - GAP - EDGE
      const above = rect.top - GAP - EDGE
      const upward = panel.offsetHeight > below && above > below
      panel.style.maxHeight = `${Math.min(MAX_HEIGHT, upward ? above : below)}px`
      const left = align === 'end' ? rect.right - panel.offsetWidth : rect.left
      panel.style.left = `${Math.max(EDGE, Math.min(left, window.innerWidth - panel.offsetWidth - EDGE))}px`
      panel.style.top = `${upward ? rect.top - GAP - panel.offsetHeight : rect.bottom + GAP}px`
    }

    place()
    const first = panel.querySelector<HTMLElement>('input') ?? panel.querySelector<HTMLElement>('[aria-selected=true]')
    ;(first ?? panel.querySelector<HTMLElement>('[role=menuitem], [role=option]'))?.focus()

    window.addEventListener('resize', place)
    window.addEventListener('scroll', place, true)
    return () => {
      window.removeEventListener('resize', place)
      window.removeEventListener('scroll', place, true)
    }
  }, [anchorRef, align, matchWidth])

  const closeRef = useRef(onClose)
  useEffect(() => {
    closeRef.current = onClose
  }, [onClose])

  useEffect(() => {
    const onPointerDown = (event: PointerEvent) => {
      const target = event.target as Node
      if (!panelRef.current?.contains(target) && !anchorRef.current?.contains(target)) closeRef.current()
    }
    document.addEventListener('pointerdown', onPointerDown)
    return () => document.removeEventListener('pointerdown', onPointerDown)
  }, [anchorRef])

  const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (event.key === 'Tab' && role !== 'dialog') {
      onClose()
      return
    }
    if (event.key !== 'ArrowDown' && event.key !== 'ArrowUp') return
    event.preventDefault()
    const items = [...event.currentTarget.querySelectorAll<HTMLElement>('[role=menuitem], [role=option]')]
    const current = items.indexOf(document.activeElement as HTMLElement)
    const next = event.key === 'ArrowDown' ? current + 1 : current < 0 ? items.length - 1 : current - 1
    items[(next + items.length) % items.length]?.focus()
  }

  return createPortal(
    <div
      ref={panelRef}
      role={role}
      aria-label={label}
      onKeyDown={onKeyDown}
      onBlur={(event) => {
        const next = event.relatedTarget as Node | null
        if (role === 'dialog' && next && !panelRef.current?.contains(next) && !anchorRef.current?.contains(next)) onClose()
      }}
      className="fixed z-50 min-w-44 animate-pop overflow-y-auto rounded-lg bg-surface p-1 shadow-menu"
    >
      {children}
    </div>,
    document.body,
  )
}
