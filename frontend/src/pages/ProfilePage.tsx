import { useEffect, useState, type FormEvent, type ReactNode } from 'react'
import { useNavigate } from 'react-router'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { api, errorMessage } from '../api/client'
import { keys, useCurrentUser, useMe } from '../api/queries'
import type { Me } from '../api/types'
import { confirmAction } from '../lib/confirm'
import { toast } from '../lib/toast'
import { MIN_PASSWORD_LENGTH, validateNewPassword } from '../lib/password'
import { AppearanceSection } from '../components/AppearanceSection'
import { Button } from '../components/Button'
import { DataSection } from '../components/ExportDialog'
import { PlanSection } from '../components/PlanSection'
import { TimeField } from '../components/DateField'
import { SettingsSection } from '../components/SettingsSection'
import { FormError, Page, PageHeader, Toggle } from '../components/ui'
import { TimezoneSelect } from '../components/TimezoneSelect'

export function ProfilePage() {
  const me = useCurrentUser()
  return (
    <Page>
      <PageHeader title="Личный кабинет" subtitle={`Логин: ${me.login}`} />
      <div className="max-w-page">
        <PlanSection me={me} />
        <ProfileForm me={me} />
        <AppearanceSection me={me} />
        <TelegramSection me={me} />
        <PasswordForm />
        <SessionsSection />
        <DataSection />
      </div>
    </Page>
  )
}

function ProfileForm({ me }: { me: Me }) {
  const [name, setName] = useState(me.name)
  const [timezone, setTimezone] = useState(me.timezone)
  const [digestEnabled, setDigestEnabled] = useState(me.digest_enabled)
  const [digestTime, setDigestTime] = useState(me.digest_time)
  const [timeInvalid, setTimeInvalid] = useState(false)
  const queryClient = useQueryClient()

  const mutation = useMutation({
    mutationFn: () =>
      api<Me>('/profile', {
        method: 'PATCH',
        body: { name, timezone, digest_enabled: digestEnabled, digest_time: digestTime },
      }),
    onSuccess: (updated) => {
      queryClient.setQueryData(keys.me, updated)
      queryClient.invalidateQueries({ queryKey: keys.today })
      toast.success('Настройки сохранены')
    },
  })

  const dirty =
    name !== me.name || timezone !== me.timezone || digestEnabled !== me.digest_enabled || digestTime !== me.digest_time

  const submit = (event: FormEvent) => {
    event.preventDefault()
    mutation.mutate()
  }

  return (
    <SettingsSection title="Профиль">
      <form onSubmit={submit} className="space-y-4">
        <div>
          <label className="label" htmlFor="profile-name">
            Имя
          </label>
          <input id="profile-name" className="input" maxLength={100} value={name} onChange={(event) => setName(event.target.value)} />
        </div>
        <div>
          <span className="label">Часовой пояс</span>
          <TimezoneSelect value={timezone} onChange={setTimezone} />
        </div>
        <div className="flex items-center justify-between gap-3">
          <div>
            <div className="font-medium">Утренний дайджест</div>
            <div className="text-meta text-fg-muted">Список задач на день в Telegram</div>
          </div>
          <Toggle checked={digestEnabled} onChange={setDigestEnabled} label="Утренний дайджест" />
        </div>
        {digestEnabled && (
          <div>
            <label className="label" htmlFor="digest-time">
              Время
            </label>
            <TimeField id="digest-time" label="Время" value={digestTime} onChange={setDigestTime} className="w-28" onErrorChange={setTimeInvalid} />
          </div>
        )}
        <Button type="submit" variant="primary" loading={mutation.isPending} disabled={!dirty || !digestTime || timeInvalid}>
          Сохранить
        </Button>
      </form>
    </SettingsSection>
  )
}

const LINK_POLL_INTERVAL = 3000
const LINK_POLL_LIMIT = 15 * 60 * 1000

