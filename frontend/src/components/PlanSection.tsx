import { useState } from 'react'
import { usePlans } from '../api/queries'
import { PLAN_NAMES, type Me, type PlanId, type PlanLimits } from '../api/types'
import { formatNumber, formatUntil, type LimitKind } from '../lib/plans'
import { Modal } from './Modal'
import { SettingsSection } from './SettingsSection'
import { Badge, SkeletonRows } from './ui'

const usageRows: { kind: LimitKind; label: string }[] = [
  { kind: 'projects', label: 'Активные проекты' },
  { kind: 'shared_projects', label: 'Общие проекты' },
  { kind: 'open_tasks', label: 'Открытые задачи' },
]

function barTone(percent: number) {
  if (percent >= 100) return 'bg-danger'
  if (percent >= 80) return 'bg-accent'
  return 'bg-success'
}

export function PlanBadge({ plan }: { plan: PlanId }) {
  return <Badge tone={plan === 'basic' ? 'muted' : 'success'}>{PLAN_NAMES[plan]}</Badge>
}

export function PlanSection({ me }: { me: Me }) {
  const [comparing, setComparing] = useState(false)
  return (
    <SettingsSection title="Уровень" description="Чтобы повысить уровень, напишите администратору">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
        <PlanBadge plan={me.plan} />
        <span className="text-fixed text-fg-muted tabular-nums">
          {me.plan_until ? `Действует до ${formatUntil(me.plan_until)}` : 'Бессрочно'}
        </span>
      </div>
      <dl className="mt-4 space-y-3">
        {usageRows.map((row) => {
          const used = me.usage[row.kind]
          const max = me.limits[row.kind]
          const percent = max ? Math.min(100, Math.round((used / max) * 100)) : 0
          return (
            <div key={row.kind}>
              <div className="flex items-baseline justify-between gap-3">
                <dt>{row.label}</dt>
                <dd className="text-fixed text-fg-muted tabular-nums">
                  {max === null ? formatNumber(used) : `${formatNumber(used)} из ${formatNumber(max)}`}
                </dd>
              </div>
              {max !== null && (
                <div
                  role="progressbar"
                  aria-label={row.label}
                  aria-valuemin={0}
                  aria-valuemax={max}
                  aria-valuenow={used}
                  className="mt-1.5 h-1 overflow-hidden rounded-full bg-surface-active"
                >
                  <div className={`h-full rounded-full transition-[width] ${barTone(percent)}`} style={{ width: `${percent}%` }} />
                </div>
              )}
            </div>
          )
        })}
      </dl>
      <button
        type="button"
        className="-ml-1 mt-4 rounded-sm px-1 text-fixed font-medium text-accent-text underline-offset-4 hover:underline"
        onClick={() => setComparing(true)}
      >
        Сравнить уровни
      </button>
      {comparing && <ComparePlansModal current={me.plan} onClose={() => setComparing(false)} />}
    </SettingsSection>
  )
}

const compareRows: { key: keyof PlanLimits; label: string }[] = [
  { key: 'projects', label: 'Активные проекты' },
  { key: 'shared_projects', label: 'Свои общие проекты' },
  { key: 'members', label: 'Участников в общем проекте (с владельцем)' },
  { key: 'open_tasks', label: 'Открытые задачи' },
]

export function ComparePlansModal({ current, onClose }: { current?: PlanId; onClose: () => void }) {
  const { data: plans, isPending } = usePlans()
  return (
    <Modal title="Уровни" onClose={onClose}>
      {isPending && <SkeletonRows />}
      {plans && (
        <div className="-mx-1 overflow-x-auto px-1">
          <table className="w-full text-left text-meta">
            <thead>
              <tr className="border-b border-line align-bottom">
                <th className="py-2 pr-3 font-normal">
                  <span className="sr-only">Лимит</span>
                </th>
                {plans.map((plan) => (
                  <th
                    key={plan.id}
                    scope="col"
                    className={`px-2 py-2 text-right font-semibold ${plan.id === current ? 'rounded-t-md bg-surface-hover' : ''}`}
                  >
                    {plan.name}
                    {plan.id === current && <span className="block text-tiny font-normal text-fg-muted">ваш уровень</span>}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {compareRows.map((row) => (
                <tr key={row.key} className="border-b border-line last:border-0">
                  <th scope="row" className="py-2.5 pr-3 font-normal text-fg-muted">
                    {row.label}
                  </th>
                  {plans.map((plan) => {
                    const value = plan.limits[row.key]
                    return (
                      <td key={plan.id} className={`px-2 py-2.5 text-right whitespace-nowrap tabular-nums ${plan.id === current ? 'bg-surface-hover' : ''}`}>
                        {value === null ? <span aria-label="без ограничений">∞</span> : formatNumber(value)}
                      </td>
                    )
                  })}
                </tr>
              ))}
            </tbody>
          </table>
          <p className="mt-4 text-group text-fg-muted">Выгрузка в Excel, темы, бот и напоминания доступны на всех уровнях. Чтобы повысить уровень, напишите администратору.</p>
        </div>
      )}
    </Modal>
  )
}
