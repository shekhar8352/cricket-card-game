import { Crown, Sparkles } from 'lucide-react'
import { cn } from '../../lib/cn'
import { tacticMark } from '../../lib/tacticMarks'

/**
 * A tactic card, in your hand or lying on the pitch: what it does, drawn on a
 * small field, and its name. A captain's masterstroke is the amber one.
 */
export function TacticCard({ code, name, note, captain, tone, picked, blocked, size }: {
  code: string
  name: string
  /** A few words under the name, such as an extra use. */
  note?: string
  /** Your captain would play it this over. */
  captain?: boolean
  tone: 'tactic' | 'move'
  picked?: boolean
  /** Why it can't be played this over; it takes the drawing's place. */
  blocked?: string
  size: 'hand' | 'pitch'
}) {
  const move = tone === 'move'
  return (
    <span
      className={cn(
        'flex h-full flex-col gap-1 rounded-lg border-2 p-1.5 text-left bg-card-2 text-fg transition-transform duration-150',
        size === 'pitch' && 'w-20 shadow-xl',
        blocked ? 'border-dashed border-border' : picked ? 'border-cta' : move ? 'border-cta/50' : 'border-border',
        picked && '-translate-y-1 shadow-lg',
      )}
    >
      {blocked ? (
        <span className="grid min-h-6 place-items-center rounded bg-black/5 dark:bg-white/5 px-0.5 text-center text-[0.6875rem] leading-tight text-muted">{blocked}</span>
      ) : (
        <span className={cn('relative block h-6 shrink-0 overflow-hidden rounded', move ? 'bg-gradient-to-b from-cta to-cta-2 text-cta-fg' : 'bg-gradient-to-b from-[#0f7a46] to-[#0a4f2e] text-white')}>
          {move ? (
            <Sparkles size={16} className="absolute inset-0 m-auto" aria-hidden />
          ) : (
            <svg viewBox="0 0 60 26" className="h-full w-full" aria-hidden>
              <rect x="9" y="8" width="42" height="10" rx="1.5" fill="#c8a978" opacity="0.85" />
              <path d={tacticMark(code)} fill="none" stroke="#0a3a22" strokeWidth="4" strokeLinecap="round" strokeLinejoin="round" opacity="0.55" />
              <path d={tacticMark(code)} fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" />
            </svg>
          )}
          {captain && (
            <span className={cn('absolute right-0.5 top-0.5 grid size-4 place-items-center rounded-full', move ? 'bg-cta-fg text-cta' : 'bg-cta text-cta-fg')}>
              <Crown size={10} aria-hidden />
            </span>
          )}
        </span>
      )}
      <span className={cn('text-xs font-semibold leading-[1.1] text-pretty', blocked && 'text-muted')}>{name}</span>
      {note && <span className="mt-auto text-[0.6875rem] font-semibold leading-tight text-amber-700 dark:text-cta">{note}</span>}
    </span>
  )
}
