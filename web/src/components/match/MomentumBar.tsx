import { Sparkles } from 'lucide-react'
import { cn } from '../../lib/cn'
import { momentumWords } from '../../lib/tactics'

/** Steps that fill outward from the middle: towards you on the left, them on the right. bar: positive is towards you. */
export function MomentumMarks({ bar, max, words, extraUse, wide }: { bar: number; max: number; words: string; extraUse: string; wide?: boolean }) {
  const steps = Array.from({ length: max }, (_, i) => i + 1)
  const step = (i: number, on: boolean, cls: string) => (
    <span key={i} className={cn('h-2 rounded-sm transition-colors duration-500', wide ? 'w-6' : 'w-2.5', on ? cls : 'bg-white/15')} />
  )
  return (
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
  )
}

/** Momentum on the full scoreboard: the marks and what they say, on one line of fixed height. */
export function MomentumBar({ bar, max, opponent, extraUse }: {
  /** Positive is towards you. */
  bar: number
  max: number
  opponent: string
  /** Who holds an extra masterstroke use they can still play; "" for nobody. */
  extraUse: string
}) {
  const words = momentumWords(bar, max, opponent)
  return (
    <div className="flex h-8 items-center gap-3 border-t border-white/10 px-4 text-xs font-semibold text-white/75">
      <span className="shrink-0">Momentum</span>
      <MomentumMarks bar={bar} max={max} words={words} extraUse={extraUse} wide />
      {extraUse ? (
        <span className="ml-auto flex min-w-0 items-center gap-1 text-[#ffd166]" aria-hidden>
          <Sparkles size={12} className="shrink-0" />
          <span className="flex min-w-0">
            <span className="truncate">{extraUse}</span>
            <span className="shrink-0">: extra masterstroke use</span>
          </span>
        </span>
      ) : (
        <span className="ml-auto min-w-0 truncate" aria-hidden>{words}</span>
      )}
    </div>
  )
}
