import { useSyncExternalStore } from 'react'
import { getConfirm, subscribeConfirm } from '../lib/confirm'
import { Button } from './Button'
import { Modal } from './Modal'

export function ConfirmHost() {
  const request = useSyncExternalStore(subscribeConfirm, getConfirm)
  if (!request) {
    return null
  }
  return (
    <Modal title={request.title} onClose={() => request.resolve(false)}>
      {request.message && <p className="text-body text-fg-muted">{request.message}</p>}
      <div className="mt-5 flex justify-end gap-2">
        <Button onClick={() => request.resolve(false)}>Отмена</Button>
        <Button autoFocus variant={request.danger ? 'danger' : 'primary'} onClick={() => request.resolve(true)}>
          {request.confirmText ?? 'Подтвердить'}
        </Button>
      </div>
    </Modal>
  )
}
