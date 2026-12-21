import type { ReactNode } from 'react'
import { Crown } from 'lucide-react'
import { Button } from '../ui/button'
import { Countdown } from './PausePanels'
import { cn } from '../../lib/cn'
import type { MatchDTO } from '../../types/engine'

/** The open call's timer. Against the bot only a review has one, and at zero the umpire's call stands. */
export function CallTimer({ m, who }: { m: MatchDTO; who: 'you' | 'them' }) {
  const review = m.pending?.kind === 'review'
  if (m.isBot && !review) return null
  return <Countdown deadline={m.pending?.deadline} who={review ? 'umpire' : who} />
}

export function Header({ title, detail, m, who = 'you' }: { title: string; detail?: string; m: MatchDTO; who?: 'you' | 'them' }) {
  return (
    <div className="flex flex-wrap items-start justify-between gap-x-3 gap-y-1">
      <div className="min-w-0">
        <h2 className="font-display text-2xl sm:text-3xl font-bold leading-none">{title}</h2>
        {detail && <p className="text-sm text-muted mt-1">{detail}</p>}
      </div>
      <CallTimer m={m} who={who} />
    </div>
  )
}

/** Marks what your captain would choose. short: only the crown on a phone. */
export function CaptainTag({ short }: { short?: boolean }) {
  return (
    <span className="inline-flex items-center gap-1 text-[11px] font-semibold text-amber-700 dark:text-cta whitespace-nowrap">
      <Crown size={short ? 14 : 12} aria-hidden /> <span className={cn(short && 'sr-only sm:not-sr-only')}>Captain’s pick</span>
    </span>
  )
}

export function Actions({ busy, canLock, onLock, onCaptain, note, err }: {
  busy: boolean; canLock?: boolean; onLock?: () => void; onCaptain: () => void; note?: string; err: string
}) {
  return (
    // Stays in view at the bottom of the panel however much there is above it.
    <div className="sticky bottom-[calc(var(--panel-pb)*-1)] mb-[calc(var(--panel-pb)*-1)] -mx-3 sm:-mx-4 px-3 sm:px-4 pt-2 pb-[var(--panel-pb)] space-y-1.5 bg-[var(--card-bg)] border-t border-border">
      <div className="grid grid-cols-2 gap-2">
        {onLock && <Button disabled={busy || !canLock} onClick={onLock}>{busy ? 'Sending…' : 'Lock in call'}</Button>}
        <Button variant="outline" disabled={busy} onClick={onCaptain} className={cn('px-2 leading-tight', !onLock && 'col-span-2')}>
          <Crown size={16} className="shrink-0" aria-hidden /> Let my captain decide
        </Button>
      </div>
      {note && <p className="text-xs text-muted sm:text-right">{note}</p>}
      {err && <p className="text-sm text-wicket" role="alert">{err}</p>}
    </div>
  )
}

export function Tile({ on, onClick, name, help, captain }: { on: boolean; onClick: () => void; name: string; help: string; captain: boolean }) {
  return (
    <button
      type="button"
      role="radio"
      aria-checked={on}
      onClick={onClick}
      className={cn(
        'flex flex-col items-start gap-1 rounded-xl border-2 p-2.5 sm:p-3 text-left cursor-pointer transition-colors min-h-16 sm:min-h-24',
        'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent',
        on ? 'border-cta bg-cta/15' : 'border-border hover:bg-black/5 dark:hover:bg-white/5',
      )}
    >
      <span className="flex w-full flex-wrap items-center justify-between gap-1">
        <span className="font-display text-xl sm:text-2xl font-bold leading-none">{name}</span>
        {captain && <CaptainTag short />}
      </span>
      {/* On a phone the odds below say the same thing in less room. */}
      <span className="hidden sm:block text-sm text-muted leading-snug">{help}</span>
    </button>
  )
}

export function Group({ label, children, cols = 3 }: { label: string; children: ReactNode; cols?: 2 | 3 }) {
  return (
    <div role="radiogroup" aria-label={label}>
      <p className="text-sm font-semibold mb-1.5">{label}</p>
      <div className={cn('grid gap-2', cols === 3 ? 'grid-cols-3' : 'grid-cols-2 sm:grid-cols-3')}>{children}</div>
    </div>
  )
}
