import { useEffect, useRef } from 'react'
import { ArrowDown, ArrowUp } from 'lucide-react'
import { cn } from '../../lib/cn'
import { inTen, type OddsAgainst } from '../../lib/tactics'

/**
 * What the over may bring with the call you tapped, against each call they
 * might make. Always the same height, so nothing below it jumps.
 */
export function OddsStrip({ row, call, youBat, theirLabel }: {
  /** null: nothing tapped yet, or no odds for the picked card. */
  row: OddsAgainst[] | null
  /** The name of the call you tapped, "" before you tap one. */
  call: string
  youBat: boolean
  theirLabel: (theirs: OddsAgainst['theirs']) => string
}) {
  // On a small phone the odds can start behind the buttons at the bottom of the panel.
  const strip = useRef<HTMLElement>(null)
  useEffect(() => {
    if (call) strip.current?.scrollIntoView({ block: 'nearest' })
  }, [call])

  return (
    <section ref={strip} aria-label={call ? `The odds for ${call}` : 'The odds'} aria-live="polite" className="grid min-h-[4.25rem] rounded-xl bg-black/5 dark:bg-white/5 px-1 py-1.5">
      {row ? (
        <ul className="grid grid-cols-3 gap-1">
          {row.map((c, i) => {
            const label = theirLabel(c.theirs)
            // Fewer wickets is good news with the bat, more is good news with the ball.
            const good = youBat ? c.shift < 0 : c.shift > 0
            const Arrow = c.shift < 0 ? ArrowDown : ArrowUp
            return (
              <li key={c.theirs} className={cn('min-w-0 text-center tabular leading-tight', i > 0 && 'border-l border-border')}>
                <span className="sr-only">
                  Against {label}: {c.runs[0]} to {c.runs[1]} runs, wicket {inTen(c.wicket)}{c.shift !== 0 && `, ${c.shift < 0 ? 'lower' : 'higher'} with this card`}.
                </span>
                <span aria-hidden>
                  <span className="block truncate text-xs text-muted">v {label}</span>
                  <span className="block font-display text-lg font-bold leading-tight">{c.runs[0]}–{c.runs[1]} runs</span>
                  <span className={cn('flex items-center justify-center gap-0.5 text-xs font-semibold', c.shift !== 0 && (good ? 'text-success' : 'text-wicket'))}>
                    wicket {inTen(c.wicket)}{c.shift !== 0 && <Arrow size={12} />}
                  </span>
                </span>
              </li>
            )
          })}
        </ul>
      ) : (
        <p className="place-self-center text-sm text-muted">{call ? 'No odds for this card.' : 'Tap a call to see its odds.'}</p>
      )}
    </section>
  )
}
