import { useEffect, useId, useLayoutEffect, useRef, useState, type RefObject } from 'react'
import { createPortal } from 'react-dom'
import { useEscape } from '../lib/escape'

const DELAY = 300
const GAP = 6
const EDGE = 8

export function InfoTip({ label, text }: { label: string; text: string }) {
  const id = useId()
  const anchorRef = useRef<HTMLButtonElement>(null)
  const timer = useRef<number | undefined>(undefined)
  const [open, setOpen] = useState(false)

  const show = (delayed: boolean) => {
    window.clearTimeout(timer.current)
    if (delayed) {
      timer.current = window.setTimeout(() => setOpen(true), DELAY)
    } else {
      setOpen(true)
    }
  }
  const hide = () => {
    window.clearTimeout(timer.current)
    setOpen(false)
  }

  useEffect(() => () => window.clearTimeout(timer.current), [])

  return (
    <>
      <button
        ref={anchorRef}
        type="button"
        aria-label={label}
        aria-describedby={id}
        className="relative inline-flex h-3.5 w-3.5 shrink-0 items-center justify-center rounded-full border border-fg-subtle text-micro leading-none font-semibold text-fg-subtle transition-colors hover:border-fg-muted hover:text-fg-muted pointer-coarse:after:absolute pointer-coarse:after:-inset-3"
        onPointerEnter={(event) => event.pointerType === 'mouse' && show(true)}
        onPointerLeave={(event) => event.pointerType === 'mouse' && hide()}
        onFocus={() => show(true)}
        onBlur={hide}
        onClick={(event) => {
          event.preventDefault()
          if (open) hide()
          else show(false)
        }}
      >
        i
      </button>
      <TipPanel id={id} anchorRef={anchorRef} open={open} text={text} onClose={hide} />
    </>
  )
}

function TipPanel({
  id,
  anchorRef,
  open,
  text,
  onClose,
}: {
  id: string
  anchorRef: RefObject<HTMLButtonElement | null>
  open: boolean
  text: string
  onClose: () => void
}) {
  const panelRef = useRef<HTMLDivElement>(null)

  useLayoutEffect(() => {
    const panel = panelRef.current
    const anchor = anchorRef.current
    if (!open || !panel || !anchor) return
    const rect = anchor.getBoundingClientRect()
    const below = rect.bottom + GAP
    const top = below + panel.offsetHeight > window.innerHeight - EDGE ? rect.top - GAP - panel.offsetHeight : below
    const left = Math.max(EDGE, Math.min(rect.left + rect.width / 2 - panel.offsetWidth / 2, window.innerWidth - panel.offsetWidth - EDGE))
    panel.style.top = `${top}px`
    panel.style.left = `${left}px`
  }, [open, anchorRef])

  return createPortal(
    <div
      ref={panelRef}
      id={id}
      role="tooltip"
      hidden={!open}
      className="fixed z-50 w-max max-w-tip animate-pop rounded-lg bg-surface-active px-3 py-2 text-group text-fg shadow-menu"
    >
      {text}
      {open && <EscapeCloser onClose={onClose} />}
    </div>,
    document.body,
  )
}

function EscapeCloser({ onClose }: { onClose: () => void }) {
  useEscape(onClose)
  return null
}
