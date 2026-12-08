import { useQuery, type QueryClient } from '@tanstack/react-query'
import { api, ApiError } from './client'
import type { ActiveInvite, AdminUser, Me, Member, PlanInfo, Project, Reminder, Task, TaskStatus, TodayData } from './types'

export const LIVE_INTERVAL = 30_000

export const keys = {
  me: ['me'] as const,
  projects: ['projects'] as const,
  projectTasks: (id: number, status?: TaskStatus) => ['tasks', 'project', id, status ?? 'all'] as const,
  task: (id: number) => ['task', id] as const,
  today: ['today'] as const,
  reminders: (taskId: number) => ['reminders', taskId] as const,
  adminUsers: ['admin-users'] as const,
  members: (projectId: number) => ['members', projectId] as const,
  invite: (projectId: number) => ['invite', projectId] as const,
  inviteURL: (projectId: number) => ['invite-url', projectId] as const,
  plans: ['plans'] as const,
}

export function usePlans() {
  return useQuery({ queryKey: keys.plans, queryFn: () => api<PlanInfo[]>('/plans'), staleTime: Infinity })
}

export function useMe() {
  return useQuery({
    queryKey: keys.me,
    queryFn: async () => {
      try {
        return await api<Me>('/auth/me', { silentAuth: true })
      } catch (error) {
        if (error instanceof ApiError && error.status === 401) {
          return null
        }
        throw error
      }
    },
    staleTime: 60_000,
    retry: false,
  })
}

export function useCurrentUser(): Me {
  const { data } = useMe()
  if (!data) {
    throw new Error('useCurrentUser outside of an authenticated route')
  }
  return data
}

export function useProjects() {
  return useQuery({ queryKey: keys.projects, queryFn: () => api<Project[]>('/projects') })
}

export function useProjectTasks(projectId: number, live = false) {
  return useQuery({
    queryKey: keys.projectTasks(projectId),
    queryFn: () => api<Task[]>(`/projects/${projectId}/tasks`),
    refetchInterval: live ? LIVE_INTERVAL : false,
    meta: { silent: true },
  })
}

export function useMembers(projectId: number | undefined, enabled = true) {
  return useQuery({
    queryKey: keys.members(projectId ?? 0),
    queryFn: () => api<Member[]>(`/projects/${projectId}/members`),
    enabled: enabled && projectId !== undefined,
  })
}

export function useInvite(projectId: number, enabled: boolean) {
  return useQuery({
    queryKey: keys.invite(projectId),
    queryFn: () => api<ActiveInvite>(`/projects/${projectId}/invite`),
    enabled,
  })
}

export function useTask(id: number) {
  return useQuery({ queryKey: keys.task(id), queryFn: () => api<Task>(`/tasks/${id}`), retry: false, meta: { silent: true } })
}

export function useToday(live = false) {
  return useQuery({ queryKey: keys.today, queryFn: () => api<TodayData>('/tasks/today'), refetchInterval: live ? LIVE_INTERVAL : 60_000 })
}

export function useReminders(taskId: number) {
  return useQuery({ queryKey: keys.reminders(taskId), queryFn: () => api<Reminder[]>(`/tasks/${taskId}/reminders`) })
}

export function useAdminUsers() {
  return useQuery({ queryKey: keys.adminUsers, queryFn: () => api<AdminUser[]>('/admin/users') })
}

const taskRelatedRoots = ['tasks', 'task', 'today', 'projects', 'reminders', 'members', 'me']

export function invalidateTaskData(queryClient: QueryClient) {
  return queryClient.invalidateQueries({
    predicate: (query) => taskRelatedRoots.includes(String(query.queryKey[0])),
  })
}
