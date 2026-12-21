import { Crown } from 'lucide-react'
import { cn } from '../../lib/cn'
import type { HandCard } from '../../lib/tactics'

/** Your tactic cards. Tap one to play it this over, tap it again to put it back. */
export function HandPicker({ hand, picked, onPick, note }: {
  hand: HandCard[]
  picked: string
  onPick: (code: string) => void
  /** What the opponent's cards mean for the picked one. */
  note: string
}) {
  if (hand.length === 0) return null
  const card = hand.find((c) => c.code === picked)
  return (
    <div role="group" aria-labelledby="hand-h" aria-describedby="hand-d">
      <p id="hand-h" className="text-sm font-semibold mb-1.5">Play a card</p>
      <div className="grid grid-cols-3 gap-2">
        {hand.map((c) => (
          <button
            key={c.code}
            type="button"
            aria-pressed={c.code === picked}
            disabled={!!c.blocked}
            onClick={() => onPick(c.code === picked ? '' : c.code)}
            className={cn(
              'flex flex-col items-start justify-center gap-0.5 rounded-lg border-2 px-2.5 py-1.5 min-h-12 text-left cursor-pointer transition-colors',
              'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent disabled:cursor-not-allowed',
              c.code === picked ? 'border-cta bg-cta/15' : 'border-border',
              c.blocked ? 'border-dashed text-muted' : c.code !== picked && 'hover:bg-black/5 dark:hover:bg-white/5',
            )}
          >
            <span className="text-sm font-semibold leading-tight">
              {c.name}
              {c.captain && <Crown size={12} className="ml-1 inline text-amber-700 dark:text-cta" aria-label="Captain’s pick" />}
            </span>
            {c.blocked && <span className="text-[11px] leading-tight">{c.blocked}</span>}
          </button>
        ))}
      </div>
      <p id="hand-d" className="mt-1.5 min-h-10 text-sm text-muted leading-snug" aria-live="polite">
        {card ? card.description : 'One card an over. Each card plays once.'}
        {card && note && <span className="block font-semibold text-fg">{note}</span>}
      </p>
    </div>
  )
}
