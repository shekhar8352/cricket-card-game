import { useEffect, useRef } from 'react'

/** Shows a new step from the top, and tells a screen reader about it. */
export function useStepHeading() {
  const heading = useRef<HTMLHeadingElement>(null)
  useEffect(() => {
    window.scrollTo({ top: 0 })
    heading.current?.focus({ preventScroll: true })
  }, [])
  return { ref: heading, tabIndex: -1, className: 'font-display text-3xl sm:text-5xl font-bold uppercase tracking-tight focus:outline-none' }
}
