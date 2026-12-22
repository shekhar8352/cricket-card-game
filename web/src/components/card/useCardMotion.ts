import { useCallback, useEffect, useRef, useState, type FocusEvent, type PointerEvent } from 'react'

/** A pointer passing over a wall of cards on its way elsewhere starts nothing. */
const HOVER_MS = 120
/** One action at a time: a new one can't start until the longest is over. */
const BUSY_MS = 1800

/**
 * What a card does when you point at it or focus it: its player acts once, and
 * the card tilts under a mouse. The tilt is written to CSS variables, so moving
 * the mouse renders nothing. Fingers press the card instead (index.css).
 */
export function useCardMotion(active: boolean) {
  const [play, setPlay] = useState(0)
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined)
  const busyUntil = useRef(0)

  const act = useCallback((delay = 0) => {
    clearTimeout(timer.current)
    timer.current = setTimeout(() => {
      const now = performance.now()
      if (now < busyUntil.current) return
      busyUntil.current = now + BUSY_MS
      setPlay((n) => n + 1)
    }, delay)
  }, [])
  useEffect(() => () => clearTimeout(timer.current), [])

  const level = (el: HTMLElement) => {
    el.removeAttribute('data-tilt')
    for (const v of ['--tilt-x', '--tilt-y']) el.style.removeProperty(v)
  }

  const handlers = {
    onPointerEnter: (e: PointerEvent<HTMLElement>) => {
      if (active && e.pointerType === 'mouse') act(HOVER_MS)
    },
    onPointerMove: (e: PointerEvent<HTMLElement>) => {
      if (!active || e.pointerType !== 'mouse') return
      // The outer box doesn't tilt, so it's a steady thing to measure against. Each runs from -1 to 1.
      const box = e.currentTarget.getBoundingClientRect()
      const clamp = (v: number) => Math.max(-1, Math.min(1, v)).toFixed(3)
      e.currentTarget.dataset.tilt = ''
      e.currentTarget.style.setProperty('--tilt-x', clamp(((e.clientX - box.left) / box.width) * 2 - 1))
      e.currentTarget.style.setProperty('--tilt-y', clamp(((e.clientY - box.top) / box.height) * 2 - 1))
    },
    onPointerLeave: (e: PointerEvent<HTMLElement>) => {
      if (!e.currentTarget.matches(':focus-visible')) clearTimeout(timer.current)
      level(e.currentTarget)
    },
    onFocus: (e: FocusEvent<HTMLElement>) => {
      if (active && e.currentTarget.matches(':focus-visible')) act()
    },
  }
  return { play, act, handlers }
}
