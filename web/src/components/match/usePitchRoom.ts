import { useEffect, useLayoutEffect, useRef, useState } from 'react'

/**
 * Shares the screen between the score, the pitch and the open call. It writes
 * --above (how far down the page the pitch starts) and --tray (how tall the
 * call is) on the page; the sizes themselves are in index.css.
 */
export function usePitchRoom({ ready, shared, callKey, still }: {
  /** The page is up, so there is something to measure. */
  ready: boolean
  /** False while another panel stands above the pitch. */
  shared: boolean
  /** Changes when a call of yours opens; "" while none is. */
  callKey: string
  still: boolean
}) {
  const page = useRef<HTMLDivElement>(null)
  const board = useRef<HTMLElement>(null)
  const pitch = useRef<HTMLDivElement>(null)
  const [tray, setTray] = useState(0)

  useLayoutEffect(() => {
    const el = page.current
    if (!el || !ready) return
    const measure = () => {
      const top = pitch.current ? pitch.current.getBoundingClientRect().top + window.scrollY : 0
      el.style.setProperty('--above', `${shared ? Math.ceil(top) : 0}px`)
    }
    measure()
    const ro = new ResizeObserver(measure)
    ro.observe(el)
    window.addEventListener('resize', measure)
    return () => { ro.disconnect(); window.removeEventListener('resize', measure) }
  }, [ready, shared])

  useLayoutEffect(() => { page.current?.style.setProperty('--tray', `${tray}px`) }, [tray, ready])

  // A call that opens while you read further down brings you back to the pitch, once.
  useEffect(() => {
    if (!callKey || !pitch.current) return
    const p = pitch.current.getBoundingClientRect()
    // The compact scoreboard and the app's top bar both stay on screen over the page.
    const covered = Math.max(64, board.current?.getBoundingClientRect().bottom ?? 0)
    if (p.top < covered || p.bottom > window.innerHeight) window.scrollTo({ top: 0, behavior: still ? 'auto' : 'smooth' })
  }, [callKey, still])

  return { page, board, pitch, onTray: setTray }
}
