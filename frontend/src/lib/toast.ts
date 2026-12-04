export type ToastKind = 'error' | 'success' | 'info'

export type Toast = {
  id: number
  kind: ToastKind
  message: string
}

type Listener = () => void

let toasts: Toast[] = []
let nextId = 1
const listeners = new Set<Listener>()

function emit() {
  for (const listener of listeners) {
    listener()
  }
}

export function subscribeToasts(listener: Listener) {
  listeners.add(listener)
  return () => {
    listeners.delete(listener)
  }
}

export function getToasts() {
  return toasts
}

export function dismissToast(id: number) {
  toasts = toasts.filter((t) => t.id !== id)
  emit()
}

export function showToast(message: string, kind: ToastKind = 'info') {
  if (toasts.some((t) => t.message === message && t.kind === kind)) {
    return
  }
  const id = nextId++
  toasts = [...toasts.slice(-3), { id, kind, message }]
  emit()
}

export const toast = {
  error: (message: string) => showToast(message, 'error'),
  success: (message: string) => showToast(message, 'success'),
  info: (message: string) => showToast(message, 'info'),
}
