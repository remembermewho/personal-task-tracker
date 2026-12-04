import { useState, type FormEvent } from 'react'
import { useLocation, useNavigate } from 'react-router'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { api, errorMessage } from '../api/client'
import { keys } from '../api/queries'
import type { Me } from '../api/types'
import { AuthPage } from '../components/AuthPage'
import { Button } from '../components/Button'
import { PasswordInput } from '../components/PasswordInput'
import { FormError } from '../components/ui'

export function LoginPage() {
  const [mode, setMode] = useState<'login' | 'forgot'>('login')
  return mode === 'login' ? <LoginForm onForgot={() => setMode('forgot')} /> : <ForgotForm onBack={() => setMode('login')} />
}

function LoginForm({ onForgot }: { onForgot: () => void }) {
  const [login, setLogin] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState<string | null>(null)
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const location = useLocation()
  const from = (location.state as { from?: string } | null)?.from

  const mutation = useMutation({
    mutationFn: (cleanLogin: string) =>
      api<Me>('/auth/login', { method: 'POST', body: { login: cleanLogin, password }, silentAuth: true }),
    meta: { silent: true },
    onSuccess: (me) => {
      queryClient.setQueryData(keys.me, me)
      if (me.must_change_password) {
        navigate('/change-password', { replace: true })
      } else {
        navigate(from && from !== '/login' ? from : '/', { replace: true })
      }
    },
    onError: (err) => setError(errorMessage(err)),
  })

  const submit = (event: FormEvent) => {
    event.preventDefault()
    const cleanLogin = login.replace(/[\s\p{Cf}]/gu, '').toLowerCase()
    if (!/^[a-z0-9_.-]+$/.test(cleanLogin)) {
      setError('Логин пишется латинскими буквами. Проверьте раскладку клавиатуры')
      return
    }
    setError(null)
    mutation.mutate(cleanLogin)
  }

  return (
    <AuthPage title="Вход" subtitle="Личный трекер задач">
      <form onSubmit={submit} className="space-y-4">
        <div>
          <label className="label" htmlFor="login">
            Логин
          </label>
          <input
            id="login"
            className="input"
            autoComplete="username"
            autoCapitalize="none"
            autoFocus
            value={login}
            onChange={(event) => setLogin(event.target.value)}
          />
        </div>
        <div>
          <label className="label" htmlFor="password">
            Пароль
          </label>
          <PasswordInput
            id="password"
            autoComplete="current-password"
            value={password}
            onChange={(event) => setPassword(event.target.value)}
          />
        </div>
        <FormError message={error} />
        <Button type="submit" variant="primary" className="w-full" loading={mutation.isPending} disabled={!login || !password}>
          {mutation.isPending ? 'Входим…' : 'Войти'}
        </Button>
        <Button variant="ghost" className="w-full" onClick={onForgot}>
          Забыл пароль
        </Button>
      </form>
    </AuthPage>
  )
}

function ForgotForm({ onBack }: { onBack: () => void }) {
  const [login, setLogin] = useState('')
  const [message, setMessage] = useState<string | null>(null)

  const mutation = useMutation({
    mutationFn: () => api<{ message: string }>('/auth/forgot-password', { method: 'POST', body: { login }, silentAuth: true }),
    onSuccess: (data) => setMessage(data.message),
  })

  const submit = (event: FormEvent) => {
    event.preventDefault()
    mutation.mutate()
  }

  return (
    <AuthPage title="Восстановление пароля" subtitle="Ссылка для сброса придёт в Telegram-бот">
      {message ? (
        <div className="space-y-4">
          <p className="rounded-md border border-border bg-surface px-2.5 py-2 text-fixed">{message}</p>
          <p className="text-fixed text-fg-muted">Если Telegram не подключён, попросите администратора сбросить пароль.</p>
          <Button className="w-full" onClick={onBack}>
            Вернуться ко входу
          </Button>
        </div>
      ) : (
        <form onSubmit={submit} className="space-y-4">
          <div>
            <label className="label" htmlFor="forgot-login">
              Логин
            </label>
            <input
              id="forgot-login"
              className="input"
              autoCapitalize="none"
              autoFocus
              value={login}
              onChange={(event) => setLogin(event.target.value)}
            />
          </div>
          <Button type="submit" variant="primary" className="w-full" loading={mutation.isPending} disabled={!login.trim()}>
          Отправить ссылку
        </Button>
          <Button variant="ghost" className="w-full" onClick={onBack}>
          Назад
        </Button>
        </form>
      )}
    </AuthPage>
  )
}
