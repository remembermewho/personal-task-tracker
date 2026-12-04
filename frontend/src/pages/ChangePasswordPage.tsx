import { useState, type FormEvent } from 'react'
import { Navigate, useNavigate } from 'react-router'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { api, errorMessage } from '../api/client'
import { keys, useMe } from '../api/queries'
import type { Me } from '../api/types'
import { MIN_PASSWORD_LENGTH, validateNewPassword } from '../lib/password'
import { AuthPage } from '../components/AuthPage'
import { Button } from '../components/Button'
import { FormError } from '../components/ui'

export function ChangePasswordPage() {
  const { data: me } = useMe()
  const [password, setPassword] = useState('')
  const [repeat, setRepeat] = useState('')
  const [error, setError] = useState<string | null>(null)
  const queryClient = useQueryClient()
  const navigate = useNavigate()

  const mutation = useMutation({
    mutationFn: () => api<Me>('/auth/change-password', { method: 'POST', body: { new_password: password } }),
    meta: { silent: true },
    onSuccess: (updated) => {
      queryClient.setQueryData(keys.me, updated)
      navigate('/', { replace: true })
    },
    onError: (err) => setError(errorMessage(err)),
  })

  const logout = useMutation({
    mutationFn: () => api<void>('/auth/logout', { method: 'POST' }),
    onSettled: () => {
      queryClient.clear()
      queryClient.setQueryData(keys.me, null)
      navigate('/login', { replace: true })
    },
  })

  if (me && !me.must_change_password) {
    return <Navigate to="/" replace />
  }

  const submit = (event: FormEvent) => {
    event.preventDefault()
    const problem = validateNewPassword(password, repeat)
    setError(problem)
    if (!problem) mutation.mutate()
  }

  return (
    <AuthPage title="Смените временный пароль" subtitle="Придумайте собственный пароль, чтобы продолжить">
      <form onSubmit={submit} className="space-y-4">
        <div>
          <label className="label" htmlFor="new-password">
            Новый пароль
          </label>
          <input
            id="new-password"
            type="password"
            className="input"
            autoComplete="new-password"
            autoFocus
            value={password}
            onChange={(event) => setPassword(event.target.value)}
          />
          <p className="mt-1.5 text-meta text-fg-muted">Минимум {MIN_PASSWORD_LENGTH} символов</p>
        </div>
        <div>
          <label className="label" htmlFor="repeat-password">
            Повторите пароль
          </label>
          <input
            id="repeat-password"
            type="password"
            className="input"
            autoComplete="new-password"
            value={repeat}
            onChange={(event) => setRepeat(event.target.value)}
          />
        </div>
        <FormError message={error} />
        <Button type="submit" variant="primary" className="w-full" loading={mutation.isPending}>
          Сохранить пароль
        </Button>
        <Button variant="ghost" className="w-full" onClick={() => logout.mutate()}>
          Выйти
        </Button>
      </form>
    </AuthPage>
  )
}
