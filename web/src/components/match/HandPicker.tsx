import { cn } from '../../lib/cn'
import type { HandCard } from '../../lib/tactics'
import { TacticCard } from './TacticCard'

/** Your captain's masterstroke, when you may play it this over. It sits in the hand as a card of its own. */
export interface MoveCard { name: string; description: string; captain: boolean; extraUse: boolean; on: boolean; toggle: () => void }

const slot = 'block h-full w-full min-h-11 cursor-pointer rounded-lg focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent disabled:cursor-not-allowed'

/** Your tactic cards, and your masterstroke beside them. Tap one to play it this over, tap it again to put it back. */
export function HandPicker({ hand, picked, onPick, move, info }: {
  hand: HandCard[]
  picked: string
  onPick: (code: string) => void
  move?: MoveCard
  /** What the card tapped last does, and what the opponent's cards mean for it. */
  info: { text: string; note?: string }
}) {
  const n = hand.length + (move ? 1 : 0)
  if (n === 0) return null
  return (
    <div role="group" aria-label="Your cards" aria-describedby="hand-d">
      <ul className={cn('grid gap-1.5', n > 3 ? 'grid-cols-4' : 'grid-cols-3')}>
        {hand.map((c) => (
          <li key={c.code}>
            <button type="button" aria-pressed={c.code === picked} disabled={!!c.blocked} onClick={() => onPick(c.code === picked ? '' : c.code)} data-card={c.code} className={slot}>
              <TacticCard code={c.code} name={c.name} captain={c.captain} tone="tactic" picked={c.code === picked} blocked={c.blocked} size="hand" />
              {c.captain && <span className="sr-only">Captain’s pick</span>}
            </button>
          </li>
        ))}
        {move && (
          <li>
            <button type="button" aria-pressed={move.on} onClick={move.toggle} data-card="move" className={slot}>
              <span className="sr-only">Masterstroke: </span>
              <TacticCard code="" name={move.name} captain={move.captain} note={move.extraUse ? 'Extra use' : undefined} tone="move" picked={move.on} size="hand" />
              {move.captain && <span className="sr-only">Captain’s pick</span>}
            </button>
          </li>
        )}
      </ul>
      <p id="hand-d" className="mt-1.5 min-h-[2.1rem] text-[0.8125rem] leading-tight text-muted" aria-live="polite">
        {info.text}
        {info.note && <span className="font-semibold text-fg"> {info.note}</span>}
      </p>
    </div>
  )
}
