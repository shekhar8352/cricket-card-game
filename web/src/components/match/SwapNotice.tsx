import { ArrowLeftRight } from 'lucide-react'
import { swapNote, type Swap } from '../../lib/plan'
import type { PlayerCard } from '../../types/engine'

/** Says which cards were swapped in a saved team that broke the team rules. */
export function SwapNotice({ swaps, byId }: { swaps?: Swap[]; byId: Record<string, PlayerCard> }) {
  const note = swapNote(swaps, byId)
  if (!note) return null
  return (
    <div className="flex items-center gap-3 rounded-2xl border border-cta/60 bg-cta/10 px-4 py-3 text-sm sm:text-base" role="status">
      <ArrowLeftRight size={20} className="text-cta shrink-0" aria-hidden />
      <p>{note} Save to keep this team.</p>
    </div>
  )
}
