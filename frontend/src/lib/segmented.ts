export const segmentedFrame = 'inline-flex max-w-full rounded-md border border-border bg-input p-0.5'

export function segmentClass(selected: boolean) {
  return `inline-flex h-segment items-center gap-1.5 rounded-sm px-2.5 text-fixed whitespace-nowrap transition-colors ${
    selected ? 'bg-surface-active text-fg' : 'text-fg-muted hover:text-fg'
  }`
}
