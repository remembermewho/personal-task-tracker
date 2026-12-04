import { useRef, useState } from 'react'
import { Outlet, useLocation, useMatch } from 'react-router'
import { useProjects } from '../api/queries'
import { useEscape } from '../lib/escape'
import { useHotkey } from '../lib/hotkeys'
import { Button, IconButton } from './Button'
import { MenuIcon, PlusIcon } from './icons'
import { Modal } from './Modal'
import { Sidebar } from './Sidebar'
import { TaskComposer } from './TaskComposer'

const SWIPE_DISTANCE = 50

const sectionNames: Record<string, string> = { '/': 'Сегодня', '/profile': 'Личный кабинет', '/admin': 'Админка' }

export function Layout() {
  const [drawerOpen, setDrawerOpen] = useState(false)
  const [creating, setCreating] = useState(false)
  const projectMatch = useMatch('/projects/:id')
  const projectId = projectMatch ? Number(projectMatch.params.id) : undefined

  const startTask = () => {
    setDrawerOpen(false)
    setCreating(true)
  }

  useHotkey('KeyN', startTask)

  return (
    <div className="flex h-full">
      <aside className="sticky top-0 hidden h-dvh w-60 shrink-0 border-r border-line bg-sidebar md:block">
        <Sidebar onNewTask={startTask} />
      </aside>

      {drawerOpen && <Drawer onNewTask={startTask} onClose={() => setDrawerOpen(false)} />}

      <div className="flex min-w-0 flex-1 flex-col">
        <header className="grid h-12 shrink-0 grid-cols-[1fr_auto_1fr] items-center gap-2 border-b border-line bg-sidebar px-3 md:hidden">
          <IconButton label="Меню" onClick={() => setDrawerOpen(true)}>
            <MenuIcon />
          </IconButton>
          <SectionName projectId={projectId} />
          <Button variant="primary" size="sm" icon={<PlusIcon size={14} />} className="justify-self-end" onClick={startTask}>
            Задача
          </Button>
        </header>
        <main className="relative flex-1 overflow-y-auto">
          <Outlet />
        </main>
      </div>

      {creating && (
        <Modal title="Новая задача" onClose={() => setCreating(false)}>
          <TaskComposer inDialog projectId={projectId} />
        </Modal>
      )}
    </div>
  )
}

function SectionName({ projectId }: { projectId: number | undefined }) {
  const { data: projects } = useProjects()
  const { pathname } = useLocation()
  const project = projects?.find((p) => p.id === projectId)
  return <span className="truncate text-fixed font-medium">{project?.name ?? sectionNames[pathname.startsWith('/tasks/') ? '/' : pathname] ?? ''}</span>
}

function Drawer({ onNewTask, onClose }: { onNewTask: () => void; onClose: () => void }) {
  const touchStart = useRef<{ x: number; y: number } | null>(null)
  useEscape(onClose)

  return (
    <div
      className="fixed inset-0 z-30 md:hidden"
      onTouchStart={(event) => {
        const inside = event.currentTarget.contains(event.target as Node)
        touchStart.current = inside ? { x: event.touches[0].clientX, y: event.touches[0].clientY } : null
      }}
      onTouchEnd={(event) => {
        if (!touchStart.current) return
        const dx = event.changedTouches[0].clientX - touchStart.current.x
        const dy = event.changedTouches[0].clientY - touchStart.current.y
        if (dx < -SWIPE_DISTANCE && Math.abs(dx) > Math.abs(dy)) onClose()
      }}
    >
      <div className="absolute inset-0 animate-fade bg-overlay" onClick={onClose} />
      <aside className="absolute top-0 left-0 h-dvh w-70 animate-drawer border-r border-line bg-sidebar">
        <Sidebar onNewTask={onNewTask} onNavigate={onClose} />
      </aside>
    </div>
  )
}
