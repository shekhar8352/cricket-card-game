import { useEffect, useState } from 'react'
import { cn } from '../../lib/cn'
import { APPEAL_MS } from '../../lib/calls'

/** The shout, then the umpire's decision, over the ball on the field. Read out with the prompt that follows. */
export function AppealMoment({ out, speed }: { out: boolean; speed: 1 | 2 }) {
  const half = APPEAL_MS / 2 / speed
  const [decided, setDecided] = useState(false)
  useEffect(() => {
    const t = setTimeout(() => setDecided(true), half)
    return () => clearTimeout(t)
  }, [half])
  const text = !decided ? 'How’s that?' : out ? 'OUT' : 'NOT OUT'
  return (
    <div className="moment" aria-hidden>
      <span
        key={text}
        style={{ animationDuration: `${half}ms` }}
        className={cn('moment-text whitespace-nowrap', !decided ? 'moment-drop' : out ? 'moment-wicket' : 'moment-four')}
      >
        {text}
      </span>
    </div>
  )
}
