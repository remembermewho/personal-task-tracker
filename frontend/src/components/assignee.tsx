import type { Member } from '../api/types'
import { UserIcon } from './icons'
import type { SelectOption } from './Select'
import { Avatar } from './ui'

export const NO_ASSIGNEE = 0

export function memberLabel(member: Member, meId: number) {
  if (member.user_id === meId) return 'Я'
  return member.name || 'Без имени'
}

function sorted(members: Member[], meId: number) {
  return [...members].sort((a, b) => Number(b.user_id === meId) - Number(a.user_id === meId))
}

export function assigneeOptions(members: Member[] | undefined, meId: number): SelectOption<number>[] {
  return [
    { value: NO_ASSIGNEE, label: 'Без исполнителя', icon: <UserIcon size={14} className="text-fg-subtle" /> },
    ...sorted(members ?? [], meId).map((member) => ({
      value: member.user_id,
      label: memberLabel(member, meId),
      icon: <Avatar name={member.name || 'Без имени'} decorative />,
    })),
  ]
}

export function assigneeFilterOptions(members: Member[] | undefined, meId: number): SelectOption<string>[] {
  return [
    { value: 'all', label: 'Все исполнители' },
    { value: 'me', label: 'Мои' },
    { value: 'none', label: 'Без исполнителя' },
    ...sorted(members ?? [], meId)
      .filter((member) => member.user_id !== meId)
      .map((member) => ({ value: String(member.user_id), label: member.name || 'Без имени', icon: <Avatar name={member.name || 'Без имени'} decorative /> })),
  ]
}

export function matchesAssignee(filter: string, assigneeId: number | null, meId: number) {
  if (filter === 'all') return true
  if (filter === 'me') return assigneeId === meId
  if (filter === 'none') return assigneeId === null
  return assigneeId === Number(filter)
}
