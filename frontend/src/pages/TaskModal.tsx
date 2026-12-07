import { useState, type FormEvent, type ReactNode } from 'react'
import { Link, useLocation, useNavigate, useParams } from 'react-router'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { api, ApiError } from '../api/client'
import { useDeleteTask, useUpdateTask } from '../api/mutations'
import { invalidateTaskData, useCurrentUser, useMembers, useProjects, useReminders, useTask } from '../api/queries'
import { PRIORITIES, PRIORITY_LABELS, STATUSES, STATUS_LABELS, type Reminder, type Task, type TaskPatch } from '../api/types'
import { confirmAction } from '../lib/confirm'
import { addDays, formatDate, formatDateTime, todayIn, zonedParts } from '../lib/dates'
import { toast } from '../lib/toast'
import { assigneeOptions, NO_ASSIGNEE } from '../components/assignee'
import { Button, IconButton } from '../components/Button'
import { DateField, TimeField } from '../components/DateField'
import { BellIcon, PriorityIcon, ProjectMark, StatusIcon, TrashIcon } from '../components/icons'
import { Menu } from '../components/Menu'
import { Modal } from '../components/Modal'
import { Select } from '../components/Select'
import { Badge, ErrorState, Segmented, SkeletonRows } from '../components/ui'

export function TaskModal() {
  const { id } = useParams()
  const navigate = useNavigate()
  const location = useLocation()
  const hasBackground = Boolean((location.state as { background?: unknown } | null)?.background)
  const { data: task, isPending, error, refetch } = useTask(Number(id))
  const deleteTask = useDeleteTask()

  const close = () => {
    if (hasBackground) {
      navigate(-1)
    } else {
      navigate('/', { replace: true })
    }
  }

  const askDelete = async () => {
    if (!task) return
    const ok = await confirmAction({
      title: 'Удалить задачу?',
      message: `«${task.title}» и её напоминания будут удалены.`,
      confirmText: 'Удалить',
      danger: true,
    })
    if (!ok) return
    deleteTask.mutate(task.id, {
      onSuccess: () => {
        toast.success('Задача удалена')
        close()
      },
    })
  }

  const notFound = error instanceof ApiError && error.status === 404

  return (
    <Modal
      size="task"
      onClose={close}
      title={
        task ? (
          <span className="flex items-center gap-1.5 text-group font-normal text-fg-muted">
            <ProjectMark color={task.project_color} />
            <span className="truncate">{task.project_name}</span>
          </span>
        ) : (
          'Задача'
        )
      }
      actions={
        task?.can_delete && (
          <Menu
            label="Действия с задачей"
            items={[{ label: 'Удалить задачу', icon: <TrashIcon size={14} />, danger: true, onSelect: askDelete }]}
          />
        )
      }
    >
      {isPending && <SkeletonRows />}
      {notFound && <ErrorState message="Задача не найдена или была удалена" />}
      {error && !notFound && <ErrorState message="Не удалось загрузить задачу" onRetry={() => refetch()} />}
      {task && <TaskEditor key={task.id} task={task} deleting={deleteTask.isPending} onDelete={askDelete} />}
    </Modal>
  )
}

const quietField =
  'field-sizing-content -mx-2 block w-[calc(100%+1rem)] resize-none rounded-md border border-transparent bg-transparent px-[7px] outline-none transition-colors hover:border-border focus:border-border'

