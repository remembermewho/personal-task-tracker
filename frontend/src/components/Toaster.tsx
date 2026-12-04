import { useEffect, useState, useSyncExternalStore } from 'react'
import { dismissToast, getToasts, subscribeToasts, type Toast } from '../lib/toast'
import { IconButton } from './Button'
import { AlertIcon, CloseIcon } from './icons'

const LIFETIME = 4000

export function Toaster() {
  const toasts = useSyncExternalStore(subscribeToasts, getToasts)
  return (
    <div className="pointer-events-none fixed inset-x-4 bottom-4 z-60 flex flex-col items-center gap-2 md:items-end">
      {toasts.map((toast) => (
        <ToastItem key={toast.id} toast={toast} />
      ))}
    </div>
  )
}

function ToastItem({ toast }: { toast: Toast }) {
  const [paused, setPaused] = useState(false)

  useEffect(() => {
    if (paused) return
    const timer = window.setTimeout(() => dismissToast(toast.id), LIFETIME)
    return () => window.clearTimeout(timer)
  }, [paused, toast.id])

  return (
    <div
      role={toast.kind === 'error' ? 'alert' : 'status'}
      onMouseEnter={() => setPaused(true)}
      onMouseLeave={() => setPaused(false)}
      className="pointer-events-auto flex w-full max-w-[360px] animate-pop items-center gap-2 rounded-lg bg-surface-active py-1.5 pl-3 pr-1.5 text-fixed shadow-menu"
    >
      {toast.kind === 'error' && <AlertIcon className="text-danger-text" />}
      <span className="min-w-0 flex-1 py-1">{toast.message}</span>
      <IconButton label="Закрыть" onClick={() => dismissToast(toast.id)}>
        <CloseIcon />
      </IconButton>
    </div>
  )
}
