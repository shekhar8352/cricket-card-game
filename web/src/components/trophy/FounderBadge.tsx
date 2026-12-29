import { Landmark } from 'lucide-react'

/** The Hall of Fame Founder badge, under a player's name on the dark hero panels. It can't be earned again. */
export function FounderBadge() {
  return (
    <p className="mt-2 flex flex-wrap items-center gap-x-2 gap-y-1 text-sm">
      <span className="inline-flex items-center gap-1.5 rounded-full border border-[#ffd166]/50 bg-[#ffd166]/10 px-2.5 py-0.5 font-semibold text-[#ffd166]">
        <Landmark size={14} aria-hidden /> Hall of Fame Founder
      </span>
      <span className="text-white/75">Reached Hall of Fame before seasons began.</span>
    </p>
  )
}