function TaskEditor({ task, deleting, onDelete }: { task: Task; deleting: boolean; onDelete: () => void }) {
  const me = useCurrentUser()
  const updateTask = useUpdateTask()
  const { data: projects } = useProjects()
  const { data: members } = useMembers(task.project_id, task.project_shared)
  const [title, setTitle] = useState(task.title)
  const [description, setDescription] = useState(task.description)

  const save = (patch: TaskPatch) => updateTask.mutate({ id: task.id, patch })

  const saveTitle = () => {
    const trimmed = title.trim()
    if (!trimmed) {
      setTitle(task.title)
      return
    }
    if (trimmed !== task.title) save({ title: trimmed })
  }

  const saveDescription = () => {
    if (description.trim() !== task.description) save({ description })
  }

  const today = todayIn(me.timezone)
  const dueOptions = [
    { label: 'Сегодня', value: today },
    { label: 'Завтра', value: addDays(today, 1) },
    { label: 'Через неделю', value: addDays(today, 7) },
    { label: 'Без срока', value: null },
  ]

  return (
    <>
      <textarea
        aria-label="Название задачи"
        className={`${quietField} py-1 text-task font-semibold`}
        rows={Math.min(4, Math.max(1, Math.ceil(title.length / 50)))}
        maxLength={200}
        value={title}
        onChange={(event) => setTitle(event.target.value.replace(/\n/g, ' '))}
        onBlur={saveTitle}
        onKeyDown={(event) => {
          if (event.key === 'Enter') {
            event.preventDefault()
            event.currentTarget.blur()
          }
        }}
      />

      <div className="mt-4 space-y-3">
        <Property label="Статус">
          <Segmented
            label="Статус"
            value={task.status}
            onChange={(status) => save({ status })}
            options={STATUSES.map((value) => ({ value, label: STATUS_LABELS[value], icon: <StatusIcon status={value} /> }))}
          />
        </Property>
        <Property label="Приоритет">
          <Segmented
            label="Приоритет"
            value={task.priority}
            onChange={(priority) => save({ priority })}
            options={[...PRIORITIES].reverse().map((value) => ({
              value,
              label: PRIORITY_LABELS[value],
              icon: <PriorityIcon priority={value} />,
            }))}
          />
        </Property>
        <Property label="Срок">
          <div className="flex flex-wrap items-start gap-2">
            <DateField label="Срок" value={task.due_date} today={today} onChange={(due_date) => save({ due_date })} className="w-36 max-md:w-full" />
            {dueOptions.map((option) => (
              <button
                key={option.label}
                type="button"
                aria-pressed={option.value === task.due_date}
                className="h-chip rounded-md border border-border px-2 text-meta md:mt-1 text-fg-muted transition-colors hover:border-border-hover hover:text-fg aria-pressed:bg-surface-active aria-pressed:text-fg"
                onClick={() => save({ due_date: option.value })}
              >
                {option.label}
              </button>
            ))}
          </div>
        </Property>
        <Property label="Проект">
          <div className="md:max-w-72">
            <Select
              label="Проект"
              value={task.project_id}
              onChange={(project_id) => save({ project_id })}
              options={(projects ?? [])
                .filter((p) => !p.archived || p.id === task.project_id)
                .map((p) => ({ value: p.id, label: p.name, icon: <ProjectMark color={p.color} /> }))}
            />
          </div>
        </Property>
        {task.project_shared && (
          <Property label="Исполнитель">
            <div className="md:max-w-72">
              <Select
                label="Исполнитель"
                value={task.assignee_id ?? NO_ASSIGNEE}
                onChange={(id) => save({ assignee_id: id === NO_ASSIGNEE ? null : id })}
                options={assigneeOptions(members, me.id)}
              />
            </div>
          </Property>
        )}
      </div>

      <Section title="Описание">
        <textarea
          aria-label="Описание"
          className={`${quietField} min-h-16 py-1.5 text-control`}
          rows={Math.max(2, description.split('\n').length)}
          placeholder="Добавьте описание…"
          maxLength={10000}
          value={description}
          onChange={(event) => setDescription(event.target.value)}
          onBlur={saveDescription}
        />
      </Section>

      <Section title="Напоминания">
        <Reminders task={task} />
      </Section>

      {task.project_shared && <History task={task} timezone={me.timezone} />}

      <div className="mt-5 flex min-h-control items-center justify-between gap-2 border-t border-line pt-4">
        <span className="text-group text-fg-muted">{updateTask.isPending ? 'Сохраняем…' : 'Изменения сохраняются сами'}</span>
        {task.can_delete && (
          <Button variant="ghost-danger" className="-mr-2" onClick={onDelete} loading={deleting}>
            Удалить задачу
          </Button>
        )}
      </div>
    </>
  )
}

