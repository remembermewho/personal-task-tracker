import type { ReactNode } from 'react'
import { BrandMark } from './icons'

export function AuthPage({ title, subtitle, children }: { title: string; subtitle?: string; children: ReactNode }) {
  return (
    <div className="flex min-h-full items-center justify-center px-4 py-10">
      <div className="w-full max-w-[360px]">
        <div className="mb-8 flex items-center gap-2.5 text-lead font-semibold">
          <BrandMark large />
          AsmanLabs Tasks
        </div>
        <h1 className="text-title font-semibold">{title}</h1>
        {subtitle && <p className="mt-1 text-fixed text-fg-muted">{subtitle}</p>}
        <div className="mt-6">{children}</div>
      </div>
    </div>
  )
}
