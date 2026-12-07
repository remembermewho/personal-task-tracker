import { useState } from 'react'
import {
  DndContext,
  DragOverlay,
  KeyboardSensor,
  MouseSensor,
  TouchSensor,
  closestCorners,
  pointerWithin,
  useDraggable,
  useDroppable,
  useSensor,
  useSensors,
  type CollisionDetection,
  type DragEndEvent,
  type DragStartEvent,
} from '@dnd-kit/core'
import { useQueryClient } from '@tanstack/react-query'
import { keys } from '../api/queries'
import { useUpdateTask } from '../api/mutations'
import { STATUSES, STATUS_LABELS, type Task, type TaskStatus } from '../api/types'
import { moveTask } from '../lib/board'
import { useOpenTask } from '../lib/navigation'
import { PriorityIcon, StatusIcon } from './icons'
import { DueLabel } from './TaskRow'
import { Avatar } from './ui'

const collisionDetection: CollisionDetection = (args) => {
  const hits = pointerWithin(args)
  const card = hits.find((hit) => String(hit.id).startsWith('task:'))
  if (card) return [card]
  if (hits.length > 0) return hits
  return closestCorners(args)
}

export function KanbanBoard({
  projectId,
  tasks,
  allTasks,
  timezone,
}: {
  projectId: number
  tasks: Task[]
  allTasks: Task[]
  timezone: string
}) {
  const queryClient = useQueryClient()
  const updateTask = useUpdateTask()
  const [activeId, setActiveId] = useState<number | null>(null)

  const sensors = useSensors(
    useSensor(MouseSensor, { activationConstraint: { distance: 6 } }),
    useSensor(TouchSensor, { activationConstraint: { delay: 180, tolerance: 6 } }),
    useSensor(KeyboardSensor),
  )

  const byStatus = (status: TaskStatus) => tasks.filter((t) => t.status === status)
  const activeTask = tasks.find((t) => t.id === activeId) ?? null

  const onDragStart = (event: DragStartEvent) => {
    setActiveId(Number(String(event.active.id).split(':')[1]))
  }

  const onDragEnd = (event: DragEndEvent) => {
    setActiveId(null)
    const { active, over } = event
    if (!over) return
    const taskId = Number(String(active.id).split(':')[1])
    const [overKind, overValue] = String(over.id).split(':')

    let status: TaskStatus
    let beforeId: number | null = null
    if (overKind === 'col') {
      status = overValue as TaskStatus
    } else {
      const overTask = tasks.find((t) => t.id === Number(overValue))
      if (!overTask) return
      if (overTask.id === taskId) return
      status = overTask.status
      beforeId = overTask.id
    }

    const result = moveTask(allTasks, taskId, status, beforeId)
    if (!result) return

    queryClient.setQueryData<Task[]>(keys.projectTasks(projectId), result.tasks)
    updateTask.mutate({ id: taskId, patch: { status, position: result.index } })
  }

  return (
    <DndContext
      sensors={sensors}
      collisionDetection={collisionDetection}
      onDragStart={onDragStart}
      onDragEnd={onDragEnd}
      onDragCancel={() => setActiveId(null)}
    >
      <div className="-mx-4 mt-5 flex min-h-96 snap-x scroll-px-4 gap-4 overflow-x-auto px-4 pb-4 md:-mx-8 md:snap-none md:px-8">
        {STATUSES.map((status) => (
          <Column key={status} status={status} tasks={byStatus(status)} timezone={timezone} />
        ))}
      </div>
      <DragOverlay>{activeTask && <CardBody task={activeTask} timezone={timezone} dragging />}</DragOverlay>
    </DndContext>
  )
}

function Column({ status, tasks, timezone }: { status: TaskStatus; tasks: Task[]; timezone: string }) {
  const { setNodeRef, isOver } = useDroppable({ id: `col:${status}` })
  return (
    <section ref={setNodeRef} className="flex max-w-[480px] min-w-[280px] flex-1 snap-start flex-col">
      <h2 className="flex h-8 shrink-0 items-center gap-2 px-1 text-fixed font-medium">
        <StatusIcon status={status} />
        {STATUS_LABELS[status]}
        <span className="font-normal text-fg-muted tabular-nums">{tasks.length}</span>
      </h2>
      <div
        className={`flex flex-1 flex-col gap-1.5 rounded-lg pb-8 outline -outline-offset-1 ${
          isOver && tasks.length > 0 ? 'outline-dashed outline-border' : 'outline-transparent'
        }`}
      >
        {tasks.map((task) => (
          <Card key={task.id} task={task} timezone={timezone} />
        ))}
        {tasks.length === 0 && (
          <p
            className={`flex h-24 items-center justify-center rounded-lg border border-dashed text-group text-fg-muted ${
              isOver ? 'border-border-hover' : 'border-border'
            }`}
          >
            Перетащите задачу сюда
          </p>
        )}
      </div>
    </section>
  )
}

function Card({ task, timezone }: { task: Task; timezone: string }) {
  const id = `task:${task.id}`
  const { attributes, listeners, setNodeRef: setDragRef, isDragging } = useDraggable({ id })
  const { setNodeRef: setDropRef, isOver } = useDroppable({ id })
  const openTask = useOpenTask()

  return (
    <div
      ref={(node) => {
        setDragRef(node)
        setDropRef(node)
      }}
      {...attributes}
      {...listeners}
      onClick={() => openTask(task.id)}
      className={`relative touch-manipulation rounded-lg ${isDragging ? 'border border-dashed border-border *:invisible' : ''} ${
        isOver && !isDragging ? 'before:absolute before:inset-x-0 before:-top-1 before:border-t before:border-dashed before:border-fg-subtle' : ''
      }`}
    >
      <CardBody task={task} timezone={timezone} />
    </div>
  )
}

function CardBody({ task, timezone, dragging = false }: { task: Task; timezone: string; dragging?: boolean }) {
  const done = task.status === 'done'
  return (
    <div
      className={`rounded-lg border bg-surface px-3 py-2.5 transition-colors ${
        dragging ? 'cursor-grabbing border-border-hover shadow-drag' : 'cursor-grab border-card-line hover:border-border-hover'
      }`}
    >
      <div className={`line-clamp-3 text-body font-[450] break-words ${done ? 'text-fg-muted line-through decoration-fg-subtle' : ''}`}>{task.title}</div>
      {(task.priority !== 'medium' || task.due_date || task.assignee_name) && (
        <div className="mt-1.5 flex items-center gap-2 text-meta text-fg-muted">
          <PriorityIcon priority={task.priority} labelled />
          <DueLabel task={task} timezone={timezone} />
          {task.assignee_name && (
            <span className="ml-auto">
              <Avatar name={task.assignee_name} />
            </span>
          )}
        </div>
      )}
    </div>
  )
}