function History({ task, timezone }: { task: Task; timezone: string }) {
  const day = (iso: string) => formatDate(zonedParts(new Date(iso), timezone).date, timezone)
  const lines = [
    task.created_by_name && `Создал ${task.created_by_name}, ${day(task.created_at)}`,
    task.status_changed_by_name && task.status_changed_at && `Статус изменил ${task.status_changed_by_name}, ${day(task.status_changed_at)}`,
    task.edited_by_name && task.edited_at && `Изменил ${task.edited_by_name}, ${day(task.edited_at)}`,
  ].filter(Boolean)
  if (lines.length === 0) return null
  return (
    <section aria-label="История" className="mt-5 space-y-0.5 border-t border-line pt-4">
      {lines.map((line) => (
        <p key={line as string} className="text-group text-fg-muted">
          {line}
        </p>
      ))}
    </section>
  )
}

function Property({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="md:flex md:items-center">
      <span className="block w-24 shrink-0 text-group text-fg-muted max-md:mb-1.5">{label}</span>
      <div className="min-w-0 flex-1">{children}</div>
    </div>
  )
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="mt-5 border-t border-line pt-4">
      <h3 className="mb-2 text-group font-medium text-fg-muted">{title}</h3>
      {children}
    </section>
  )
}

function defaultReminder(task: Task, timezone: string) {
  const now = zonedParts(new Date(), timezone)
  if (task.due_date && task.due_date > now.date) return { date: task.due_date, time: '09:00' }
  const hour = Number(now.time.slice(0, 2)) + 1
  if (hour > 23) return { date: addDays(now.date, 1), time: '09:00' }
  return { date: now.date, time: `${String(Math.max(hour, 9)).padStart(2, '0')}:00` }
}

function Reminders({ task }: { task: Task }) {
  const { timezone, telegram } = useCurrentUser()
  const queryClient = useQueryClient()
  const { data: reminders } = useReminders(task.id)
  const [initial] = useState(() => defaultReminder(task, timezone))
  const [date, setDate] = useState(initial.date)
  const [time, setTime] = useState(initial.time)
  const [dateInvalid, setDateInvalid] = useState(false)
  const [timeInvalid, setTimeInvalid] = useState(false)
  const today = todayIn(timezone)

  const create = useMutation({
    mutationFn: () => api<Reminder>(`/tasks/${task.id}/reminders`, { method: 'POST', body: { remind_at: `${date}T${time}` } }),
    onSuccess: () => {
      invalidateTaskData(queryClient)
      toast.success('Напоминание добавлено')
    },
  })

  const remove = useMutation({
    mutationFn: (id: number) => api<void>(`/reminders/${id}`, { method: 'DELETE' }),
    onSuccess: () => invalidateTaskData(queryClient),
  })

  const submit = (event: FormEvent) => {
    event.preventDefault()
    if (!date || !time) return
    create.mutate()
  }

  const pending = (reminders ?? []).filter((r) => !r.sent_at)
  const sent = (reminders ?? []).filter((r) => r.sent_at)

  return (
    <>
      <form onSubmit={submit} className="flex flex-wrap items-start gap-2">
        <DateField
          label="Дата напоминания"
          value={date}
          today={today}
          min={today}
          required
          onChange={(next) => next && setDate(next)}
          onErrorChange={setDateInvalid}
          className="w-36 max-md:w-full"
        />
        <TimeField label="Время напоминания" value={time} onChange={setTime} onErrorChange={setTimeInvalid} className="w-24 max-md:flex-1" />
        <Button type="submit" loading={create.isPending} disabled={!date || !time || dateInvalid || timeInvalid}>
          Добавить
        </Button>
      </form>
      <ul className="mt-2">
        {[...pending, ...sent].map((reminder) => (
          <li key={reminder.id} className={`flex h-8 items-center gap-2 text-body ${reminder.sent_at ? 'text-fg-muted' : ''}`}>
            <BellIcon size={14} className="text-fg-subtle" />
            <span className="tabular-nums">{formatDateTime(reminder.remind_at, timezone)}</span>
            {reminder.sent_at && <Badge>отправлено</Badge>}
            <span className="ml-auto">
              <IconButton label="Удалить напоминание" onClick={() => remove.mutate(reminder.id)} disabled={remove.isPending}>
                <TrashIcon size={14} />
              </IconButton>
            </span>
          </li>
        ))}
      </ul>
      {!telegram.linked && (
        <p className="mt-2 text-group text-fg-muted">
          Напоминания приходят в Telegram, он пока не подключён.{' '}
          <Link to="/profile" className="text-accent-text underline-offset-4 hover:underline">
            Подключить
          </Link>
        </p>
      )}
    </>
  )
}
