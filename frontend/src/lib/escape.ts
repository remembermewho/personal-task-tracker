import { useEffect, useRef } from 'react'

type Layer = { close: () => void }

const layers: Layer[] = []

document.addEventListener('keydown', (event) => {
  const top = layers.at(-1)
  if (event.key !== 'Escape' || !top) return
  event.preventDefault()
  top.close()
})

export function hasOpenLayer() {
  return layers.length > 0
}

export function useEscape(onEscape: () => void) {
  const handler = useRef(onEscape)

  useEffect(() => {
    handler.current = onEscape
  }, [onEscape])

  useEffect(() => {
    const layer: Layer = { close: () => handler.current() }
    layers.push(layer)
    return () => {
      layers.splice(layers.indexOf(layer), 1)
    }
  }, [])
}
