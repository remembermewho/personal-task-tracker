import { useEffect, useRef, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { useEscape } from '../lib/escape'
import { IconButton } from './Button'
import { CloseIcon } from './icons'

type ModalProps = {
  title: ReactNode
  actions?: ReactNode
  onClose: () => void
  children: ReactNode
  size?: 'dialog' | 'task'
}

const widths = { dialog: 'md:max-w-dialog', task: 'md:max-w-task' }

export function Modal({ title, actions, onClose, children, size = 'dialog' }: ModalProps) {
  const panelRef = useRef<HTMLDivElement>(null)

  const close = () => {
    if (document.activeElement instanceof HTMLElement) {
      document.activeElement.blur()
    }
    onClose()
  }

  useEscape(close)

  useEffect(() => {
    const panel = panelRef.current
    if (panel && !panel.contains(document.activeElement)) {
      panel.focus()
    }
  }, [])

  return createPortal(
    <div
      className="fixed inset-0 z-40 flex animate-fade items-end justify-center bg-overlay md:items-start md:px-4 md:pt-[8vh]"
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) close()
      }}
    >
      <div
        ref={panelRef}
        role="dialog"
        aria-modal="true"
        tabIndex={-1}
        className={`flex max-h-[92dvh] w-full animate-sheet flex-col overflow-hidden rounded-t-xl bg-surface shadow-window outline-none md:max-h-[84dvh] md:animate-window md:rounded-window ${widths[size]}`}
      >
        <div aria-hidden className="mx-auto mt-2 h-1 w-9 shrink-0 rounded-full bg-border md:hidden" />
        <div className="flex h-12 shrink-0 items-center gap-1 pl-5 pr-3">
          <div className="min-w-0 flex-1 truncate text-lead font-semibold">{title}</div>
          {actions}
          <IconButton label="Закрыть" onClick={close}>
            <CloseIcon />
          </IconButton>
        </div>
        <div className="overflow-y-auto px-5 pb-5 pt-1">{children}</div>
      </div>
    </div>,
    document.body,
  )
}
