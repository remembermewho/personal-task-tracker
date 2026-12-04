import type { Task, TaskStatus } from '../api/types'

export function moveTask(
  tasks: Task[],
  taskId: number,
  status: TaskStatus,
  beforeId: number | null,
): { tasks: Task[]; index: number } | null {
  const moving = tasks.find((t) => t.id === taskId)
  if (!moving) return null

  const column = tasks.filter((t) => t.status === status && t.id !== taskId)
  let index = beforeId === null ? column.length : column.findIndex((t) => t.id === beforeId)
  if (index < 0) index = column.length

  const currentColumn = tasks.filter((t) => t.status === moving.status)
  if (moving.status === status && currentColumn.findIndex((t) => t.id === taskId) === index) {
    return null
  }

  const moved: Task = {
    ...moving,
    status,
    completed_at: status === 'done' ? (moving.completed_at ?? new Date().toISOString()) : null,
  }
  const reordered = [...column.slice(0, index), moved, ...column.slice(index)].map((t, i) => ({ ...t, position: i }))
  const others = tasks.filter((t) => t.status !== status && t.id !== taskId)
  return { tasks: [...others, ...reordered], index }
}
