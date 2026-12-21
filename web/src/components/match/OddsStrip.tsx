import { ArrowDown, ArrowUp } from 'lucide-react'
import { cn } from '../../lib/cn'
import { inTen, type OddsAgainst } from '../../lib/tactics'

const LEFT_OUT = (opponent: string) => `Runs this over, and the chance of a wicket. Leaves out ${opponent}’s card and any masterstroke.`

/**
 * What the over may bring with the call you tapped, against each call they
 * might make. Always the same height, so nothing below it jumps.
 */
export function OddsStrip({ row, call, youBat, opponent, theirLabel }: {
  /** null: nothing tapped yet, or no odds for the picked card. */
  row: OddsAgainst[] | null
  /** The name of the call you tapped, "" before you tap one. */
  call: string
  youBat: boolean
  opponent: string
  theirLabel: (theirs: OddsAgainst['theirs']) => string
}) {
  return (
    <section aria-label="The odds" className="rounded-xl bg-black/5 dark:bg-white/5 px-2 py-2">
      <p className="px-1 text-xs font-semibold text-muted">{call ? `${call} against ${opponent}’s ${youBat ? 'field' : 'batting'}` : 'The odds'}</p>
      <div className="mt-1 h-[58px]" aria-live="polite">
        {row ? (
          <ul className="grid grid-cols-3 gap-1 h-full">
            {row.map((c, i) => {
              const label = theirLabel(c.theirs)
              // Fewer wickets is good news with the bat, more is good news with the ball.
              const good = youBat ? c.shift < 0 : c.shift > 0
              const Arrow = c.shift < 0 ? ArrowDown : ArrowUp
              return (
                <li key={c.theirs} className={cn('min-w-0 text-center tabular', i > 0 && 'border-l border-border')}>
                  <span className="sr-only">
                    Against {label}: {c.runs[0]} to {c.runs[1]} runs, wicket {inTen(c.wicket)}{c.shift !== 0 && `, ${c.shift < 0 ? 'lower' : 'higher'} with this card`}.
                  </span>
                  <span aria-hidden>
                    <span className="block truncate text-xs text-muted">{label}</span>
                    <span className="block font-display text-xl font-bold leading-tight">{c.runs[0]}–{c.runs[1]}</span>
                    <span className={cn('flex items-center justify-center gap-0.5 text-xs font-semibold', c.shift !== 0 && (good ? 'text-success' : 'text-wicket'))}>
                      {inTen(c.wicket)}{c.shift !== 0 && <Arrow size={12} />}
                    </span>
                  </span>
                </li>
              )
            })}
          </ul>
        ) : (
          <p className="grid h-full place-items-center text-sm text-muted">{call ? 'No odds for this card.' : 'Tap a call to see its odds.'}</p>
        )}
      </div>
      <p className="mt-1 px-1 text-xs text-muted leading-snug">{LEFT_OUT(opponent)}</p>
    </section>
  )
}
