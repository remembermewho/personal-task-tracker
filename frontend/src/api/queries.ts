import { useQuery, type QueryClient } from '@tanstack/react-query'
import { api, ApiError } from './client'
import type { AdminUser, Me, Project, Reminder, Task, TaskStatus, TodayData } from './types'

export const keys = {
  me: ['me'] as const,
  projects: ['projects'] as const,
  projectTasks: (id: number, status?: TaskStatus) => ['tasks', 'project', id, status ?? 'all'] as const,
  task: (id: number) => ['task', id] as const,
  today: ['today'] as const,
  reminders: (taskId: number) => ['reminders', taskId] as const,
  adminUsers: ['admin-users'] as const,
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

export function useProjectTasks(projectId: number) {
  return useQuery({
    queryKey: keys.projectTasks(projectId),
    queryFn: () => api<Task[]>(`/projects/${projectId}/tasks`),
  })
}

export function useTask(id: number) {
  return useQuery({ queryKey: keys.task(id), queryFn: () => api<Task>(`/tasks/${id}`), retry: false, meta: { silent: true } })
}

export function useToday() {
  return useQuery({ queryKey: keys.today, queryFn: () => api<TodayData>('/tasks/today'), refetchInterval: 60_000 })
}

export function useReminders(taskId: number) {
  return useQuery({ queryKey: keys.reminders(taskId), queryFn: () => api<Reminder[]>(`/tasks/${taskId}/reminders`) })
}

export function useAdminUsers() {
  return useQuery({ queryKey: keys.adminUsers, queryFn: () => api<AdminUser[]>('/admin/users') })
}

const taskRelatedRoots = ['tasks', 'task', 'today', 'projects', 'reminders']

export function invalidateTaskData(queryClient: QueryClient) {
  return queryClient.invalidateQueries({
    predicate: (query) => taskRelatedRoots.includes(String(query.queryKey[0])),
  })
}
