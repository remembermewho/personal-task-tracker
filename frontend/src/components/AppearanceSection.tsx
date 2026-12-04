import { useEffect, useState, type ReactNode } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { api } from '../api/client'
import { keys } from '../api/queries'
import type { Appearance, Me } from '../api/types'
import { segmentClass, segmentedFrame } from '../lib/segmented'
import { SettingsSection } from './SettingsSection'

type Option<T> = { value: T; label: string }

const themes: Option<Appearance['theme']>[] = [
  { value: 'dark', label: 'Тёмная' },
  { value: 'graphite', label: 'Графит' },
  { value: 'board', label: 'Доска' },
  { value: 'light', label: 'Светлая' },
]

const accents: Option<Appearance['accent']>[] = [
  { value: 'amber', label: 'Янтарный' },
  { value: 'mint', label: 'Мятный' },
  { value: 'blue', label: 'Голубой' },
  { value: 'pink', label: 'Розовый' },
  { value: 'lime', label: 'Лаймовый' },
  { value: 'mono', label: 'Монохром' },
]

const fonts: Option<Appearance['font']>[] = [
  { value: 'inter', label: 'Inter' },
  { value: 'golos', label: 'Golos Text' },
  { value: 'plex', label: 'IBM Plex Sans' },
]

const sizes: Option<Appearance['text_size']>[] = [
  { value: 'normal', label: 'Обычный' },
  { value: 'large', label: 'Крупный' },
]

const SAVED_LABEL_TIME = 2000

const focusRing = 'has-focus-visible:outline-2 has-focus-visible:outline-offset-2 has-focus-visible:outline-accent/60'

function useSaveAppearance() {
  const queryClient = useQueryClient()
  return useMutation({
    scope: { id: 'appearance' },
    mutationFn: (patch: Partial<Appearance>) => api<Me>('/profile', { method: 'PATCH', body: patch }),
    onMutate: async (patch) => {
      await queryClient.cancelQueries({ queryKey: keys.me })
      const previous = queryClient.getQueryData<Me>(keys.me)
      queryClient.setQueryData<Me>(keys.me, (me) => me && { ...me, ...patch })
      return { previous }
    },
    onError: (_error, patch, context) => {
      const fields = Object.keys(patch) as (keyof Appearance)[]
      queryClient.setQueryData<Me>(keys.me, (me) => {
        if (!me || !context?.previous) return me
        const stillShown = fields.every((field) => me[field] === patch[field])
        return stillShown ? { ...me, ...Object.fromEntries(fields.map((field) => [field, context.previous?.[field]])) } : me
      })
    },
  })
}

export function AppearanceSection({ me }: { me: Me }) {
  const save = useSaveAppearance()
  const [saved, setSaved] = useState<{ field: string } | null>(null)

  useEffect(() => {
    if (!saved) return
    const timer = window.setTimeout(() => setSaved(null), SAVED_LABEL_TIME)
    return () => window.clearTimeout(timer)
  }, [saved])

  const choose = (patch: Partial<Appearance>) => save.mutate(patch, { onSuccess: () => setSaved({ field: Object.keys(patch)[0] }) })

  return (
    <SettingsSection title="Оформление" description="Как выглядит трекер на всех ваших устройствах">
      <div className="space-y-5">
        <Group label="Тема" saved={saved?.field === 'theme'}>
          <div className="grid w-fit grid-cols-2 gap-3 sm:grid-cols-4">
            {themes.map(({ value, label }) => (
              <label key={value} className="group cursor-pointer text-group text-fg-muted has-checked:text-fg">
                <span className={`relative block rounded-lg border-2 border-transparent has-checked:border-accent ${focusRing}`}>
                  <Radio name="theme" checked={me.theme === value} onChange={() => choose({ theme: value })} />
                  <ThemePreview theme={value} accent={me.accent} />
                </span>
                <span className="mt-1.5 block text-center">{label}</span>
              </label>
            ))}
          </div>
        </Group>

        <Group label="Акцент" saved={saved?.field === 'accent'}>
          <div className="flex gap-2">
            {accents.map(({ value, label }) => (
              <label
                key={value}
                title={label}
                data-accent={value}
                className="relative h-6 w-6 cursor-pointer rounded-full bg-accent has-checked:outline-2 has-checked:outline-offset-2 has-checked:outline-fg has-focus-visible:shadow-focus"
              >
                <Radio name="accent" label={label} checked={me.accent === value} onChange={() => choose({ accent: value })} />
              </label>
            ))}
          </div>
        </Group>

        <Group label="Шрифт" saved={saved?.field === 'font'}>
          <Segments name="font" value={me.font} options={fonts} onChange={(font) => choose({ font })} ownFont />
        </Group>

        <Group label="Размер текста" saved={saved?.field === 'text_size'}>
          <Segments name="text-size" value={me.text_size} options={sizes} onChange={(text_size) => choose({ text_size })} />
        </Group>
      </div>
    </SettingsSection>
  )
}

function Group({ label, saved, children }: { label: string; saved: boolean; children: ReactNode }) {
  return (
    <fieldset>
      <legend className="label">
        {label}
        <span role="status" className="ml-2 font-normal text-success-text">
          {saved && 'Сохранено'}
        </span>
      </legend>
      {children}
    </fieldset>
  )
}

function Radio({ name, label, checked, onChange }: { name: string; label?: string; checked: boolean; onChange: () => void }) {
  return (
    <input
      type="radio"
      name={name}
      aria-label={label}
      checked={checked}
      onChange={onChange}
      className="absolute inset-0 h-full w-full cursor-pointer appearance-none opacity-0 outline-none"
    />
  )
}

function Segments<T extends string>({
  name,
  value,
  options,
  onChange,
  ownFont = false,
}: {
  name: string
  value: T
  options: Option<T>[]
  onChange: (value: T) => void
  ownFont?: boolean
}) {
  return (
    <div className={segmentedFrame}>
      {options.map((option) => (
        <label
          key={option.value}
          data-font={ownFont ? option.value : undefined}
          className={`relative cursor-pointer ${segmentClass(option.value === value)} ${focusRing}`}
        >
          <Radio name={name} checked={option.value === value} onChange={() => onChange(option.value)} />
          {option.label}
        </label>
      ))}
    </div>
  )
}

function ThemePreview({ theme, accent }: Pick<Appearance, 'theme' | 'accent'>) {
  return (
    <span
      aria-hidden
      data-theme={theme}
      data-accent={accent}
      className="flex h-[72px] w-28 overflow-hidden rounded-md border border-border bg-bg"
    >
      <span className="w-7 border-r border-line bg-sidebar" />
      <span className="flex flex-1 flex-col gap-1.5 p-2">
        <span className="h-2 w-2 rounded-full bg-accent" />
        <span className="h-2.5 rounded-sm bg-surface-hover" />
        <span className="h-2.5 w-3/4 rounded-sm bg-surface-hover" />
      </span>
    </span>
  )
}
