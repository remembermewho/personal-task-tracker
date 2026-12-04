import type { Appearance } from '../api/types'

const STORAGE_KEY = 'appearance'

export function applyAppearance({ theme, accent, font, text_size }: Appearance) {
  const root = document.documentElement
  const attributes = { theme, accent, font, size: text_size }
  Object.assign(root.dataset, attributes)

  const themeColor = getComputedStyle(root).getPropertyValue('--color-sidebar').trim()
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content', themeColor)

  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify({ attributes, themeColor }))
  } catch {
    return
  }
}
