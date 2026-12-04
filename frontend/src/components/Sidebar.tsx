import { useState, type ReactNode } from 'react'
import { NavLink, useMatch, useNavigate } from 'react-router'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { api } from '../api/client'
import { keys, useMe, useProjects, useToday } from '../api/queries'
import type { Project } from '../api/types'
import { confirmAction } from '../lib/confirm'
import { toast } from '../lib/toast'
import { IconButton } from './Button'
import {
  ArchiveIcon,
  BrandMark,
  CalendarIcon,
  ChevronIcon,
  InboxIcon,
  LogoutIcon,
  PencilIcon,
  PlusIcon,
  ProjectMark,
  TrashIcon,
  UserIcon,
  UsersIcon,
} from './icons'
import { Menu } from './Menu'
import { ProjectDialog } from './ProjectDialog'
import { Kbd } from './ui'

type Dialog = { kind: 'create' } | { kind: 'edit'; project: Project }

const itemBase = 'flex h-nav w-full items-center gap-2 rounded-md px-2 text-left text-body font-medium transition-colors'
const itemIdle = 'text-fg-muted hover:bg-sidebar-hover'

function navClass({ isActive }: { isActive: boolean }) {
  return `${itemBase} ${isActive ? 'bg-surface-active text-fg' : itemIdle}`
}

export function Sidebar({ onNewTask, onNavigate }: { onNewTask: () => void; onNavigate?: () => void }) {
  const { data: me } = useMe()
  const { data: projects } = useProjects()
  const { data: today } = useToday()
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const [dialog, setDialog] = useState<Dialog | null>(null)
  const [showArchived, setShowArchived] = useState(false)
  const projectMatch = useMatch('/projects/:id')

  const refreshProjects = () => queryClient.invalidateQueries({ queryKey: keys.projects })

  const createProject = useMutation({
    mutationFn: (body: { name: string; color: string }) => api<Project>('/projects', { method: 'POST', body }),
    onSuccess: async (project) => {
      await refreshProjects()
      setDialog(null)
      navigate(`/projects/${project.id}`)
      onNavigate?.()
    },
  })

  const updateProject = useMutation({
    mutationFn: ({ id, ...body }: { id: number; name?: string; color?: string; archived?: boolean }) =>
      api<Project>(`/projects/${id}`, { method: 'PATCH', body }),
    onSuccess: () => {
      refreshProjects()
      queryClient.invalidateQueries({ queryKey: ['tasks'] })
      queryClient.invalidateQueries({ queryKey: keys.today })
      setDialog(null)
    },
  })

  const deleteProject = useMutation({
    mutationFn: (id: number) => api<void>(`/projects/${id}`, { method: 'DELETE' }),
    onSuccess: (_data, id) => {
      refreshProjects()
      queryClient.invalidateQueries({ queryKey: keys.today })
      if (projectMatch?.params.id === String(id)) navigate('/')
      toast.success('Проект удалён')
    },
  })

  const askDeleteProject = async (project: Project) => {
    const ok = await confirmAction({
      title: `Удалить проект «${project.name}»?`,
      message: 'Все задачи проекта и их напоминания будут удалены. Это действие нельзя отменить.',
      confirmText: 'Удалить',
      danger: true,
    })
    if (ok) deleteProject.mutate(project.id)
  }

  const inbox = projects?.find((p) => p.is_inbox)
  const active = projects?.filter((p) => !p.is_inbox && !p.archived) ?? []
  const archived = projects?.filter((p) => p.archived) ?? []
  const todayCount = today ? today.overdue.length + today.today.filter((t) => t.status !== 'done').length : 0

  const projectItem = (project: Project) => (
    <ProjectItem
      key={project.id}
      project={project}
      onNavigate={onNavigate}
      onEdit={() => setDialog({ kind: 'edit', project })}
      onArchive={() => updateProject.mutate({ id: project.id, archived: !project.archived })}
      onDelete={() => askDeleteProject(project)}
    />
  )

  return (
    <div className="flex h-full flex-col">
      <div className="flex h-12 shrink-0 items-center gap-2 px-4 text-fixed font-semibold">
        <BrandMark />
        AsmanLabs Tasks
      </div>

      <div className="shrink-0 px-2 pb-3">
        <button
          type="button"
          onClick={onNewTask}
          className="flex h-control w-full items-center gap-2 rounded-md border border-border bg-surface-hover px-2 text-body font-medium transition-colors hover:border-border-hover hover:bg-surface-active"
        >
          <PlusIcon className="text-accent-text" />
          <span className="flex-1 text-left">Новая задача</span>
          <Kbd>N</Kbd>
        </button>
      </div>

      <div className="min-h-0 flex-1 overflow-y-auto px-2 pb-4">
        <nav aria-label="Задачи">
          <NavItem to="/" icon={<CalendarIcon />} label="Сегодня" count={todayCount} onNavigate={onNavigate} />
          {inbox && (
            <NavItem to={`/projects/${inbox.id}`} icon={<InboxIcon />} label={inbox.name} count={inbox.open_tasks} onNavigate={onNavigate} />
          )}
        </nav>

        {projects && (
          <section className="mt-4">
            <div className="group/projects flex h-7 items-center justify-between pl-2">
              <h2 className="text-group font-medium text-fg-muted">Проекты</h2>
              <IconButton
                label="Новый проект"
                className="transition-opacity md:pointer-fine:opacity-0 md:group-hover/projects:opacity-100 md:focus-visible:opacity-100"
                onClick={() => setDialog({ kind: 'create' })}
              >
                <PlusIcon />
              </IconButton>
            </div>
            <ul>
              {active.map(projectItem)}
              {active.length === 0 && (
                <li>
                  <button type="button" className={`${itemBase} ${itemIdle}`} onClick={() => setDialog({ kind: 'create' })}>
                    Создать первый проект
                  </button>
                </li>
              )}
            </ul>
            {archived.length > 0 && (
              <>
                <button
                  type="button"
                  aria-expanded={showArchived}
                  className={`${itemBase} ${itemIdle}`}
                  onClick={() => setShowArchived((v) => !v)}
                >
                  <ChevronIcon className={`text-fg-subtle transition-[rotate] ${showArchived ? 'rotate-90' : ''}`} />
                  {`Архив (${archived.length})`}
                </button>
                {showArchived && <ul>{archived.map(projectItem)}</ul>}
              </>
            )}
          </section>
        )}
      </div>

      <nav className="shrink-0 border-t border-line p-2" aria-label="Аккаунт">
        <NavItem to="/profile" icon={<UserIcon />} label="Личный кабинет" onNavigate={onNavigate} />
        {me?.role === 'admin' && <NavItem to="/admin" icon={<UsersIcon />} label="Админка" onNavigate={onNavigate} />}
        <LogoutButton />
      </nav>

      {dialog?.kind === 'create' && (
        <ProjectDialog
          title="Новый проект"
          submitText="Создать"
          pending={createProject.isPending}
          onClose={() => setDialog(null)}
          onSubmit={(values) => createProject.mutate(values)}
        />
      )}
      {dialog?.kind === 'edit' && (
        <ProjectDialog
          title="Проект"
          initialName={dialog.project.name}
          initialColor={dialog.project.color}
          submitText="Сохранить"
          pending={updateProject.isPending}
          onClose={() => setDialog(null)}
          onSubmit={(values) => updateProject.mutate({ id: dialog.project.id, ...values })}
        />
      )}
    </div>
  )
}

