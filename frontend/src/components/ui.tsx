import type { ReactNode } from 'react'
import { segmentClass, segmentedFrame } from '../lib/segmented'
import { Button } from './Button'
import { AlertIcon } from './icons'
import { Spinner } from './Spinner'

export function FullScreenSpinner() {
  return (
    <div className="flex min-h-full items-center justify-center p-8 text-fg-subtle">
      <Spinner />
    </div>
  )
}

export function Page({ wide = false, children }: { wide?: boolean; children: ReactNode }) {
  return (
    <div className={`px-4 pb-12 pt-5 md:pt-6 ${wide ? 'md:px-6' : 'md:px-8'}`}>
      <div className={`mx-auto ${wide ? 'max-w-board' : 'max-w-page'}`}>{children}</div>
    </div>
  )
}

export function PageHeader({
  title,
  aside,
  subtitle,
  actions,
}: {
  title: ReactNode
  aside?: ReactNode
  subtitle?: ReactNode
  actions?: ReactNode
}) {
  return (
    <header className="mb-4 flex flex-wrap items-center justify-between gap-x-4 gap-y-3 border-b border-line pb-4">
      <div className="min-w-0">
        <div className="flex flex-wrap items-baseline gap-x-3">
          <h1 className="min-w-0 text-title font-semibold break-words">{title}</h1>
          {aside && <span className="text-fixed text-fg-muted tabular-nums">{aside}</span>}
        </div>
        {subtitle && <p className="mt-0.5 text-fixed text-fg-muted">{subtitle}</p>}
      </div>
      {actions}
    </header>
  )
}

const skeletonWidths = ['w-3/5', 'w-2/5', 'w-1/2', 'w-1/3']

export function SkeletonRows() {
  return (
    <div role="status" aria-label="Загрузка" className="mt-4">
      {skeletonWidths.map((width) => (
        <div key={width} className="flex h-9 animate-shimmer items-center gap-3">
          <div className="h-3.5 w-3.5 rounded-sm bg-surface-hover" />
          <div className={`h-3.5 rounded-sm bg-surface-hover ${width}`} />
        </div>
      ))}
    </div>
  )
}

export function EmptyState({ icon, title, hint, action }: { icon: ReactNode; title: string; hint?: string; action?: ReactNode }) {
  return (
    <div className="mx-auto flex max-w-sm flex-col items-center pt-16 text-center">
      <span className="mb-3 text-fg-subtle">{icon}</span>
      <p className="text-lead font-medium">{title}</p>
      {hint && <p className="mt-1 text-fixed text-balance text-fg-muted">{hint}</p>}
      {action && <div className="mt-4">{action}</div>}
    </div>
  )
}

export function ErrorState({ message, onRetry }: { message: string; onRetry?: () => void }) {
  return (
    <EmptyState
      icon={<AlertIcon size={24} className="text-danger-text" />}
      title={message}
      action={onRetry && <Button onClick={onRetry}>Повторить</Button>}
    />
  )
}

export function Segmented<T extends string>({
  label,
  value,
  options,
  onChange,
}: {
  label: string
  value: T
  options: { value: T; label: string; icon?: ReactNode }[]
  onChange: (value: T) => void
}) {
  return (
    <div role="group" aria-label={label} className={segmentedFrame}>
      {options.map((option) => (
        <button
          key={option.value}
          type="button"
          aria-pressed={option.value === value}
          onClick={() => onChange(option.value)}
          className={segmentClass(option.value === value)}
        >
          {option.icon}
          {option.label}
        </button>
      ))}
    </div>
  )
}

export function Toggle({ checked, onChange, label }: { checked: boolean; onChange: (value: boolean) => void; label: string }) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      onClick={() => onChange(!checked)}
      className={`relative h-4 w-7 shrink-0 rounded-full transition-colors pointer-coarse:after:absolute pointer-coarse:after:-inset-3 ${checked ? 'bg-accent' : 'bg-border'}`}
    >
      <span className={`absolute left-0.5 top-0.5 h-3 w-3 rounded-full transition-[translate] ${checked ? 'translate-x-3 bg-knob' : 'bg-white'}`} />
    </button>
  )
}

const badgeTones = { muted: 'text-fg-muted', danger: 'text-danger-text', success: 'text-success-text' }

export function Badge({ tone = 'muted', children }: { tone?: keyof typeof badgeTones; children: ReactNode }) {
  return (
    <span className={`inline-flex h-5 items-center rounded-sm bg-surface-hover px-1.5 text-group font-medium whitespace-nowrap in-[tr:hover]:bg-surface-active ${badgeTones[tone]}`}>
      {children}
    </span>
  )
}

export function FormError({ message }: { message: string | null }) {
  if (!message) return null
  return (
    <p role="alert" className="flex gap-2 rounded-md border border-danger/30 bg-danger/10 px-2.5 py-2 text-fixed">
      <AlertIcon className="mt-0.5 text-danger-text" />
      {message}
    </p>
  )
}

export function Kbd({ children }: { children: string }) {
  return (
    <kbd aria-hidden className="hidden rounded-sm border border-border px-1 font-sans text-tiny text-fg-subtle md:inline-block">
      {children}
    </kbd>
  )
}
