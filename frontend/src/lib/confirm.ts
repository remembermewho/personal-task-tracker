export type ConfirmOptions = {
  title: string
  message?: string
  confirmText?: string
  danger?: boolean
}

export type ConfirmRequest = ConfirmOptions & {
  resolve: (value: boolean) => void
}

type Listener = () => void

let current: ConfirmRequest | null = null
const listeners = new Set<Listener>()

function emit() {
  for (const listener of listeners) {
    listener()
  }
}

export function subscribeConfirm(listener: Listener) {
  listeners.add(listener)
  return () => {
    listeners.delete(listener)
  }
}

export function getConfirm() {
  return current
}

export function confirmAction(options: ConfirmOptions): Promise<boolean> {
  current?.resolve(false)
  return new Promise((resolve) => {
    current = {
      ...options,
      resolve: (value) => {
        current = null
        emit()
        resolve(value)
      },
    }
    emit()
  })
}
