import { useUpdateTask } from '../api/mutations'
import type { Task } from '../api/types'
import { formatRelativeDate, isOverdue } from '../lib/dates'
import { useOpenTask } from '../lib/navigation'
import { PriorityIcon, ProjectMark, StatusIcon } from './icons'
import { Avatar } from './ui'

function StatusButton({ task }: { task: Task }) {
  const updateTask = useUpdateTask()
  const done = task.status === 'done'
  const label = done ? 'Вернуть в список' : 'Отметить выполненной'
  return (
    <button
      type="button"
      role="checkbox"
      aria-checked={done}
      aria-label={label}
      title={label}
      onClick={() => updateTask.mutate({ id: task.id, patch: { status: done ? 'todo' : 'done' } })}
      className="relative z-10 flex h-5 w-5 shrink-0 items-center justify-center rounded-full transition-colors hover:bg-surface-active max-md:mt-px max-md:after:absolute max-md:after:-inset-3"
    >
      <StatusIcon status={task.status} />
    </button>
  )
}

export function DueLabel({ task, timezone }: { task: Task; timezone: string }) {
  if (!task.due_date) return null
  const overdue = task.status !== 'done' && isOverdue(task.due_date, timezone)
  return <span className={`shrink-0 tabular-nums ${overdue ? 'text-danger-text' : ''}`}>{formatRelativeDate(task.due_date, timezone)}</span>
}

type TaskListProps = {
  timezone: string
  showProject?: boolean
  showDue?: boolean
}

export function TaskList({ tasks, ...rest }: TaskListProps & { tasks: Task[] }) {
  return (
    <ul>
      {tasks.map((task) => (
        <TaskRow key={task.id} task={task} {...rest} />
      ))}
    </ul>
  )
}

function TaskRow({ task, timezone, showProject = false, showDue = true }: TaskListProps & { task: Task }) {
  const openTask = useOpenTask()
  const done = task.status === 'done'
  const hasMeta = task.priority !== 'medium' || showProject || (showDue && task.due_date) || task.assignee_name

  return (
    <li className="relative flex min-h-12 items-start gap-2 rounded-md px-2 py-2 transition-colors hover:bg-surface-hover md:h-row md:min-h-0 md:items-center md:py-0">
      <StatusButton task={task} />
      <div className="min-w-0 flex-1 md:flex md:items-center md:gap-4">
        <button
          type="button"
          className={`block max-w-full text-left text-body font-[450] after:absolute after:inset-0 after:rounded-md max-md:line-clamp-2 md:min-w-0 md:flex-1 md:truncate ${
            done ? 'text-fg-muted line-through decoration-fg-subtle' : ''
          }`}
          onClick={() => openTask(task.id)}
        >
          {task.title}
        </button>
        {hasMeta && (
          <div className="flex min-w-0 items-center gap-3 text-meta text-fg-muted max-md:mt-1 md:shrink-0">
            <PriorityIcon priority={task.priority} labelled />
            {showProject && (
              <span className="flex min-w-0 items-center gap-1.5">
                <ProjectMark color={task.project_color} />
                <span className="max-w-48 truncate">{task.project_name}</span>
              </span>
            )}
            {showDue && <DueLabel task={task} timezone={timezone} />}
            {task.assignee_name && <Avatar name={task.assignee_name} />}
          </div>
        )}
      </div>
    </li>
  )
}
