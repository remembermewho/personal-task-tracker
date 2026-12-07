import { useEffect, useRef, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { useParams } from 'react-router'
import { ApiError } from '../api/client'
import { keys, useCurrentUser, useMembers, useProjects, useProjectTasks } from '../api/queries'
import { PRIORITIES, PRIORITY_LABELS, STATUSES, STATUS_LABELS, type Task, type TaskPriority, type TaskStatus } from '../api/types'
import { assigneeFilterOptions, matchesAssignee } from '../components/assignee'
import { Group } from '../components/Group'
import { InboxIcon, PriorityIcon, ProjectMark, SearchIcon, StatusIcon } from '../components/icons'
import { KanbanBoard } from '../components/KanbanBoard'
import { Select } from '../components/Select'
import { TaskComposer } from '../components/TaskComposer'
import { TaskList } from '../components/TaskRow'
import { EmptyState, ErrorState, Kbd, Page, PageHeader, Segmented, SkeletonRows } from '../components/ui'
import { useHotkey } from '../lib/hotkeys'
import { NotFoundPage } from './NotFoundPage'

type View = 'list' | 'board'

const VIEW_KEY = 'project-view'
const FILTERS_FROM = 5

function readView(): View {
  return localStorage.getItem(VIEW_KEY) === 'board' ? 'board' : 'list'
}

export function ProjectPage() {
  const { id } = useParams()
  return <ProjectView key={id} projectId={Number(id)} />
}

function ProjectView({ projectId }: { projectId: number }) {
  const me = useCurrentUser()
  const { data: projects, isPending: projectsPending } = useProjects()
  const project = projects?.find((p) => p.id === projectId)
  const shared = project?.is_shared ?? false
  const { data: tasks, isPending, isError, error, refetch } = useProjectTasks(projectId, shared)
  const { data: members } = useMembers(projectId, shared)
  const [view, setView] = useState<View>(readView)
  const [statusFilter, setStatusFilter] = useState<TaskStatus | 'open' | 'all'>('all')
  const [priorityFilter, setPriorityFilter] = useState<TaskPriority | 'all'>('all')
  const [assigneeFilter, setAssigneeFilter] = useState('all')
  const [search, setSearch] = useState('')
  const searchRef = useRef<HTMLInputElement>(null)

  useHotkey('Slash', () => searchRef.current?.focus())

  const lostAccess = error instanceof ApiError && error.status === 404
  const queryClient = useQueryClient()

  useEffect(() => {
    if (lostAccess) queryClient.invalidateQueries({ queryKey: keys.projects })
  }, [lostAccess, queryClient])

  if (!Number.isFinite(projectId) || (!projectsPending && !project) || lostAccess) {
    return <NotFoundPage />
  }

  const changeView = (next: View) => {
    setView(next)
    localStorage.setItem(VIEW_KEY, next)
  }

  const query = search.trim().toLowerCase()
  const filtered = (tasks ?? []).filter(
    (t) =>
      (priorityFilter === 'all' || t.priority === priorityFilter) &&
      (!shared || matchesAssignee(assigneeFilter, t.assignee_id, me.id)) &&
      (!query || t.title.toLowerCase().includes(query) || t.description.toLowerCase().includes(query)),
  )
  const listStatuses: TaskStatus[] =
    statusFilter === 'all' ? ['in_progress', 'todo', 'done'] : statusFilter === 'open' ? ['in_progress', 'todo'] : [statusFilter]

  const groups = listStatuses
    .map((status) => ({ status, items: filtered.filter((t) => t.status === status) }))
    .filter((group) => group.items.length > 0)
  const nothingFound = tasks && tasks.length > 0 && (view === 'list' ? groups : filtered).length === 0
  const showFilters = (tasks?.length ?? 0) > FILTERS_FROM

  return (
    <Page>
      <PageHeader
        title={
          <span className="flex items-center gap-2.5">
            {project && <ProjectMark color={project.color} large />}
            <span className="min-w-0 break-words">{project?.name ?? 'Проект'}</span>
          </span>
        }
        aside={
          project?.is_inbox
            ? 'Задачи, для которых проект ещё не выбран'
            : project?.archived
              ? 'В архиве'
              : shared && <Progress done={doneCount(tasks, project?.done_tasks)} total={tasks?.length ?? project?.total_tasks ?? 0} />
        }
        actions={
          <Segmented
            label="Вид"
            value={view}
            onChange={changeView}
            options={[
              { value: 'list', label: 'Список' },
              { value: 'board', label: 'Канбан' },
            ]}
          />
        }
      />

      <div className="max-w-page">
        <TaskComposer projectId={projectId} />
        {showFilters && (
          <div className="mt-3 flex flex-wrap items-center gap-2">
            <label className="input-frame flex h-control w-full items-center gap-2 px-2 md:h-7 md:w-56">
              <SearchIcon size={14} className="text-fg-subtle" />
              <input
                ref={searchRef}
                aria-label="Поиск по задачам"
                className="min-w-0 flex-1 bg-transparent outline-none"
                placeholder="Поиск по задачам"
                value={search}
                onChange={(event) => setSearch(event.target.value)}
              />
              <Kbd>/</Kbd>
            </label>
            {view === 'list' && (
              <Select
                variant="chip"
                label="Фильтр по статусу"
                value={statusFilter}
                onChange={setStatusFilter}
                options={[
                  { value: 'all', label: 'Все статусы' },
                  { value: 'open', label: 'Незавершённые' },
                  ...STATUSES.map((value) => ({ value, label: STATUS_LABELS[value], icon: <StatusIcon status={value} /> })),
                ]}
              />
            )}
            <Select
              variant="chip"
              label="Фильтр по приоритету"
              value={priorityFilter}
              onChange={setPriorityFilter}
              options={[
                { value: 'all', label: 'Любой приоритет' },
                ...PRIORITIES.map((value) => ({
                  value,
                  label: PRIORITY_LABELS[value],
                  chipLabel: `${PRIORITY_LABELS[value]} приоритет`,
                  icon: <PriorityIcon priority={value} />,
                })),
              ]}
            />
            {shared && (
              <Select
                variant="chip"
                label="Фильтр по исполнителю"
                value={assigneeFilter}
                onChange={setAssigneeFilter}
                options={assigneeFilterOptions(members, me.id)}
              />
            )}
          </div>
        )}

        {isPending && <SkeletonRows />}
        {isError && <ErrorState message="Не удалось загрузить задачи" onRetry={() => refetch()} />}

        {tasks && tasks.length === 0 && (
          <EmptyState
            icon={<InboxIcon size={24} />}
            title="Задач нет — добавьте первую"
            hint="Напишите, что нужно сделать, в поле выше и нажмите Enter."
          />
        )}

        {nothingFound && <EmptyState icon={<SearchIcon size={24} />} title="Ничего не найдено" hint="Попробуйте изменить фильтры." />}

        {view === 'list' && <TaskGroups projectId={projectId} groups={groups} timezone={me.timezone} />}
      </div>

      {view === 'board' && tasks && filtered.length > 0 && (
        <KanbanBoard projectId={projectId} tasks={filtered} allTasks={tasks} timezone={me.timezone} />
      )}
    </Page>
  )
}

function TaskGroups({
  projectId,
  groups,
  timezone,
}: {
  projectId: number
  groups: { status: TaskStatus; items: Task[] }[]
  timezone: string
}) {
  return groups.map((group) => (
    <Group
      key={group.status}
      storageKey={`group:project:${projectId}:${group.status}`}
      title={STATUS_LABELS[group.status]} icon={<StatusIcon status={group.status} />} count={group.items.length}>
      <TaskList tasks={group.items} timezone={timezone} />
    </Group>
  ))
}

function doneCount(tasks: Task[] | undefined, fallback = 0) {
  return tasks ? tasks.filter((t) => t.status === 'done').length : fallback
}

function Progress({ done, total }: { done: number; total: number }) {
  const percent = total > 0 ? Math.round((done / total) * 100) : 0
  return (
    <span className="inline-flex items-center gap-2 text-group text-fg-muted tabular-nums">
      {`${done} из ${total} готово`}
      <span
        role="progressbar"
        aria-label="Прогресс проекта"
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={percent}
        className="h-1 w-16 overflow-hidden rounded-full bg-surface-active"
      >
        <span className="block h-full rounded-full bg-success transition-[width]" style={{ width: `${percent}%` }} />
      </span>
    </span>
  )
}
