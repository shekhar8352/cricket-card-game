import { Star } from 'lucide-react'

/** The Fully Trained badge beside a name in a list. The badge can't be earned again, so it matters which copy goes. */
export function TrainedBadge() {
  return (
    <span className="ml-1.5 inline-flex shrink-0 items-center gap-1 whitespace-nowrap text-xs font-semibold" title="Fully Trained">
      <Star size={13} className="text-cta" fill="currentColor" aria-hidden />
      <span className="sr-only">, </span>Fully Trained
    </span>
  )
}
