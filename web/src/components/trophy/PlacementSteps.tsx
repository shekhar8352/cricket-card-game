import { Check } from 'lucide-react'
import { cn } from '../../lib/cn'
import type { SeasonState } from '../../types/engine'

/** The placement matches in a row: those played, the next one, and the rest. `dark` is for coloured tiles. */
export function PlacementSteps({ placement: { played, of }, dark }: { placement: NonNullable<SeasonState['placement']>; dark?: boolean }) {
  return (
    <span className="flex gap-1.5" role="img" aria-label={`${played} of ${of} placement matches played`}>
      {Array.from({ length: of }, (_, i) => (
        <span
          key={i}
          className={cn(
            'grid h-8 w-8 place-items-center rounded-lg border-2 font-display text-lg font-bold leading-none',
            i < played ? 'border-cta bg-cta text-cta-fg' : i === played ? 'border-cta' : dark ? 'border-white/25 text-white/60' : 'border-border text-muted',
          )}
        >
          {i < played ? <Check size={18} strokeWidth={3} /> : i + 1}
        </span>
      ))}
    </span>
  )
}
