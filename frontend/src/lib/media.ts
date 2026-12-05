import { useSyncExternalStore } from 'react'

const phoneQuery = window.matchMedia('(width < 48rem)')

function subscribe(listener: () => void) {
  phoneQuery.addEventListener('change', listener)
  return () => phoneQuery.removeEventListener('change', listener)
}

export function useIsPhone() {
  return useSyncExternalStore(subscribe, () => phoneQuery.matches)
}
