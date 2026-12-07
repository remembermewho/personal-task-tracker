import { useRef, useState, type FormEvent } from 'react'
import { useCreateTask } from '../api/mutations'
import { useCurrentUser, useMembers, useProjects } from '../api/queries'
import { PRIORITIES, PRIORITY_LABELS, type TaskPriority } from '../api/types'
import { toast } from '../lib/toast'
import { assigneeOptions, NO_ASSIGNEE } from './assignee'
import { Button } from './Button'
import { DueSelect } from './DueSelect'
import { PriorityIcon, ProjectMark } from './icons'
import { Select } from './Select'

type TaskComposerProps = {
  projectId?: number
  dueDate?: string | null
  inDialog?: boolean
}

const priorityOptions = PRIORITIES.map((value) => ({
  value,
  label: PRIORITY_LABELS[value],
  chipLabel: `${PRIORITY_LABELS[value]} приоритет`,
  icon: <PriorityIcon priority={value} />,
}))

export function TaskComposer({ projectId, dueDate = null, inDialog = false }: TaskComposerProps) {
  const me = useCurrentUser()
  const { data: projects } = useProjects()
  const createTask = useCreateTask()
  const inputRef = useRef<HTMLInputElement>(null)
  const [title, setTitle] = useState('')
  const [chosenProject, setChosenProject] = useState<number | null>(null)
  const [chosenDue, setChosenDue] = useState<string | null | undefined>(undefined)
  const [priority, setPriority] = useState<TaskPriority>('medium')
  const [assignee, setAssignee] = useState({ projectId: 0, userId: NO_ASSIGNEE })

  const available = (projects ?? []).filter((p) => !p.archived || p.id === projectId)
  const fallback = available.find((p) => p.id === projectId) ?? available.find((p) => p.is_inbox)
  const project = available.find((p) => p.id === chosenProject) ?? fallback
  const due = chosenDue === undefined ? dueDate : chosenDue
  const shared = project?.is_shared ?? false
  const { data: members } = useMembers(project?.id, shared)
  const assigneeId = shared && assignee.projectId === project?.id ? assignee.userId : NO_ASSIGNEE

  const submit = (event: FormEvent) => {
    event.preventDefault()
    const trimmed = title.trim()
    if (!trimmed || !project || createTask.isPending) return
    createTask.mutate(
      { projectId: project.id, title: trimmed, due_date: due, priority, ...(shared ? { assignee_id: assigneeId || null } : {}) },
      {
        onSuccess: () => {
          setTitle('')
          setPriority('medium')
          setAssignee({ projectId: 0, userId: NO_ASSIGNEE })
          inputRef.current?.focus()
          if (inDialog || project.id !== fallback?.id || due !== dueDate) {
            toast.success(`Добавлено в «${project.name}»`)
          }
        },
      },
    )
  }

  return (
    <form
      onSubmit={submit}
      className={inDialog ? '' : 'rounded-lg border border-card-line bg-surface p-3 transition-colors has-[[data-title]:focus]:border-border-hover'}
    >
      <input
        ref={inputRef}
        data-title
        autoFocus={inDialog}
        aria-label="Название задачи"
        className="w-full bg-transparent text-control outline-none md:text-lead"
        placeholder="Что нужно сделать?"
        maxLength={200}
        value={title}
        onChange={(event) => setTitle(event.target.value)}
      />
      <div className={`flex flex-wrap items-center gap-2 ${inDialog ? 'mt-5' : 'mt-3'}`}>
        <Select
          variant="chip"
          label="Проект"
          value={project?.id ?? 0}
          options={available.map((p) => ({ value: p.id, label: p.name, icon: <ProjectMark color={p.color} /> }))}
          onChange={setChosenProject}
        />
        <DueSelect value={due} onChange={setChosenDue} timezone={me.timezone} />
        <Select variant="chip" label="Приоритет" value={priority} options={priorityOptions} onChange={setPriority} />
        {shared && project && (
          <Select
            variant="chip"
            label="Исполнитель"
            value={assigneeId}
            options={assigneeOptions(members, me.id)}
            onChange={(userId) => setAssignee({ projectId: project.id, userId })}
          />
        )}
        <Button type="submit" variant="primary" size="sm" className="ml-auto" disabled={!title.trim() || !project} loading={createTask.isPending}>
          Добавить
        </Button>
      </div>
    </form>
  )
}
