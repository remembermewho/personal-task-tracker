import { useState, type FormEvent } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { api } from '../api/client'
import { keys, useAdminUsers, useCurrentUser } from '../api/queries'
import type { AdminUser } from '../api/types'
import { confirmAction } from '../lib/confirm'
import { formatDateTime } from '../lib/dates'
import { toast } from '../lib/toast'
import { Button } from '../components/Button'
import { KeyIcon, LockIcon, UsersIcon } from '../components/icons'
import { Menu } from '../components/Menu'
import { Modal } from '../components/Modal'
import { Badge, EmptyState, ErrorState, Page, PageHeader, SkeletonRows } from '../components/ui'

type CreatedUser = { user: AdminUser; password: string }

export function AdminPage() {
  const me = useCurrentUser()
  const { data: users, isPending, isError, refetch } = useAdminUsers()
  const queryClient = useQueryClient()
  const [creating, setCreating] = useState(false)
  const [shownPassword, setShownPassword] = useState<{ login: string; password: string } | null>(null)

  const refresh = () => queryClient.invalidateQueries({ queryKey: keys.adminUsers })

  const resetPassword = useMutation({
    mutationFn: (user: AdminUser) => api<{ password: string }>(`/admin/users/${user.id}/reset-password`, { method: 'POST' }),
    onSuccess: (data, user) => {
      setShownPassword({ login: user.login, password: data.password })
      refresh()
    },
  })

  const setBlocked = useMutation({
    mutationFn: ({ user, blocked }: { user: AdminUser; blocked: boolean }) =>
      api<void>(`/admin/users/${user.id}/${blocked ? 'block' : 'unblock'}`, { method: 'POST' }),
    onSuccess: (_data, { blocked }) => {
      toast.success(blocked ? 'Пользователь заблокирован' : 'Пользователь разблокирован')
      refresh()
    },
  })

  const askReset = async (user: AdminUser) => {
    const ok = await confirmAction({
      title: `Сбросить пароль для ${user.login}?`,
      message: 'Будет создан новый временный пароль, все сеансы пользователя завершатся.',
      confirmText: 'Сбросить',
      danger: true,
    })
    if (ok) resetPassword.mutate(user)
  }

  const askBlock = async (user: AdminUser) => {
    const blocking = !user.is_blocked
    const ok = await confirmAction({
      title: blocking ? `Заблокировать ${user.login}?` : `Разблокировать ${user.login}?`,
      message: blocking ? 'Пользователь не сможет войти, его сеансы будут завершены.' : 'Пользователь снова сможет войти.',
      confirmText: blocking ? 'Заблокировать' : 'Разблокировать',
      danger: blocking,
    })
    if (ok) setBlocked.mutate({ user, blocked: blocking })
  }

  return (
    <Page>
      <PageHeader
        title="Админка"
        subtitle="Пользователи и доступ"
        actions={
          <Button variant="primary" onClick={() => setCreating(true)}>
            Создать пользователя
          </Button>
        }
      />

      <div className="max-w-page">
        {isPending && <SkeletonRows />}
        {isError && <ErrorState message="Не удалось загрузить пользователей" onRetry={() => refetch()} />}
        {users && users.length === 0 && <EmptyState icon={<UsersIcon size={24} />} title="Пользователей нет" />}

        {users && users.length > 0 && (
          <div className="relative -mx-4 overflow-x-auto px-4 md:mx-0 md:px-0">
            <table className="w-full text-left whitespace-nowrap">
              <thead>
                <tr className="h-8 border-b border-line text-group text-fg-muted *:px-2 *:font-medium">
                  <th>Логин</th>
                  <th>Имя</th>
                  <th>Роль</th>
                  <th>Статус</th>
                  <th>Telegram</th>
                  <th>Последний вход</th>
                  <th>Создан</th>
                  <th>
                    <span className="sr-only">Действия</span>
                  </th>
                </tr>
              </thead>
              <tbody>
                {users.map((user) => (
                  <tr key={user.id} className="h-10 border-b border-line text-fg-muted transition-colors *:px-2 hover:bg-surface-hover">
                    <td className="font-medium text-fg">{user.login}</td>
                    <td className="max-w-40 truncate text-fg">{user.name}</td>
                    <td>
                      <Badge>{user.role === 'admin' ? 'Админ' : 'Пользователь'}</Badge>
                    </td>
                    <td>{user.is_blocked ? <Badge tone="danger">Заблокирован</Badge> : <Badge tone="success">Активен</Badge>}</td>
                    <td>{user.telegram_linked ? 'Подключён' : '—'}</td>
                    <td className="tabular-nums">{user.last_login_at ? formatDateTime(user.last_login_at, me.timezone) : 'Ни разу'}</td>
                    <td className="tabular-nums">{formatDateTime(user.created_at, me.timezone)}</td>
                    <td className="text-right">
                      <Menu
                        label={`Действия с пользователем ${user.login}`}
                        items={[
                          { label: 'Сбросить пароль', icon: <KeyIcon size={14} />, onSelect: () => askReset(user) },
                          ...(user.id === me.id
                            ? []
                            : [
                                {
                                  label: user.is_blocked ? 'Разблокировать' : 'Заблокировать',
                                  icon: <LockIcon size={14} />,
                                  danger: !user.is_blocked,
                                  onSelect: () => askBlock(user),
                                },
                              ]),
                        ]}
                      />
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>

      {creating && (
        <CreateUserModal
          onClose={() => setCreating(false)}
          onCreated={(created) => {
            setCreating(false)
            setShownPassword({ login: created.user.login, password: created.password })
            refresh()
          }}
        />
      )}

      {shownPassword && (
        <PasswordModal login={shownPassword.login} password={shownPassword.password} onClose={() => setShownPassword(null)} />
      )}
    </Page>
  )
}

function CreateUserModal({ onClose, onCreated }: { onClose: () => void; onCreated: (created: CreatedUser) => void }) {
  const [login, setLogin] = useState('')
  const [name, setName] = useState('')

  const mutation = useMutation({
    mutationFn: () => api<CreatedUser>('/admin/users', { method: 'POST', body: { login, name } }),
    onSuccess: onCreated,
  })

  const submit = (event: FormEvent) => {
    event.preventDefault()
    mutation.mutate()
  }

  return (
    <Modal title="Новый пользователь" onClose={onClose}>
      <form onSubmit={submit} className="space-y-4">
        <div>
          <label className="label" htmlFor="new-user-login">
            Логин
          </label>
          <input
            id="new-user-login"
            className="input"
            autoFocus
            autoCapitalize="none"
            maxLength={32}
            value={login}
            onChange={(event) => setLogin(event.target.value.toLowerCase())}
          />
          <p className="mt-1.5 text-meta text-fg-muted">3–32 символа: латинские буквы, цифры, _ . -</p>
        </div>
        <div>
          <label className="label" htmlFor="new-user-name">
            Имя
          </label>
          <input id="new-user-name" className="input" maxLength={100} value={name} onChange={(event) => setName(event.target.value)} />
        </div>
        <div className="flex justify-end gap-2">
          <Button onClick={onClose}>Отмена</Button>
          <Button type="submit" variant="primary" loading={mutation.isPending} disabled={login.trim().length < 3}>
            Создать
          </Button>
        </div>
      </form>
    </Modal>
  )
}

function PasswordModal({ login, password, onClose }: { login: string; password: string; onClose: () => void }) {
  const [copied, setCopied] = useState(false)

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(password)
      setCopied(true)
      window.setTimeout(() => setCopied(false), 2000)
    } catch {
      toast.error('Не удалось скопировать — выделите пароль вручную')
    }
  }

  return (
    <Modal title="Временный пароль" onClose={onClose}>
      <p className="text-body text-fg-muted">
        Передайте пользователю <span className="font-medium text-fg">{login}</span> этот пароль. Он показывается один раз — при первом
        входе пользователь задаст свой.
      </p>
      <div className="mt-4 flex items-center gap-2">
        <code className="input flex items-center font-mono text-code select-all">{password}</code>
        <Button onClick={copy}>{copied ? 'Скопировано' : 'Скопировать'}</Button>
      </div>
      <div className="mt-5 flex justify-end">
        <Button variant="primary" onClick={onClose}>
          Готово
        </Button>
      </div>
    </Modal>
  )
}
