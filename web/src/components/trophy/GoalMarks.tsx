import { Crown } from 'lucide-react'
import { cn } from '../../lib/cn'
import type { GoalMark } from '../../types/engine'

/** A mark for each season with enough goals for a retired legend, on the dark hero panels. Gold when every goal was done. */
export function GoalMarks({ marks }: { marks?: GoalMark[] }) {
  if (!marks?.length) return null
  return (
    <ul className="mt-2 flex flex-wrap gap-2 text-sm" aria-label="Season goals">
      {marks.map(({ season, all }) => (
        <li key={season} className={cn('inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 font-semibold', all ? 'border-[#ffd166] bg-[#ffd166] text-[#2a1c00]' : 'border-white/40 bg-white/10 text-white')}>
          <Crown size={14} aria-hidden /> {all ? `All Season ${season} goals` : `Season ${season} goals`}
        </li>
      ))}
    </ul>
  )
}
