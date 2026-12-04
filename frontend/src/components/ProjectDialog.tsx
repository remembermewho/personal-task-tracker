import { useState, type FormEvent } from 'react'
import { PROJECT_COLORS } from '../lib/colors'
import { Button } from './Button'
import { Modal } from './Modal'

type ProjectDialogProps = {
  title: string
  initialName?: string
  initialColor?: string
  submitText: string
  pending: boolean
  onSubmit: (values: { name: string; color: string }) => void
  onClose: () => void
}

export function ProjectDialog({ title, initialName = '', initialColor = PROJECT_COLORS[0], submitText, pending, onSubmit, onClose }: ProjectDialogProps) {
  const [name, setName] = useState(initialName)
  const [color, setColor] = useState(initialColor)

  const submit = (event: FormEvent) => {
    event.preventDefault()
    const trimmed = name.trim()
    if (trimmed) onSubmit({ name: trimmed, color })
  }

  return (
    <Modal title={title} onClose={onClose}>
      <form onSubmit={submit} className="space-y-4">
        <div>
          <label className="label" htmlFor="project-name">
            Название
          </label>
          <input id="project-name" autoFocus className="input" maxLength={100} value={name} onChange={(event) => setName(event.target.value)} />
        </div>
        <div>
          <span className="label">Цвет</span>
          <div className="flex flex-wrap gap-2">
            {PROJECT_COLORS.map((option) => (
              <button
                key={option}
                type="button"
                aria-label={`Цвет ${option}`}
                aria-pressed={option === color.toLowerCase()}
                onClick={() => setColor(option)}
                className="h-7 w-7 rounded-md border-2 border-surface ring-border transition-shadow hover:ring-2 aria-pressed:ring-2 aria-pressed:ring-fg"
                style={{ backgroundColor: option }}
              />
            ))}
          </div>
        </div>
        <div className="flex justify-end gap-2 pt-1">
          <Button onClick={onClose}>Отмена</Button>
          <Button type="submit" variant="primary" loading={pending} disabled={!name.trim()}>
            {submitText}
          </Button>
        </div>
      </form>
    </Modal>
  )
}
