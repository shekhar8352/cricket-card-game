import type { KeyboardEvent, MouseEvent, ReactNode } from 'react'
import { Crown } from 'lucide-react'
import { Button } from '../ui/button'
import { Countdown } from './PausePanels'
import { cn } from '../../lib/cn'
import type { MatchDTO } from '../../types/engine'

/** The open call's timer. Against the bot only a review has one, and at zero the umpire's call stands. */
export function CallTimer({ m, who, compact }: { m: MatchDTO; who: 'you' | 'them'; compact?: boolean }) {
  const review = m.pending?.kind === 'review'
  if (m.isBot && !review) return null
  return <Countdown deadline={m.pending?.deadline} who={review ? 'umpire' : who} compact={compact} />
}

export function Header({ title, detail, m, who = 'you' }: { title: string; detail?: string; m: MatchDTO; who?: 'you' | 'them' }) {
  return (
    <div className="flex flex-wrap items-start justify-between gap-x-3 gap-y-1">
      <div className="min-w-0">
        <h2 className="font-display text-2xl font-bold leading-none">{title}</h2>
        {detail && <p className="text-sm text-muted mt-1">{detail}</p>}
      </div>
      <CallTimer m={m} who={who} />
    </div>
  )
}

export function Actions({ busy, canLock, onLock, onCaptain, botMayRead, note, err }: {
  busy: boolean; canLock?: boolean; onLock?: (e: MouseEvent<HTMLButtonElement>) => void; onCaptain: (e: MouseEvent<HTMLButtonElement>) => void; botMayRead?: boolean; note?: string; err: string
}) {
  return (
    // Stays in view at the bottom of the tray however much there is above it.
    <div className="sticky bottom-[calc(var(--panel-pb)*-1)] z-10 mb-[calc(var(--panel-pb)*-1)] -mx-3 px-3 pt-2 pb-[var(--panel-pb)] space-y-1.5 bg-card">
      {note && <p className="text-[0.8125rem] leading-tight text-muted">{note}</p>}
      {err && <p className="text-sm text-wicket" role="alert">{err}</p>}
      <div className="flex gap-2">
        {onLock && <Button disabled={busy || !canLock} onClick={onLock} className="flex-[1.2] normal-case tracking-normal">{busy ? 'Sending…' : 'Lock in call'}</Button>}
        <Button variant="outline" disabled={busy} onClick={onCaptain} className="flex-1 flex-col gap-0.5 px-2 py-1 text-[0.9375rem] leading-none">
          <span className="flex items-center gap-1.5"><Crown size={14} className="shrink-0" aria-hidden /> Captain decides</span>
          {botMayRead && <span className="text-xs font-normal text-muted">The bot may read it</span>}
        </Button>
      </div>
    </div>
  )
}

/** One of a few, picked by a tap or with the arrow keys. */
export function RadioRow({ label, className, children }: { label: string; className?: string; children: ReactNode }) {
  function onKeyDown(e: KeyboardEvent<HTMLDivElement>) {
    const step = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[e.key]
    if (!step) return
    const all = [...e.currentTarget.querySelectorAll<HTMLButtonElement>('[role=radio]')]
    const i = all.indexOf(document.activeElement as HTMLButtonElement)
    if (i < 0) return
    e.preventDefault()
    const to = all[(i + step + all.length) % all.length]
    to.focus()
    to.click()
  }
  return <div role="radiogroup" aria-label={label} onKeyDown={onKeyDown} className={className}>{children}</div>
}

/** One of the three calls. first: the one Tab reaches while none is picked. */
export function Tile({ on, first, onClick, name, captain }: { on: boolean; first: boolean; onClick: () => void; name: string; captain: boolean }) {
  return (
    <button
      type="button"
      role="radio"
      aria-checked={on}
      tabIndex={on || first ? 0 : -1}
      onClick={onClick}
      className={cn(
        'relative grid min-h-12 place-items-center rounded-xl border-2 px-1 text-center font-display text-lg font-bold leading-none cursor-pointer transition-colors',
        'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent',
        on ? 'border-cta bg-cta/15' : 'border-border hover:bg-black/5 dark:hover:bg-white/5',
      )}
    >
      {name}
      {captain && (
        <span className="absolute -top-2 right-1.5 grid size-4.5 place-items-center rounded-full bg-cta text-cta-fg">
          <Crown size={11} aria-hidden /> <span className="sr-only">Captain’s pick</span>
        </span>
      )}
    </button>
  )
}
