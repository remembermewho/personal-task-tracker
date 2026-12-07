import { useCurrentUser, useProjects, useToday } from '../api/queries'
import type { UpcomingReminder } from '../api/types'
import { formatRelativeDate, todayIn, zonedParts } from '../lib/dates'
import { useOpenTask } from '../lib/navigation'
import { Group } from '../components/Group'
import { AlertIcon, BellIcon, CalendarIcon, ProjectMark } from '../components/icons'
import { TaskComposer } from '../components/TaskComposer'
import { TaskList } from '../components/TaskRow'
import { EmptyState, ErrorState, Page, PageHeader, SkeletonRows } from '../components/ui'

function longDate(ymd: string) {
  const [y, m, d] = ymd.split('-').map(Number)
  const date = new Date(Date.UTC(y, m - 1, d, 12))
  return new Intl.DateTimeFormat('ru-RU', { weekday: 'long', day: 'numeric', month: 'long', timeZone: 'UTC' }).format(date)
}

export function TodayPage() {
  const me = useCurrentUser()
  const { data, isPending, isError, refetch } = useToday(true)

  return (
    <Page>
      <PageHeader title="Сегодня" aside={data && longDate(data.date)} />

      <div className="max-w-page">
      <TaskComposer dueDate={data?.date} />

      {isPending && <SkeletonRows />}
      {isError && <ErrorState message="Не удалось загрузить задачи" onRetry={() => refetch()} />}

      {data && (
        <>
          {data.overdue.length > 0 && (
            <Group storageKey="group:today:overdue" title="Просрочено" icon={<AlertIcon size={14} className="text-danger-text" />} count={data.overdue.length}>
              <TaskList tasks={data.overdue} timezone={me.timezone} showProject />
            </Group>
          )}

          {data.today.length > 0 && (
            <Group storageKey="group:today:today" title="На сегодня" icon={<CalendarIcon size={14} className="text-fg-subtle" />} count={data.today.length}>
              <TaskList tasks={data.today} timezone={me.timezone} showProject showDue={false} />
            </Group>
          )}

          {data.today.length === 0 && (
            <EmptyState
              icon={<CalendarIcon size={24} />}
              title="На сегодня задач нет"
              hint="Здесь собираются задачи со сроком «сегодня» из всех проектов. Остальные лежат в своих проектах, они в меню."
            />
          )}

          {data.upcoming_reminders.length > 0 && (
            <Group
              storageKey="group:today:reminders"
              title="Ближайшие напоминания"
              icon={<BellIcon size={14} className="text-fg-subtle" />}
              count={data.upcoming_reminders.length}
            >
              <ul>
                {data.upcoming_reminders.map((reminder) => (
                  <ReminderRow key={reminder.id} reminder={reminder} timezone={me.timezone} />
                ))}
              </ul>
            </Group>
          )}
        </>
      )}
      </div>
    </Page>
  )
}

function ReminderRow({ reminder, timezone }: { reminder: UpcomingReminder; timezone: string }) {
  const openTask = useOpenTask()
  const { data: projects } = useProjects()
  const { date, time } = zonedParts(new Date(reminder.remind_at), timezone)
  const colors = new Set(projects?.filter((p) => p.name === reminder.project_name).map((p) => p.color))

  return (
    <li>
      <button
        type="button"
        className="flex min-h-8 w-full items-center gap-2 rounded-md px-2 text-left transition-colors hover:bg-surface-hover max-md:min-h-12 max-md:flex-wrap max-md:content-center max-md:gap-y-0.5"
        onClick={() => openTask(reminder.task_id)}
      >
        <span className="w-12 shrink-0 text-fixed text-fg-muted tabular-nums">{time}</span>
        <span className="min-w-0 flex-1 truncate text-body font-[450]">{reminder.task_title}</span>
        <span className="flex shrink-0 items-center gap-3 text-meta text-fg-muted max-md:w-full max-md:pl-14">
          <span className="flex items-center gap-1.5">
            {colors.size === 1 && <ProjectMark color={[...colors][0]} />}
            <span className="max-w-48 truncate">{reminder.project_name}</span>
          </span>
          {date !== todayIn(timezone) && <span className="tabular-nums">{formatRelativeDate(date, timezone)}</span>}
        </span>
      </button>
    </li>
  )
}
