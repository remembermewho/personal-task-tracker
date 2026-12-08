import type { ReactNode } from 'react'
import { PRIORITY_LABELS, type TaskPriority, type TaskStatus } from '../api/types'

type IconProps = { size?: number; className?: string }

function Icon({ children, size = 16, className = '' }: IconProps & { children: ReactNode }) {
  return (
    <svg
      viewBox="0 0 20 20"
      width={size}
      height={size}
      className={`shrink-0 [&_*]:[vector-effect:non-scaling-stroke] ${className}`}
      fill="none"
      stroke="currentColor"
      strokeWidth="1.5"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden
    >
      {children}
    </svg>
  )
}

export function PlusIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M10 4v12M4 10h12" />
    </Icon>
  )
}

export function CloseIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M5 5l10 10M15 5L5 15" />
    </Icon>
  )
}

export function CheckIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M4.5 10.5l3.5 3.5 7.5-8" />
    </Icon>
  )
}

export function MenuIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M3 5h14M3 10h14M3 15h14" />
    </Icon>
  )
}

export function DotsIcon({ size = 16, className = '' }: IconProps) {
  return (
    <svg viewBox="0 0 20 20" width={size} height={size} className={`shrink-0 ${className}`} fill="currentColor" aria-hidden>
      <circle cx="4" cy="10" r="1.5" />
      <circle cx="10" cy="10" r="1.5" />
      <circle cx="16" cy="10" r="1.5" />
    </svg>
  )
}

export function ChevronIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M7.5 5l5 5-5 5" />
    </Icon>
  )
}

export function ClockIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="10" cy="10" r="7" />
      <path d="M10 6v4l2.5 2.5" />
    </Icon>
  )
}

export function SearchIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="9" cy="9" r="5.5" />
      <path d="M13 13l4 4" />
    </Icon>
  )
}

export function CalendarIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M3.5 5h13v11.5h-13zM3.5 8.5h13M7 3v3M13 3v3" />
    </Icon>
  )
}

export function InboxIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M3.5 11.5L5.5 4h9l2 7.5v4.5h-13zM3.5 11.5h4l1 2h3l1-2h4" />
    </Icon>
  )
}

export function BellIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M4 14.5h12l-1.5-2.5V9a4.5 4.5 0 0 0-9 0v3zM8.5 17h3" />
    </Icon>
  )
}

export function AlertIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="10" cy="10" r="7" />
      <path d="M10 6.5v4M10 13.4v.1" />
    </Icon>
  )
}

export function TrashIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M3.5 5.5h13M8 5.5V3.5h4v2M5 5.5l.8 11h8.4l.8-11" />
    </Icon>
  )
}

export function PencilIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M4 16l.8-3.6L13.5 3.7l2.8 2.8-8.7 8.7z" />
    </Icon>
  )
}

export function ArchiveIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M3 4h14v3.5H3zM4.5 7.5v9h11v-9M8 11h4" />
    </Icon>
  )
}

export function DownloadIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M10 3.5v9M6.5 9l3.5 3.5L13.5 9M4 15.5h12" />
    </Icon>
  )
}

export function StarIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M10 3.2l2 4.3 4.6.5-3.4 3.2.9 4.6L10 13.5l-4.1 2.3.9-4.6L3.4 8l4.6-.5z" />
    </Icon>
  )
}

export function KeyIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="6.5" cy="13.5" r="3" />
      <path d="M8.7 11.3L16 4M13 7l2.5 2.5" />
    </Icon>
  )
}

export function LockIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M4.5 9h11v7.5h-11zM7 9V6.5a3 3 0 0 1 6 0V9" />
    </Icon>
  )
}

export function UserIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="10" cy="7" r="3.2" />
      <path d="M3.8 16.8a6.3 6.3 0 0 1 12.4 0" />
    </Icon>
  )
}

export function UsersIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="7.5" cy="7" r="2.8" />
      <path d="M2.2 16a5.4 5.4 0 0 1 10.6 0M13 4.6a2.8 2.8 0 0 1 0 4.8M15 11.8a5.4 5.4 0 0 1 2.8 4.2" />
    </Icon>
  )
}

export function LogoutIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M11.5 4H4.5v12h7M8.5 10h8M13.5 7l3 3-3 3" />
    </Icon>
  )
}

export function EyeIcon({ crossed = false, ...props }: IconProps & { crossed?: boolean }) {
  return (
    <Icon {...props}>
      <path d="M2.5 10S5.3 5 10 5s7.5 5 7.5 5-2.8 5-7.5 5-7.5-5-7.5-5z" />
      <circle cx="10" cy="10" r="2.2" />
      {crossed && <path d="M4 16L16 4" />}
    </Icon>
  )
}

export function StatusIcon({ status, className = '' }: { status: TaskStatus; className?: string }) {
  return (
    <svg viewBox="0 0 14 14" width="14" height="14" className={`shrink-0 ${className}`} fill="none" strokeWidth="1.5" aria-hidden>
      {status === 'todo' && <circle cx="7" cy="7" r="6" className="stroke-fg-subtle" />}
      {status === 'in_progress' && (
        <g className="stroke-in-progress">
          <circle cx="7" cy="7" r="6" />
          <path d="M7 1a6 6 0 0 1 0 12z" className="fill-in-progress stroke-none" />
        </g>
      )}
      {status === 'done' && (
        <>
          <circle cx="7" cy="7" r="6.75" className="fill-success" />
          <path d="M4.2 7.2l2 2 3.6-4.1" className="stroke-bg" strokeLinecap="round" strokeLinejoin="round" />
        </>
      )}
    </svg>
  )
}

export function PriorityIcon({ priority, labelled = false }: { priority: TaskPriority; labelled?: boolean }) {
  if (priority === 'medium') return null
  const high = priority === 'high'
  const label = `${PRIORITY_LABELS[priority]} приоритет`
  return (
    <svg
      viewBox="0 0 14 14"
      width="14"
      height="14"
      className={`shrink-0 ${high ? 'stroke-danger-text' : 'stroke-fg-subtle'}`}
      fill="none"
      strokeWidth="1.5"
      strokeLinecap="round"
      strokeLinejoin="round"
      role={labelled ? 'img' : undefined}
      aria-label={labelled ? label : undefined}
      aria-hidden={!labelled}
    >
      {labelled && <title>{label}</title>}
      <path d={high ? 'M7 12V2.5M3 6.3L7 2.3l4 4' : 'M7 2v9.5M3 7.7l4 4 4-4'} />
    </svg>
  )
}

export function BrandMark({ large = false }: { large?: boolean }) {
  return (
    <span
      aria-hidden
      className={`inline-flex shrink-0 items-center justify-center bg-accent font-bold text-on-accent ${
        large ? 'h-8 w-8 rounded-lg text-task' : 'h-[18px] w-[18px] rounded-[5px] text-tiny'
      }`}
    >
      A
    </span>
  )
}

export function ProjectMark({ color, large = false }: { color: string; large?: boolean }) {
  return <span aria-hidden className={`shrink-0 rounded-mark ${large ? 'h-3 w-3' : 'h-2.5 w-2.5'}`} style={{ backgroundColor: color }} />
}
