import { Navigate, useNavigate, useParams } from 'react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, ApiError } from '../api/client'
import { invalidateTaskData } from '../api/queries'
import type { InviteInfo } from '../api/types'
import { Button } from '../components/Button'
import { AlertIcon, UsersIcon } from '../components/icons'
import { EmptyState, ErrorState, FullScreenSpinner, Page } from '../components/ui'
import { toast } from '../lib/toast'

export function InvitePage() {
  const { token = '' } = useParams()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const { data: info, error, isPending, refetch } = useQuery({
    queryKey: ['invite-info', token],
    queryFn: () => api<InviteInfo>(`/invites/${encodeURIComponent(token)}`),
    retry: false,
    meta: { silent: true },
  })

  const join = useMutation({
    mutationFn: () => api<InviteInfo>(`/invites/${encodeURIComponent(token)}/accept`, { method: 'POST' }),
    meta: { silent: true },
    onSuccess: async (joined) => {
      await invalidateTaskData(queryClient)
      toast.success(`Вы в проекте «${joined.project_name}»`)
      navigate(`/projects/${joined.project_id}`, { replace: true })
    },
    onError: () => refetch(),
  })

  if (isPending) {
    return <FullScreenSpinner />
  }

  const invalid = (error instanceof ApiError && error.status === 404) || (join.error instanceof ApiError && join.error.status === 404)
  if (invalid) {
    return (
      <Page>
        <EmptyState
          icon={<AlertIcon size={24} />}
          title="Ссылка недействительна"
          hint="Попросите новую у владельца проекта."
          action={<Button onClick={() => navigate('/', { replace: true })}>На главную</Button>}
        />
      </Page>
    )
  }

  if (error || !info) {
    return (
      <Page>
        <ErrorState message="Не удалось открыть приглашение" onRetry={() => refetch()} />
      </Page>
    )
  }

  if (info.is_member) {
    return <Navigate to={`/projects/${info.project_id}`} replace />
  }

  return (
    <Page>
      <EmptyState
        icon={<UsersIcon size={24} />}
        title={`${info.owner_name || 'Владелец'} приглашает вас в проект «${info.project_name}»`}
        hint={join.error ? join.error.message : 'Вы увидите все задачи проекта, вам можно будет назначать задачи. Ваши личные проекты останутся видны только вам.'}
        action={
          <div className="flex justify-center gap-2">
            <Button onClick={() => navigate('/', { replace: true })}>Отмена</Button>
            <Button variant="primary" loading={join.isPending} onClick={() => join.mutate()}>
              Вступить
            </Button>
          </div>
        }
      />
    </Page>
  )
}
