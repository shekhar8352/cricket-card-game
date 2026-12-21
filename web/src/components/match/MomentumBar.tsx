import { Sparkles } from 'lucide-react'
import { cn } from '../../lib/cn'
import { momentumWords } from '../../lib/tactics'

/**
 * Momentum on the scoreboard: steps fill outward from the middle, towards you
 * on the left or them on the right. One line of fixed height.
 */
export function MomentumBar({ bar, max, opponent, extraUse }: {
  /** Positive is towards you. */
  bar: number
  max: number
  opponent: string
  /** Who holds an extra masterstroke use they can still play; "" for nobody. */
  extraUse: string
}) {
  const words = momentumWords(bar, max, opponent)
  const steps = Array.from({ length: max }, (_, i) => i + 1)
  const step = (i: number, on: boolean, cls: string) => (
    <span key={i} className={cn('h-2 w-4 sm:w-6 rounded-sm transition-colors duration-500', on ? cls : 'bg-white/10')} />
  )
  return (
    <div className="flex items-center gap-2 sm:gap-3 h-8 px-3 sm:px-4 border-t border-white/10 text-xs font-semibold text-white/75">
      <span className="shrink-0">Momentum</span>
      <span
        role="meter"
        aria-label="Momentum"
        aria-valuemin={-max}
        aria-valuemax={max}
        aria-valuenow={bar}
        aria-valuetext={extraUse ? `${words}. ${extraUse}: extra masterstroke use` : words}
        className="flex shrink-0 items-center gap-0.5"
      >
        {[...steps].reverse().map((i) => step(i, bar >= i, 'bg-[#5ff0a8]'))}
        <span className="mx-0.5 h-3.5 w-px bg-white/50" aria-hidden />
        {steps.map((i) => step(-i, bar <= -i, 'bg-[#ff7a7a]'))}
      </span>
      {extraUse ? (
        <span className="ml-auto min-w-0 flex items-center gap-1 text-[#ffd166]" aria-hidden>
          <Sparkles size={12} className="shrink-0" />
          <span className="min-w-0 flex">
            <span className="truncate">{extraUse}</span>
            <span className="shrink-0">: extra <span className="hidden sm:inline">masterstroke </span>use</span>
          </span>
        </span>
      ) : (
        <span className="ml-auto min-w-0 truncate" aria-hidden>{words}</span>
      )}
    </div>
  )
}