function TelegramSection({ me }: { me: Me }) {
  const queryClient = useQueryClient()
  const { refetch } = useMe()
  const [pollUntil, setPollUntil] = useState<number | null>(null)
  const [linkUrl, setLinkUrl] = useState<string | null>(null)

  useEffect(() => {
    if (pollUntil === null) return
    const timer = window.setInterval(async () => {
      if (Date.now() > pollUntil) {
        setPollUntil(null)
        setLinkUrl(null)
        return
      }
      const result = await refetch()
      if (result.data?.telegram.linked) {
        setPollUntil(null)
        setLinkUrl(null)
        toast.success('Telegram подключён')
      }
    }, LINK_POLL_INTERVAL)
    return () => window.clearInterval(timer)
  }, [pollUntil, refetch])

  const connect = useMutation({
    mutationFn: () => api<{ url: string; expires_at: string }>('/telegram/link', { method: 'POST' }),
  })

  const disconnect = useMutation({
    mutationFn: () => api<void>('/telegram/link', { method: 'DELETE' }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: keys.me })
      toast.success('Telegram отключён')
    },
  })

  const startConnect = () => {
    const popup = window.open('', '_blank')
    connect.mutate(undefined, {
      onSuccess: (data) => {
        setLinkUrl(data.url)
        setPollUntil(Date.now() + LINK_POLL_LIMIT)
        if (popup) {
          popup.location.href = data.url
        }
      },
      onError: () => popup?.close(),
    })
  }

  const askDisconnect = async () => {
    const ok = await confirmAction({
      title: 'Отключить Telegram?',
      message: 'Напоминания и дайджест перестанут приходить в бот.',
      confirmText: 'Отключить',
      danger: true,
    })
    if (ok) disconnect.mutate()
  }

  const description = 'Напоминания, утренний дайджест и быстрое добавление задач.'

  if (me.telegram.linked) {
    return (
      <SettingsSection title="Telegram" description={description}>
        <div className="flex flex-wrap items-center justify-between gap-3">
          <TelegramState tone="bg-success">Подключён{me.telegram.username ? `: @${me.telegram.username}` : ''}</TelegramState>
          <Button onClick={askDisconnect} loading={disconnect.isPending}>
            Отключить
          </Button>
        </div>
        <NotifyToggles me={me} />
      </SettingsSection>
    )
  }

  if (!me.telegram.available) {
    return (
      <SettingsSection title="Telegram" description={description}>
        <TelegramState tone="bg-fg-subtle">Бот пока не настроен на сервере.</TelegramState>
        <NotifyToggles me={me} />
      </SettingsSection>
    )
  }

  return (
    <SettingsSection title="Telegram" description={description}>
      <div className="flex flex-wrap items-center justify-between gap-3">
        {pollUntil === null ? (
          <TelegramState tone="bg-fg-subtle">Не подключён</TelegramState>
        ) : (
          <TelegramState tone="bg-accent animate-shimmer">
            Нажмите «Start» в боте — страница обновится сама.
            {linkUrl && (
              <>
                {' '}
                Если бот не открылся,{' '}
                <a href={linkUrl} target="_blank" rel="noreferrer" className="text-accent-text underline-offset-4 hover:underline">
                  откройте ссылку
                </a>
                .
              </>
            )}
          </TelegramState>
        )}
        <Button onClick={startConnect} loading={connect.isPending}>
          Подключить Telegram
        </Button>
      </div>
      <NotifyToggles me={me} />
    </SettingsSection>
  )
}

function NotifyToggles({ me }: { me: Me }) {
  const queryClient = useQueryClient()
  const save = useMutation({
    mutationFn: (body: Partial<Pick<Me, 'notify_assigned' | 'notify_done'>>) => api<Me>('/profile', { method: 'PATCH', body }),
    onMutate: (body) => {
      const previous = queryClient.getQueryData<Me>(keys.me)
      if (previous) queryClient.setQueryData(keys.me, { ...previous, ...body })
      return { previous }
    },
    onError: (_error, _body, context) => {
      if (context?.previous) queryClient.setQueryData(keys.me, context.previous)
    },
    onSuccess: (updated) => queryClient.setQueryData(keys.me, updated),
  })

  const rows = [
    { key: 'notify_assigned' as const, label: 'Сообщать, когда мне назначают задачу' },
    { key: 'notify_done' as const, label: 'Сообщать, когда мою задачу выполнили' },
  ]

  return (
    <div className="mt-5 space-y-3 border-t border-line pt-4">
      <p className="text-group font-medium text-fg-muted">Общие проекты</p>
      {rows.map((row) => (
        <div key={row.key} className="flex items-center justify-between gap-3">
          <span>{row.label}</span>
          <Toggle checked={me[row.key]} onChange={(value) => save.mutate({ [row.key]: value })} label={row.label} />
        </div>
      ))}
    </div>
  )
}

