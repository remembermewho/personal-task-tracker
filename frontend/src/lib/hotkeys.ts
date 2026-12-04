import { useEffect, useRef } from 'react'
import { hasOpenLayer } from './escape'

function isTyping(target: EventTarget | null) {
  return target instanceof HTMLElement && (target.isContentEditable || target.matches('input, textarea, select'))
}

export function useHotkey(code: string, onPress: () => void) {
  const handler = useRef(onPress)

  useEffect(() => {
    handler.current = onPress
  }, [onPress])

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.code !== code || event.ctrlKey || event.metaKey || event.altKey || event.shiftKey || event.repeat) return
      if (isTyping(event.target) || hasOpenLayer() || !window.matchMedia('(min-width: 48rem)').matches) return
      event.preventDefault()
      handler.current()
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [code])
}
