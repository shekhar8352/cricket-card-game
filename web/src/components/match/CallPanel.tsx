import { useEffect, useRef, useState, type ReactNode } from 'react'
import { motion, useReducedMotion } from 'framer-motion'
import { Crown, Sparkles } from 'lucide-react'
import { api } from '../../api/client'
import { Button } from '../ui/button'
import { Countdown } from './PausePanels'
import { cn } from '../../lib/cn'
import { ROLE_LABEL } from '../../lib/labels'
import { APPROACH, FIELD } from '../../lib/strategy'
import { callBody, callErrorKind, closeCallView, handedLine, waitingLine, type PanelMode, type Selection } from '../../lib/calls'
import type { Approach, EngineModel, FieldPlan, MatchDTO, PlayerCard } from '../../types/engine'

const SEND_FAILED = 'Couldn’t send your call. Check your connection and try again.'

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
        <div className="mx-auto max-w-3xl glass rounded-t-2xl border-t-2 border-x border-cta border-x-border shadow-[0_-12px_32px_rgba(0,0,0,0.25)] max-h-[70svh] overflow-y-auto p-3 sm:p-4 pb-[max(0.75rem,env(safe-area-inset-bottom))] space-y-3">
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

function useSend(m: MatchDTO, onDone: (next?: MatchDTO) => void) {
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  async function send(sel: Selection) {
    if (!m.pending) return
    setBusy(true)
    setErr('')
    try {
      onDone(await api.submitCall(m.id, callBody(m.pending.seq, sel)))
    } catch (e) {
      // Settled elsewhere (a timeout, another tab): the refetch shows what happened.
      if (callErrorKind(e as Error) === 'failed') setErr(SEND_FAILED)
      else onDone()
    } finally {
      setBusy(false)
    }
  }
  return { busy, err, send }
}

/** The open call's timer. Against the bot only a review has one, and at zero the umpire's call stands. */
function CallTimer({ m, who }: { m: MatchDTO; who: 'you' | 'them' }) {
  const review = m.pending?.kind === 'review'
  if (m.isBot && !review) return null
  return <Countdown deadline={m.pending?.deadline} who={review ? 'umpire' : who} />
}