function Count({ value }: { value: number }) {
  return value > 0 ? <span className="text-group font-normal text-fg-subtle tabular-nums">{value}</span> : null
}

function NavItem({
  to,
  icon,
  label,
  count = 0,
  onNavigate,
}: {
  to: string
  icon: ReactNode
  label: string
  count?: number
  onNavigate?: () => void
}) {
  return (
    <NavLink to={to} end className={(state) => `group ${navClass(state)}`} onClick={onNavigate}>
      <span className="text-fg-subtle group-hover:text-fg-muted">{icon}</span>
      <span className="min-w-0 flex-1 truncate">{label}</span>
      <Count value={count} />
    </NavLink>
  )
}

function ProjectItem({
  project,
  onNavigate,
  onEdit,
  onArchive,
  onDelete,
}: {
  project: Project
  onNavigate?: () => void
  onEdit: () => void
  onArchive: () => void
  onDelete: () => void
}) {
  return (
    <li className="group relative">
      <NavLink to={`/projects/${project.id}`} className={(state) => `${navClass(state)} pr-9 md:pointer-fine:pr-2`} onClick={onNavigate}>
        <span className="flex w-4 shrink-0 justify-center">
          <ProjectMark color={project.color} />
        </span>
        <span className="min-w-0 flex-1 truncate">{project.name}</span>
        <span className="md:pointer-fine:group-hover:opacity-0 md:pointer-fine:group-has-[[aria-haspopup]:focus-visible]:opacity-0 md:pointer-fine:group-has-[[aria-expanded=true]]:opacity-0">
          <Count value={project.open_tasks} />
        </span>
      </NavLink>
      <div className="absolute right-0 top-1/2 -translate-y-1/2 md:pointer-fine:opacity-0 md:pointer-fine:group-hover:opacity-100 md:pointer-fine:has-[:focus-visible]:opacity-100 md:pointer-fine:has-[[aria-expanded=true]]:opacity-100">
        <Menu
          label={`Действия с проектом «${project.name}»`}
          items={[
            { label: 'Название и цвет', icon: <PencilIcon size={14} />, onSelect: onEdit },
            { label: project.archived ? 'Вернуть из архива' : 'В архив', icon: <ArchiveIcon size={14} />, onSelect: onArchive },
            { label: 'Удалить', icon: <TrashIcon size={14} />, danger: true, onSelect: onDelete },
          ]}
        />
      </div>
    </li>
  )
}

function LogoutButton() {
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const logout = useMutation({
    mutationFn: () => api<void>('/auth/logout', { method: 'POST' }),
    onSettled: () => {
      queryClient.clear()
      queryClient.setQueryData(keys.me, null)
      navigate('/login', { replace: true })
    },
  })
  return (
    <button type="button" className={`group ${itemBase} ${itemIdle}`} onClick={() => logout.mutate()}>
      <LogoutIcon className="text-fg-subtle group-hover:text-fg-muted" />
      Выйти
    </button>
  )
}
