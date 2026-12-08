import { PLAN_NAMES, type PlanId, type PlanLimits, type PlanUsage } from '../api/types'
import { pluralize } from './dates'

export type LimitKind = 'projects' | 'shared_projects' | 'open_tasks'

export function formatNumber(n: number) {
  return new Intl.NumberFormat('ru-RU').format(n).replace(/\s/g, ' ')
}

export function formatUntil(ymd: string) {
  const [y, m, d] = ymd.split('-')
  return `${d}.${m}.${y}`
}

export function remaining(limits: PlanLimits, usage: PlanUsage, kind: LimitKind): number | null {
  const max = limits[kind]
  if (max === null) return null
  return Math.max(0, max - usage[kind])
}

export function limitMessage(kind: LimitKind, plan: PlanId, max: number) {
  const n = formatNumber(max)
  const head = `Достигнут лимит уровня «${PLAN_NAMES[plan]}»: `
  if (kind === 'projects') {
    return `${head}${n} ${pluralize(max, 'активный проект', 'активных проекта', 'активных проектов')}. Заархивируйте ненужные или напишите администратору`
  }
  if (kind === 'shared_projects') {
    return `${head}${n} ${pluralize(max, 'общий проект', 'общих проекта', 'общих проектов')}. Заархивируйте ненужные или напишите администратору`
  }
  return `${head}${n} ${pluralize(max, 'открытая задача', 'открытые задачи', 'открытых задач')}. Завершите или удалите часть задач или напишите администратору`
}

export function memberLimitMessage(max: number) {
  return `В проекте уже ${formatNumber(max)} ${pluralize(max, 'участник', 'участника', 'участников')} — это лимит уровня владельца`
}
