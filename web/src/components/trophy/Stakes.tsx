import { Trophy } from 'lucide-react'
import { stakesText } from '../../lib/trophies'
import type { MatchStakes } from '../../types/engine'

/** What a ranked match in a season is worth to you, before it is played. */
export function Stakes({ stakes }: { stakes?: MatchStakes | null }) {
  if (!stakes) return null
  return (
    <p className="flex items-start gap-2 font-semibold tabular">
      <Trophy size={18} className="mt-0.5 shrink-0 text-cta" aria-hidden />
      {stakesText(stakes)}
    </p>
  )
}
