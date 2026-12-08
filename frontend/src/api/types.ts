export type Role = 'admin' | 'user'
export type TaskStatus = 'todo' | 'in_progress' | 'done'
export type TaskPriority = 'low' | 'medium' | 'high'

export type Appearance = {
  theme: 'dark' | 'graphite' | 'board' | 'light'
  accent: 'amber' | 'mint' | 'blue' | 'pink' | 'lime' | 'mono'
  font: 'inter' | 'golos' | 'plex'
  text_size: 'normal' | 'large'
}

export type PlanId = 'basic' | 'plus' | 'unlimited'

export type PlanLimits = {
  projects: number | null
  shared_projects: number | null
  members: number | null
  open_tasks: number | null
}

export type PlanUsage = {
  projects: number
  shared_projects: number
  open_tasks: number
}

export type PlanInfo = {
  id: PlanId
  name: string
  limits: PlanLimits
}

export type PlanFields = {
  plan: PlanId
  plan_expires_at: string | null
  plan_until: string | null
  limits: PlanLimits
  usage: PlanUsage
}

export type Me = Appearance & PlanFields & {
  id: number
  login: string
  name: string
  role: Role
  is_blocked: boolean
  must_change_password: boolean
  timezone: string
  digest_enabled: boolean
  digest_time: string
  notify_assigned: boolean
  notify_done: boolean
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
  is_shared: boolean
  role: MemberRole
  owner_name: string
  member_count: number
  done_tasks: number
  total_tasks: number
  member_limit: number
}

export type MemberRole = 'owner' | 'member'

export type Member = {
  user_id: number
  name: string
  role: MemberRole
  joined_at: string
}

export type InviteInfo = {
  project_id: number
  project_name: string
  project_color: string
  owner_name: string
  is_member: boolean
}

export type ActiveInvite = {
  invite: { expires_at: string } | null
  url?: string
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
  project_shared: boolean
  assignee_id: number | null
  assignee_name: string | null
  created_by: number | null
  created_by_name: string | null
  edited_by_name: string | null
  edited_at: string | null
  status_changed_by_name: string | null
  status_changed_at: string | null
  can_delete: boolean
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

export type AdminUser = PlanFields & {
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
  assignee_id: number | null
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

export const PLAN_NAMES: Record<PlanId, string> = {
  basic: 'Базовый',
  plus: 'Плюс',
  unlimited: 'Без ограничений',
}

export const PLANS: PlanId[] = ['basic', 'plus', 'unlimited']
