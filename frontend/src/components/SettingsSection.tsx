import type { ReactNode } from 'react'

export function SettingsSection({ title, description, children }: { title: string; description?: string; children: ReactNode }) {
  return (
    <section className="border-b border-line py-8 first:pt-4 last:border-0 md:flex md:gap-8">
      <div className="shrink-0 max-md:mb-4 md:w-60">
        <h2 className="text-lead font-semibold">{title}</h2>
        {description && <p className="mt-1 text-fixed text-fg-muted">{description}</p>}
      </div>
      <div className="min-w-0 flex-1">{children}</div>
    </section>
  )
}
