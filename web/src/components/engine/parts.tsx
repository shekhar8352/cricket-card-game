import type { ReactNode } from 'react'
import { cn } from '../../lib/cn'
import type { WeightDelta } from '../../types/engine'
import { DELTA_KEYS, DELTA_LABEL } from './deltas'

export function Section({ id, icon, title, lede, children }: { id: string; icon: ReactNode; title: string; lede?: string; children: ReactNode }) {
  return (
    <section id={id} aria-labelledby={`${id}-h`} className="scroll-mt-24">
      <h2 id={`${id}-h`} className="flex items-center gap-2.5 font-display text-3xl sm:text-4xl font-bold uppercase">
        <span className="grid place-items-center w-10 h-10 rounded-xl bg-accent/15 text-accent">{icon}</span>
        {title}
      </h2>
      {lede && <p className="text-muted text-lg mt-2 max-w-3xl">{lede}</p>}
      <div className="mt-5 space-y-4">{children}</div>
    </section>
  )
}

/** Labeled, non-zero weight changes, e.g. "Wicket +4". Good for/bad for the batter is colour coded. */
export function DeltaChips({ d }: { d: WeightDelta }) {
  const items = DELTA_KEYS.filter((k) => d[k])
  return (
    <div className="flex flex-wrap gap-1.5 mt-2">
      {items.map((k) => {
        const v = d[k]
        const goodForBatter = k === 'wicket' || k === 'dot' ? v < 0 : v > 0
        return (
          <span key={k} className={cn('rounded-md px-2 py-0.5 text-xs font-bold tabular', goodForBatter ? 'bg-success/15 text-success' : 'bg-wicket/15 text-wicket')}>
            {k === 'wicket' ? 'Wicket' : k === 'dot' ? 'Dot' : `${DELTA_LABEL[k]}s`} {v > 0 ? `+${v}` : v}
          </span>
        )
      })}
    </div>
  )
}

export function Table({ children, caption }: { children: ReactNode; caption: string }) {
  return (
    <div className="overflow-x-auto rounded-2xl border border-border glass">
      <table className="w-full text-sm">
        <caption className="sr-only">{caption}</caption>
        {children}
      </table>
    </div>
  )
}
