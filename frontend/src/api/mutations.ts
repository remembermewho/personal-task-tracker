import { useMutation, useQueryClient } from '@tanstack/react-query'
import { api } from './client'
import { invalidateTaskData } from './queries'
import type { Task, TaskPatch, TaskPriority, TaskStatus } from './types'

export function useUpdateTask() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ id, patch }: { id: number; patch: TaskPatch }) => api<Task>(`/tasks/${id}`, { method: 'PATCH', body: patch }),
    onSettled: () => invalidateTaskData(queryClient),
  })
}

export type NewTask = {
  projectId: number
  title: string
  due_date?: string | null
  status?: TaskStatus
  priority?: TaskPriority
  assignee_id?: number | null
}

export function useCreateTask() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ projectId, ...body }: NewTask) => api<Task>(`/projects/${projectId}/tasks`, { method: 'POST', body }),
    onSuccess: () => invalidateTaskData(queryClient),
  })
}

export function useDeleteTask() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: number) => api<void>(`/tasks/${id}`, { method: 'DELETE' }),
    onSuccess: () => invalidateTaskData(queryClient),
  })
}
