import { useEffect, useRef, useState } from 'react'
import { motion, useReducedMotion } from 'framer-motion'
import { api } from '../../api/client'
import { Button } from '../ui/button'
import { ROLE_LABEL } from '../../lib/labels'
import { callErrorKind, handedLine, waitingLine, type PanelMode } from '../../lib/calls'
import type { EngineModel, MatchDTO, PlayerCard } from '../../types/engine'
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
}

/** The open call, docked at the bottom of the screen like a broadcast lower third. */
export function CallPanel(props: CallPanelProps) {
  const { m, mode, onDone } = props
  const reduce = useReducedMotion()
  const ref = useRef<HTMLElement>(null)
  const [height, setHeight] = useState(0)
  useEffect(() => {
    const el = ref.current
    if (!el) return
    const ro = new ResizeObserver(() => setHeight(el.offsetHeight))
    ro.observe(el)
    return () => ro.disconnect()
  }, [])

  return (
    <>
      {/* Keeps the end of the page scrollable clear of the docked panel. */}
      <div aria-hidden style={{ height }} />
      <motion.section
        ref={ref}
        aria-label="Your call"
        initial={reduce ? false : { y: 48, opacity: 0 }}
        animate={{ y: 0, opacity: 1 }}
        transition={{ duration: 0.2, ease: 'easeOut' }}
        className="fixed bottom-0 inset-x-0 md:left-60 z-30 px-2 sm:px-4"
      >
        <div className="mx-auto max-w-3xl glass rounded-t-2xl border-t-2 border-x border-cta border-x-border shadow-[0_-12px_32px_rgba(0,0,0,0.25)] max-h-[70svh] overflow-y-auto scroll-pb-32 p-3 sm:p-4 [--panel-pb:max(0.75rem,env(safe-area-inset-bottom))] pb-[var(--panel-pb)] sm:pb-[var(--panel-pb)] space-y-3">
          {mode === 'over' && <OverCall {...props} />}
          {mode === 'batter' && <BatterCall {...props} />}
          {mode === 'review' && <ReviewCall {...props} />}
          {mode === 'waiting' && <Waiting {...props} />}
          {m.canFinish && <FinishMatch m={m} onDone={onDone} />}
        </div>
      </motion.section>
    </>
  )
}

function BatterCall({ m, cards, outBatterId, onDone }: CallPanelProps) {
  const p = m.pending!
  const { busy, err, send } = useSend(m, onDone)
  const out = outBatterId ? cards.get(outBatterId)?.name : undefined
  return (
    <>
      <Header title="Pick your next batter" detail={`${out ? `${out} is out. ` : ''}Tap a batter to send them in.`} m={m} />
      <ol className="grid sm:grid-cols-2 gap-2">
        {(p.batters ?? []).map((id, i) => {
          const c = cards.get(id)
          return (
            <li key={id}>
              <button
                type="button"
                disabled={busy}
                onClick={() => send({ batter: id })}
                className="w-full flex items-center justify-between gap-2 rounded-xl border-2 border-border px-3 min-h-12 text-left cursor-pointer hover:border-cta hover:bg-cta/10 disabled:opacity-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent"
              >
                <span className="min-w-0">
                  <span className="block font-semibold truncate">{c?.name ?? 'Batter'}</span>
                  <span className="block text-xs text-muted">{c ? ROLE_LABEL[c.role] : ''}</span>
                </span>
                {i === 0 && <span className="shrink-0 rounded-md bg-cta/15 px-2 py-0.5 text-xs font-semibold text-amber-700 dark:text-cta">Next in order</span>}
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
        <button type="button" onClick={() => setOpen(true)} className="text-sm font-semibold text-muted underline underline-offset-4 cursor-pointer hover:text-fg min-h-9 px-1 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent rounded">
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