function Header({ title, detail, m, who = 'you' }: { title: string; detail?: string; m: MatchDTO; who?: 'you' | 'them' }) {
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

function CaptainTag() {
  return (
    <span className="inline-flex items-center gap-1 text-[11px] font-semibold text-cta whitespace-nowrap">
      <Crown size={12} aria-hidden /> Captain’s pick
    </span>
  )
}

function Actions({ busy, canLock, onLock, onCaptain, note, err }: {
  busy: boolean; canLock?: boolean; onLock?: () => void; onCaptain: () => void; note?: string; err: string
}) {
  return (
    <div className="space-y-1.5">
      <div className="grid sm:grid-cols-2 gap-2">
        {onLock && <Button disabled={busy || !canLock} onClick={onLock}>{busy ? 'Sending…' : 'Lock in call'}</Button>}
        <Button variant="outline" disabled={busy} onClick={onCaptain} className={cn(!onLock && 'sm:col-span-2')}>
          <Crown size={16} aria-hidden /> Let my captain decide
        </Button>
      </div>
      {note && <p className="text-xs text-muted sm:text-right">{note}</p>}
      {err && <p className="text-sm text-wicket" role="alert">{err}</p>}
    </div>
  )
}

function Tile({ on, onClick, name, help, captain }: { on: boolean; onClick: () => void; name: string; help: string; captain: boolean }) {
  return (
    <button
      type="button"
      role="radio"
      aria-checked={on}
      onClick={onClick}
      className={cn(
        'flex flex-col items-start gap-1 rounded-xl border-2 p-2.5 sm:p-3 text-left cursor-pointer transition-colors min-h-24',
        'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent',
        on ? 'border-cta bg-cta/15' : 'border-border hover:bg-black/5 dark:hover:bg-white/5',
      )}
    >
      <span className="flex w-full flex-wrap items-center justify-between gap-1">
        <span className="font-display text-xl sm:text-2xl font-bold leading-none">{name}</span>
        {captain && <CaptainTag />}
      </span>
      <span className="text-xs sm:text-sm text-muted leading-snug">{help}</span>
    </button>
  )
}

function Group({ label, children, cols = 3 }: { label: string; children: ReactNode; cols?: 2 | 3 }) {
  return (
    <div role="radiogroup" aria-label={label}>
      <p className="text-sm font-semibold mb-1.5">{label}</p>
      <div className={cn('grid gap-2', cols === 3 ? 'grid-cols-3' : 'grid-cols-2 sm:grid-cols-3')}>{children}</div>
    </div>
  )
}

function OverCall({ m, cards, model, youBat, tendency, onDone }: CallPanelProps) {
  const p = m.pending!
  const { busy, err, send } = useSend(m, onDone)
  const name = (id?: string) => (id ? cards.get(id)?.name ?? 'A player' : '')
  const cap = p.captainCall ?? {}
  const bowlers = p.nextBowlers ?? []
  const [approach, setApproach] = useState<Approach>()
  const [field, setField] = useState<FieldPlan>()
  const [nextBowler, setNextBowler] = useState(cap.nextBowler && bowlers.includes(cap.nextBowler) ? cap.nextBowler : bowlers[0])
  const [stroke, setStroke] = useState(false)
  const move = p.stroke ? model?.masterstrokes.find((s) => s.code === p.stroke) : undefined
  const detail = youBat
    ? `${name(p.bowler)} bowls this over.${p.striker ? ` ${name(p.striker)} is on strike.` : ''}`
    : `${name(p.bowler)} bowls this over.`

  return (
    <>
      <Header title={`Your call for over ${p.over + 1}`} detail={detail} m={m} />
      {youBat ? (
        <Group label="How you bat">
          {(p.approaches ?? []).map((a) => (
            <Tile key={a} on={approach === a} onClick={() => setApproach(a)} name={APPROACH[a].label} help={APPROACH[a].help} captain={cap.approach === a} />
          ))}
        </Group>
      ) : (
        <>
          <Group label="Your field">
            {(p.fields ?? []).map((f) => (
              <Tile key={f} on={field === f} onClick={() => setField(f)} name={FIELD[f].label} help={FIELD[f].help} captain={cap.field === f} />
            ))}
          </Group>
          {bowlers.length > 0 && (
            <div role="radiogroup" aria-label="Bowls the next over">
              <p className="text-sm font-semibold mb-1.5">Bowls the next over</p>
              <div className="flex flex-wrap gap-2">
                {bowlers.map((id) => (
                  <button
                    key={id}
                    type="button"
                    role="radio"
                    aria-checked={nextBowler === id}
                    onClick={() => setNextBowler(id)}
                    className={cn(
                      'inline-flex items-center gap-2 rounded-full border-2 px-3 min-h-10 text-sm cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent',
                      nextBowler === id ? 'border-cta bg-cta/15 font-semibold' : 'border-border hover:bg-black/5 dark:hover:bg-white/5',
                    )}
                  >
                    {name(id)}
                    <span className="text-xs text-muted capitalize">{cards.get(id)?.bowlType}</span>
                    {cap.nextBowler === id && <Crown size={12} className="text-cta" aria-label="Captain’s pick" />}
                  </button>
                ))}
              </div>
            </div>
          )}
        </>
      )}
      {p.stroke && (
        <button
          type="button"
          aria-pressed={stroke}
          onClick={() => setStroke((s) => !s)}
          className={cn(
            'w-full flex items-start gap-3 rounded-xl border-2 p-2.5 text-left cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent',
            stroke ? 'border-cta bg-cta/15' : 'border-dashed border-border hover:bg-black/5 dark:hover:bg-white/5',
          )}
        >
          <Sparkles size={18} className={cn('mt-0.5 shrink-0', stroke ? 'text-cta' : 'text-muted')} aria-hidden />
          <span className="min-w-0 flex-1">
            <span className="flex flex-wrap items-center gap-x-2 font-semibold">
              Play {move?.name ?? 'your masterstroke'} this over {cap.stroke && <CaptainTag />}
            </span>
            {move?.description && <span className="block text-sm text-muted">{move.description}</span>}
          </span>
        </button>
      )}
      {tendency && <p className="text-sm text-muted">{tendency}</p>}
      <Actions
        busy={busy}
        err={err}
        canLock={youBat ? !!approach : !!field}
        onLock={() => send(youBat ? { approach, stroke } : { field, nextBowler, stroke })}
        onCaptain={() => send({ captain: true })}
        note={p.botMayRead ? 'The bot may read your captain’s call.' : undefined}
      />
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
                {i === 0 && <span className="shrink-0 rounded-md bg-cta/15 px-2 py-0.5 text-xs font-semibold text-cta">Next in order</span>}
              </button>
            </li>
          )
        })}
      </ol>
      <Actions busy={busy} err={err} onCaptain={() => send({ captain: true })} />
    </>
  )
}

/** A close call your side may review. The umpire's call, what the replay suggests, and yes or no. */
function ReviewCall({ m, cards, onDone }: CallPanelProps) {
  const r = m.pending?.review
  const { busy, err, send } = useSend(m, onDone)
  const view = r
    ? closeCallView(r, cards.get(r.ball.strikerId)?.name ?? 'The batter', cards.get(r.ball.bowlerId)?.name ?? 'the bowler')
    : { title: 'Review the call?', detail: '' }
  return (
    <>
      <Header title={view.title} detail={view.detail} m={m} />
      <div className="grid grid-cols-2 gap-2">
        <Button disabled={busy} onClick={() => send({ review: true })}>Review it</Button>
        <Button variant="outline" disabled={busy} onClick={() => send({ review: false })}>Accept the call</Button>
      </div>
      <Actions busy={busy} err={err} note="You have 1 review this innings. You keep it if the call is overturned." onCaptain={() => send({ captain: true })} />
    </>
  )
}

function Waiting({ m, model, opponent }: CallPanelProps) {
  const p = m.pending!
  const captain = handedLine(m.captainPlays, model?.calls?.missedInARow)
  const line = waitingLine(p, opponent)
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
