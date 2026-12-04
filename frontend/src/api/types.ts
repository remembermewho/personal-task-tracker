export type Role = 'admin' | 'user'
export type TaskStatus = 'todo' | 'in_progress' | 'done'
export type TaskPriority = 'low' | 'medium' | 'high'

export type Appearance = {
  theme: 'dark' | 'graphite' | 'board' | 'light'
  accent: 'amber' | 'mint' | 'blue' | 'pink' | 'lime' | 'mono'
  font: 'inter' | 'golos' | 'plex'
  text_size: 'normal' | 'large'
}

export type Me = Appearance & {
  id: number
  login: string
  name: string
  role: Role
  is_blocked: boolean
  must_change_password: boolean
  timezone: string
  digest_enabled: boolean
  digest_time: string
  last_login_at: string | null
  created_at: string
  telegram: {
    linked: boolean
    username: string | null
    available: boolean
  }
}

export type Project = {
  id: number
  name: string
  color: string
  is_inbox: boolean
  archived: boolean
  position: number
  open_tasks: number
  created_at: string
}

export type Task = {
  id: number
  project_id: number
  project_name: string
  project_color: string
  title: string
  description: string
  status: TaskStatus
  priority: TaskPriority
  due_date: string | null
  completed_at: string | null
  position: number
  created_at: string
  updated_at: string
}

export type Reminder = {
  id: number
  task_id: number
  remind_at: string
  sent_at: string | null
  created_at: string
}

export type UpcomingReminder = Reminder & {
  task_title: string
  project_name: string
}

export type TodayData = {
  date: string
  overdue: Task[]
  today: Task[]
  upcoming_reminders: UpcomingReminder[]
}

export type AdminUser = {
  id: number
  login: string
  name: string
  role: Role
  is_blocked: boolean
  telegram_linked: boolean
  last_login_at: string | null
  created_at: string
}

export type TaskPatch = Partial<{
  title: string
  description: string
  status: TaskStatus
  priority: TaskPriority
  due_date: string | null
  project_id: number
  position: number
}>

export const STATUS_LABELS: Record<TaskStatus, string> = {
  todo: 'Сделать',
  in_progress: 'В работе',
  done: 'Готово',
}

export const PRIORITY_LABELS: Record<TaskPriority, string> = {
  low: 'Низкий',
  medium: 'Средний',
  high: 'Высокий',
}

export const STATUSES: TaskStatus[] = ['todo', 'in_progress', 'done']
export const PRIORITIES: TaskPriority[] = ['high', 'medium', 'low']