function TelegramState({ tone, children }: { tone: string; children: ReactNode }) {
  return (
    <div className="flex min-w-0 items-baseline gap-2">
      <span aria-hidden className={`h-2 w-2 shrink-0 rounded-full ${tone}`} />
      <p>{children}</p>
    </div>
  )
}

function PasswordForm() {
  const [current, setCurrent] = useState('')
  const [password, setPassword] = useState('')
  const [repeat, setRepeat] = useState('')
  const [error, setError] = useState<string | null>(null)
  const queryClient = useQueryClient()

  const mutation = useMutation({
    mutationFn: () =>
      api<Me>('/auth/change-password', { method: 'POST', body: { current_password: current, new_password: password } }),
    meta: { silent: true },
    onSuccess: (me) => {
      queryClient.setQueryData(keys.me, me)
      setCurrent('')
      setPassword('')
      setRepeat('')
      toast.success('Пароль изменён. Другие устройства вышли из аккаунта')
    },
    onError: (err) => setError(errorMessage(err)),
  })

  const submit = (event: FormEvent) => {
    event.preventDefault()
    const problem = validateNewPassword(password, repeat)
    setError(problem)
    if (!problem) mutation.mutate()
  }

  return (
    <SettingsSection title="Смена пароля">
      <form onSubmit={submit} className="space-y-4">
        <div>
          <label className="label" htmlFor="current-password">
            Текущий пароль
          </label>
          <input
            id="current-password"
            type="password"
            className="input"
            autoComplete="current-password"
            value={current}
            onChange={(event) => setCurrent(event.target.value)}
          />
        </div>
        <div>
          <label className="label" htmlFor="profile-new-password">
            Новый пароль
          </label>
          <input
            id="profile-new-password"
            type="password"
            className="input"
            autoComplete="new-password"
            value={password}
            onChange={(event) => setPassword(event.target.value)}
          />
          <p className="mt-1.5 text-meta text-fg-muted">Минимум {MIN_PASSWORD_LENGTH} символов</p>
        </div>
        <div>
          <label className="label" htmlFor="profile-repeat-password">
            Повторите пароль
          </label>
          <input
            id="profile-repeat-password"
            type="password"
            className="input"
            autoComplete="new-password"
            value={repeat}
            onChange={(event) => setRepeat(event.target.value)}
          />
        </div>
        <FormError message={error} />
        <Button type="submit" variant="primary" loading={mutation.isPending} disabled={!current || !password}>
          Сменить пароль
        </Button>
      </form>
    </SettingsSection>
  )
}

function SessionsSection() {
  const queryClient = useQueryClient()
  const navigate = useNavigate()

  const logoutAll = useMutation({
    mutationFn: () => api<void>('/auth/logout-all', { method: 'POST' }),
    onSuccess: () => toast.success('Все остальные устройства вышли из аккаунта'),
  })

  const logout = useMutation({
    mutationFn: () => api<void>('/auth/logout', { method: 'POST' }),
    onSettled: () => {
      queryClient.clear()
      queryClient.setQueryData(keys.me, null)
      navigate('/login', { replace: true })
    },
  })

  const askLogoutAll = async () => {
    const ok = await confirmAction({
      title: 'Выйти со всех устройств?',
      message: 'Все сеансы, кроме текущего, будут завершены.',
      confirmText: 'Выйти',
    })
    if (ok) logoutAll.mutate()
  }

  return (
    <SettingsSection title="Сеансы" description="Если вы входили с чужого устройства — завершите остальные сеансы.">
      <div className="flex flex-wrap gap-2">
        <Button onClick={askLogoutAll} loading={logoutAll.isPending}>
          Выйти со всех устройств
        </Button>
        <Button variant="ghost" onClick={() => logout.mutate()}>
          Выйти
        </Button>
      </div>
    </SettingsSection>
  )
}
