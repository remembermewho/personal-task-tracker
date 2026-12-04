import { useState, type FormEvent } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { api, errorMessage } from '../api/client'
import { keys } from '../api/queries'
import { toast } from '../lib/toast'
import { AuthPage } from '../components/AuthPage'
import { Button } from '../components/Button'
import { FormError } from '../components/ui'
import { buttonClass } from '../lib/button'
import { MIN_PASSWORD_LENGTH, validateNewPassword } from '../lib/password'

export function ResetPasswordPage() {
  const [params] = useSearchParams()
  const code = params.get('code') ?? ''
  const [password, setPassword] = useState('')
  const [repeat, setRepeat] = useState('')
  const [error, setError] = useState<string | null>(null)
  const navigate = useNavigate()
  const queryClient = useQueryClient()

  const mutation = useMutation({
    mutationFn: () =>
      api<void>('/auth/reset-password', { method: 'POST', body: { code, new_password: password }, silentAuth: true }),
    meta: { silent: true },
    onSuccess: () => {
      queryClient.clear()
      queryClient.setQueryData(keys.me, null)
      toast.success('Пароль изменён. Войдите с новым паролем')
      navigate('/login', { replace: true })
    },
    onError: (err) => setError(errorMessage(err)),
  })

  if (!code) {
    return (
      <AuthPage title="Сброс пароля">
        <p className="text-body">Ссылка неполная. Запросите новую на странице входа.</p>
        <Link to="/login" className={`mt-4 w-full ${buttonClass()}`}>
          На страницу входа
        </Link>
      </AuthPage>
    )
  }

  const submit = (event: FormEvent) => {
    event.preventDefault()
    const problem = validateNewPassword(password, repeat)
    setError(problem)
    if (!problem) mutation.mutate()
  }

  return (
    <AuthPage title="Сброс пароля" subtitle="Придумайте новый пароль">
      <form onSubmit={submit} className="space-y-4">
        <div>
          <label className="label" htmlFor="reset-password">
            Новый пароль
          </label>
          <input
            id="reset-password"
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
          <label className="label" htmlFor="reset-repeat">
            Повторите пароль
          </label>
          <input
            id="reset-repeat"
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
        <Link to="/login" className="block text-center text-fixed text-fg-muted hover:text-fg">
          Вернуться ко входу
        </Link>
      </form>
    </AuthPage>
  )
}
