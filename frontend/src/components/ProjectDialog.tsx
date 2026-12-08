import { useState, type FormEvent } from 'react'
import type { PlanFields } from '../api/types'
import { PROJECT_COLORS } from '../lib/colors'
import { pluralize } from '../lib/dates'
import { formatNumber, limitMessage, remaining } from '../lib/plans'
import { Button } from './Button'
import { InfoTip } from './InfoTip'
import { Modal } from './Modal'
import { Checkbox } from './ui'

export const SHARED_HINT =
  'В общий проект можно пригласить других пользователей по логину или по ссылке. Участники видят все задачи проекта, им можно назначать задачи, а вы видите общий прогресс. Ваши личные проекты остаются видны только вам.'

export type ProjectValues = { name: string; color: string; is_shared: boolean }

type ProjectDialogProps = {
  title: string
  initialName?: string
  initialColor?: string
  initialShared?: boolean
  sharedLocked?: boolean
  showShared?: boolean
  plan?: Pick<PlanFields, 'plan' | 'limits' | 'usage'>
  isNew?: boolean
  archived?: boolean
  submitText: string
  pending: boolean
  onSubmit: (values: ProjectValues) => void
  onClose: () => void
}

export function ProjectDialog({
  title,
  initialName = '',
  initialColor = PROJECT_COLORS[0],
  initialShared = false,
  sharedLocked = false,
  showShared = true,
  plan,
  isNew = false,
  archived = false,
  submitText,
  pending,
  onSubmit,
  onClose,
}: ProjectDialogProps) {
  const [name, setName] = useState(initialName)
  const [color, setColor] = useState(initialColor)
  const [shared, setShared] = useState(initialShared)

  const projectsLeft = plan ? remaining(plan.limits, plan.usage, 'projects') : null
  const sharedLeft = plan ? remaining(plan.limits, plan.usage, 'shared_projects') : null
  const projectsMax = plan?.limits.projects ?? 0
  const needsShared = shared && !archived && (isNew || !initialShared)
  const projectBlocked = isNew && projectsLeft === 0
  const sharedBlocked = needsShared && sharedLeft === 0
  const blocked = projectBlocked || sharedBlocked
  const hint =
    isNew && projectsLeft !== null && projectsLeft <= 1 && !projectBlocked
      ? `Осталось ${projectsLeft} из ${formatNumber(projectsMax)} ${pluralize(projectsMax, 'проекта', 'проектов', 'проектов')}`
      : null
  const blockedText =
    plan && projectBlocked
      ? limitMessage('projects', plan.plan, projectsMax)
      : plan && sharedBlocked
        ? limitMessage('shared_projects', plan.plan, plan.limits.shared_projects ?? 0)
        : null

  const submit = (event: FormEvent) => {
    event.preventDefault()
    const trimmed = name.trim()
    if (trimmed && !blocked) onSubmit({ name: trimmed, color, is_shared: shared })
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
        {showShared && (
          <div>
            <div className="flex items-center gap-2">
              <Checkbox checked={shared} onChange={setShared} disabled={sharedLocked}>
                Общий проект
              </Checkbox>
              <InfoTip label="Что такое общий проект" text={SHARED_HINT} />
            </div>
            {sharedLocked && <p className="mt-1 pl-6 text-group text-fg-muted">Сначала удалите участников</p>}
          </div>
        )}
        {(hint || blockedText) && (
          <p role="status" className={`text-group ${blockedText ? 'text-danger-text' : 'text-fg-muted'}`}>
            {blockedText ?? hint}
          </p>
        )}
        <div className="flex justify-end gap-2 pt-1">
          <Button onClick={onClose}>Отмена</Button>
          <Button type="submit" variant="primary" loading={pending} disabled={!name.trim() || blocked}>
            {submitText}
          </Button>
        </div>
      </form>
    </Modal>
  )
}
