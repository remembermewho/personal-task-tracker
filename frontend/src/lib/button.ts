export type ButtonVariant = 'primary' | 'secondary' | 'danger' | 'ghost' | 'ghost-danger'
export type ButtonSize = 'md' | 'sm'

const variants: Record<ButtonVariant, string> = {
  primary: 'bg-accent text-on-accent not-disabled:hover:bg-accent-hover',
  secondary: 'border border-border bg-surface-hover text-fg not-disabled:hover:border-border-hover not-disabled:hover:bg-surface-active',
  danger: 'bg-danger-solid text-white not-disabled:hover:bg-danger-solid-hover',
  ghost: 'text-fg-muted not-disabled:hover:bg-surface-hover not-disabled:hover:text-fg',
  'ghost-danger': 'text-danger-text not-disabled:hover:bg-surface-hover',
}

const sizes: Record<ButtonSize, { base: string; padding: string; tight: string }> = {
  md: { base: 'h-control text-body', padding: 'px-4', tight: 'px-1.5' },
  sm: { base: 'h-7 text-meta', padding: 'px-3', tight: 'px-0.5' },
}

export function buttonClass(variant: ButtonVariant = 'secondary', size: ButtonSize = 'md', tight = false) {
  const { base, padding, tight: tightPadding } = sizes[size]
  return `inline-flex shrink-0 items-center justify-center gap-1.5 rounded-md font-medium whitespace-nowrap transition-colors disabled:cursor-not-allowed disabled:opacity-40 ${base} ${tight ? tightPadding : padding} ${variants[variant]}`
}
