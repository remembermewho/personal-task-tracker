import { useState, type FormEvent } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, errorMessage } from '../api/client'
import { invalidateTaskData, keys, useCurrentUser, useInvite, useMembers } from '../api/queries'
import type { ActiveInvite, Member, Project } from '../api/types'
import { confirmAction } from '../lib/confirm'
import { pluralize } from '../lib/dates'
import { formatNumber, memberLimitMessage } from '../lib/plans'
import { toast } from '../lib/toast'
import { Button, IconButton } from './Button'
import { CloseIcon } from './icons'
import { Modal } from './Modal'
import { Avatar, Badge, SkeletonRows } from './ui'

function memberName(member: Member) {
  return member.name || 'Без имени'
}

function formatExpiry(iso: string) {
  const date = new Date(iso)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${pad(date.getDate())}.${pad(date.getMonth() + 1)}.${date.getFullYear()}`
}

export function MembersDialog({ project, onClose, onLeave }: { project: Project; onClose: () => void; onLeave: () => void }) {
  const me = useCurrentUser()
  const { data: members, isPending } = useMembers(project.id)
  const queryClient = useQueryClient()
  const owner = project.role === 'owner'

  const remove = useMutation({
    mutationFn: (userId: number) => api<void>(`/projects/${project.id}/members/${userId}`, { method: 'DELETE' }),
    onSuccess: () => {
      invalidateTaskData(queryClient)
      toast.success('Участник удалён из проекта')
    },
  })

  const askRemove = async (member: Member) => {
    const ok = await confirmAction({
      title: `Удалить ${memberName(member)} из проекта?`,
      message: 'Его задачи останутся в проекте без исполнителя, его напоминания по проекту удалятся. Доступ к проекту пропадёт сразу.',
      confirmText: 'Удалить',
      danger: true,
    })
    if (ok) remove.mutate(member.user_id)
  }

  return (
    <Modal title="Участники" onClose={onClose}>
      {isPending && <SkeletonRows />}
      {members && (
        <p className="mb-1 text-group text-fg-muted tabular-nums">
          {`${members.length} из ${formatNumber(project.member_limit)} ${pluralize(project.member_limit, 'участника', 'участников', 'участников')}`}
        </p>
      )}
      {members && (
        <ul className="-mx-2">
          {members.map((member) => (
            <li key={member.user_id} className="flex h-11 items-center gap-2.5 rounded-md px-2">
              <Avatar name={memberName(member)} large decorative />
              <span className="min-w-0 flex-1 truncate text-body">
                {memberName(member)}
                {member.user_id === me.id && <span className="text-fg-muted"> (вы)</span>}
              </span>
              <Badge>{member.role === 'owner' ? 'Владелец' : 'Участник'}</Badge>
              {owner && member.role !== 'owner' && (
                <IconButton label={`Удалить ${memberName(member)} из проекта`} onClick={() => askRemove(member)} disabled={remove.isPending}>
                  <CloseIcon size={14} />
                </IconButton>
              )}
            </li>
          ))}
        </ul>
      )}

      {owner ? (
        <>
          <AddByLogin project={project} full={(members?.length ?? 0) >= project.member_limit} />
          <InviteBlock project={project} />
        </>
      ) : (
        <div className="mt-5 border-t border-line pt-4">
          <Button variant="ghost-danger" className="-ml-2" onClick={onLeave}>
            Покинуть проект
          </Button>
        </div>
      )}
    </Modal>
  )
}

function AddByLogin({ project, full }: { project: Project; full: boolean }) {
  const queryClient = useQueryClient()
  const [login, setLogin] = useState('')
  const [error, setError] = useState<string | null>(null)

  const add = useMutation({
    mutationFn: (value: string) => api<Member>(`/projects/${project.id}/members`, { method: 'POST', body: { login: value } }),
    meta: { silent: true },
    onSuccess: (member) => {
      setLogin('')
      setError(null)
      invalidateTaskData(queryClient)
      toast.success(`${memberName(member)} теперь в проекте`)
    },
    onError: (err) => setError(errorMessage(err)),
  })

  const submit = (event: FormEvent) => {
    event.preventDefault()
    const value = login.trim()
    if (!value || add.isPending) return
    add.mutate(value)
  }

  return (
    <section className="mt-5 border-t border-line pt-4">
      <h3 className="mb-2 text-group font-medium text-fg-muted">Добавить по логину</h3>
      <form onSubmit={submit} className="flex gap-2">
        <input
          aria-label="Логин"
          aria-invalid={error ? true : undefined}
          aria-describedby={error ? 'add-member-error' : undefined}
          className="input min-w-0 flex-1"
          placeholder="Логин"
          autoComplete="off"
          autoCapitalize="none"
          spellCheck={false}
          maxLength={32}
          value={login}
          onChange={(event) => {
            setLogin(event.target.value)
            setError(null)
          }}
        />
        <Button type="submit" loading={add.isPending} disabled={!login.trim() || full}>
          Добавить
        </Button>
      </form>
      {(error || full) && (
        <p id="add-member-error" role="alert" className="mt-1.5 text-group text-danger-text">
          {error ?? memberLimitMessage(project.member_limit)}
        </p>
      )}
    </section>
  )
}

function InviteBlock({ project }: { project: Project }) {
  const queryClient = useQueryClient()
  const { data: invite, isPending } = useInvite(project.id, true)
  const { data: url } = useQuery({ queryKey: keys.inviteURL(project.id), queryFn: () => null as string | null, enabled: false })

  const create = useMutation({
    mutationFn: () => api<ActiveInvite>(`/projects/${project.id}/invite`, { method: 'POST' }),
    onSuccess: (data) => {
      queryClient.setQueryData(keys.invite(project.id), { invite: data.invite })
      queryClient.setQueryData(keys.inviteURL(project.id), data.url ?? null)
    },
  })

  const revoke = useMutation({
    mutationFn: () => api<void>(`/projects/${project.id}/invite`, { method: 'DELETE' }),
    onSuccess: () => {
      queryClient.setQueryData(keys.invite(project.id), { invite: null })
      queryClient.setQueryData(keys.inviteURL(project.id), null)
      toast.success('Ссылка отключена')
    },
  })

  const copy = async () => {
    if (!url) return
    try {
      await navigator.clipboard.writeText(url)
      toast.success('Ссылка скопирована')
    } catch {
      toast.error('Не удалось скопировать, выделите ссылку вручную')
    }
  }

  const active = invite?.invite ?? null
  const shownURL = active ? url : null

  return (
    <section className="mt-5 border-t border-line pt-4">
      <h3 className="mb-2 text-group font-medium text-fg-muted">Ссылка-приглашение</h3>
      {isPending ? (
        <SkeletonRows />
      ) : active ? (
        <>
          {shownURL ? (
            <div className="flex gap-2">
              <input
                aria-label="Ссылка-приглашение"
                readOnly
                className="input min-w-0 flex-1 text-meta"
                value={shownURL}
                onFocus={(event) => event.currentTarget.select()}
              />
              <Button variant="primary" onClick={copy}>
                Скопировать
              </Button>
            </div>
          ) : (
            <p className="text-fixed text-fg-muted">Ссылка уже создана. Скопировать её можно только сразу после создания, при необходимости создайте новую.</p>
          )}
          <p className="mt-1.5 text-group text-fg-muted">
            Действует до {formatExpiry(active.expires_at)}. Пользоваться ей можно много раз.
          </p>
          <div className="mt-3 flex flex-wrap gap-2">
            <Button size="sm" onClick={() => create.mutate()} loading={create.isPending}>
              Новая ссылка
            </Button>
            <Button size="sm" variant="ghost-danger" onClick={() => revoke.mutate()} loading={revoke.isPending}>
              Отключить ссылку
            </Button>
          </div>
        </>
      ) : (
        <>
          <p className="mb-3 text-fixed text-fg-muted">По ссылке в проект может вступить любой, у кого есть аккаунт. Ссылка действует 7 дней.</p>
          <Button onClick={() => create.mutate()} loading={create.isPending}>
            Создать ссылку
          </Button>
        </>
      )}
    </section>
  )
}
