import { useEffect, useRef, useState } from 'react'
import { motion, useReducedMotion } from 'framer-motion'
import { api } from '../../api/client'
import { Button } from '../ui/button'
import { ROLE_LABEL } from '../../lib/labels'
import { callErrorKind, handedLine, waitingLine, type PanelMode, type SentCall } from '../../lib/calls'
import type { Approach, EngineModel, FieldPlan, MatchDTO, PlayerCard } from '../../types/engine'
import { Actions, CallTimer, Header } from './callParts'
import { OverCall } from './OverCall'
import { ReviewCall } from './ReviewCall'
import { SEND_FAILED, useSend } from './useSend'

export interface CallPanelProps {
  m: MatchDTO
  mode: Exclude<PanelMode, 'none'>
  cards: Map<string, PlayerCard>
  model?: EngineModel
  youBat: boolean
  opponent: string
  /** The batter just out, for the next-batter pick. */
  outBatterId?: string
  /** One line on the opponent's calls so far. */
  tendency: string
  /** next: the match the server sent back; none: refetch it. */
  onDone: (next?: MatchDTO) => void
  /** Called with the tray's height as it changes, and with 0 once it closes, so the pitch can take the rest. */
  onHeight: (px: number) => void
  /** How you bat or your field, each time you tap one, so the pitch can show it. */
  onPick?: (picked: { approach?: Approach; field?: FieldPlan }) => void
  /** Your over call as you lock it in, so the pitch can show it; null when it failed to send. */
  onSent?: (sent: SentCall | null) => void
}

/** The open call: a tray along the bottom of the screen, or the top of the right column from 1024 px. */
export function CallPanel(props: CallPanelProps) {
  const { m, mode, onDone, onHeight } = props
  const reduce = useReducedMotion()
  const ref = useRef<HTMLElement>(null)
  useEffect(() => {
    const el = ref.current
    if (!el) return
    const ro = new ResizeObserver(() => onHeight(Math.ceil(el.getBoundingClientRect().height)))
    ro.observe(el)
    return () => { ro.disconnect(); onHeight(0) }
  }, [onHeight])

  return (
    <motion.section
      ref={ref}
      aria-label="Your call"
      initial={reduce ? false : { y: 48, opacity: 0 }}
      animate={{ y: 0, opacity: 1 }}
      transition={{ duration: 0.2, ease: 'easeOut' }}
      className="fixed bottom-0 inset-x-0 z-30 md:left-60 md:px-4 lg:static lg:z-auto lg:px-0"
    >
      <div className="call-tray mx-auto max-w-3xl bg-card rounded-t-2xl border-t-2 border-cta shadow-[0_-12px_32px_rgba(0,0,0,0.25)] lg:rounded-2xl lg:border-2 lg:shadow-none overflow-y-auto overscroll-contain scroll-pb-32 p-3 [--panel-pb:max(0.75rem,env(safe-area-inset-bottom))] pb-[var(--panel-pb)] space-y-2">
        {mode === 'over' && <OverCall {...props} />}
        {mode === 'batter' && <BatterCall {...props} />}
        {mode === 'review' && <ReviewCall {...props} />}
        {mode === 'waiting' && <Waiting {...props} />}
        {m.canFinish && <FinishMatch m={m} onDone={onDone} />}
      </div>
    </motion.section>
  )
}

function BatterCall({ m, cards, outBatterId, onDone }: CallPanelProps) {
  const p = m.pending!
  const { busy, err, send } = useSend(m, onDone)
  const out = outBatterId ? cards.get(outBatterId)?.name : undefined
  return (
    <>
      <Header title="Pick your next batter" detail={`${out ? `${out} is out. ` : ''}Tap a batter to send them in.`} m={m} />
      <ol className="grid grid-cols-2 gap-2">
        {(p.batters ?? []).map((id, i) => {
          const c = cards.get(id)
          return (
            <li key={id}>
              <button
                type="button"
                disabled={busy}
                onClick={() => send({ batter: id })}
                className="h-full w-full rounded-xl border-2 border-border px-3 py-1.5 min-h-12 text-left leading-tight cursor-pointer hover:border-cta hover:bg-cta/10 disabled:opacity-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent"
              >
                <span className="block font-semibold truncate">{c?.name ?? 'Batter'}</span>
                <span className="block text-xs text-muted">
                  {c ? ROLE_LABEL[c.role] : ''}{i === 0 && <span className="font-semibold text-amber-700 dark:text-cta"> Next in order</span>}
                </span>
              </button>
            </li>
          )
        })}
      </ol>
      <Actions busy={busy} err={err} onCaptain={() => send({ captain: true })} />
    </>
  )
}

function Waiting(props: CallPanelProps) {
  const { m, model, opponent } = props
  const p = m.pending!
  const captain = handedLine(m.captainPlays, model?.calls?.missedInARow)
  const line = waitingLine(p, opponent)
  if (p.review) {
    return (
      <>
        <ReviewCall {...props} />
        {captain && <p className="text-sm text-muted">{captain}</p>}
      </>
    )
  }
  return (
    <div className="flex flex-wrap items-center justify-between gap-2">
      <p className="font-display text-xl font-bold flex items-center gap-2"><span className="live-dot" aria-hidden /> {line}</p>
      <CallTimer m={m} who="them" />
      {captain && <p className="w-full text-sm text-muted">{captain}</p>}
    </div>
  )
}

/** Hands the rest of your calls to your captain once the result is settled. Asks once first. */
export function FinishMatch({ m, onDone }: { m: MatchDTO; onDone: (next?: MatchDTO) => void }) {
  const [open, setOpen] = useState(false)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  async function finish() {
    setBusy(true)
    setErr('')
    try {
      onDone(await api.finishMatch(m.id))
    } catch (e) {
      if (callErrorKind(e as Error) === 'failed') setErr((e as Error).message || SEND_FAILED)
      else onDone()
    } finally {
      setBusy(false)
    }
  }
  if (!open) {
    return (
      <div className="flex justify-end">
        <button type="button" onClick={() => setOpen(true)} className="text-sm font-semibold text-muted underline underline-offset-4 cursor-pointer hover:text-fg min-h-11 px-1 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent rounded">
          Finish the match
        </button>
      </div>
    )
  }
  return (
    <div
      role="alertdialog"
      aria-labelledby="finish-h"
      aria-describedby="finish-d"
      onKeyDown={(e) => e.key === 'Escape' && setOpen(false)}
      className="rounded-xl border border-border bg-[var(--card-bg)] p-3 space-y-2"
    >
      <p id="finish-h" className="font-display text-xl font-bold">Finish the match?</p>
      <p id="finish-d" className="text-sm text-muted">
        {m.isBot
          ? 'Your captain makes the rest of your calls. The result looks settled, so there’s no penalty and the bot gets no read.'
          : 'Your captain makes the rest of your calls. The result looks settled, so there’s no penalty.'}
      </p>
      <div className="flex flex-wrap gap-2">
        <Button disabled={busy} onClick={finish}>{busy ? 'Finishing…' : 'Finish the match'}</Button>
        <Button variant="outline" disabled={busy} onClick={() => setOpen(false)} autoFocus>Keep playing</Button>
      </div>
      {err && <p className="text-sm text-wicket" role="alert">{err}</p>}
    </div>
  )
}
