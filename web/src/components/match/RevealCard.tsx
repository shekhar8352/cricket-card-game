import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type ReactNode } from 'react'
import { Brain, Check, Crown, Eye, Hourglass, Sparkles, Swords } from 'lucide-react'
import { APPROACH, FIELD } from '../../lib/strategy'
import { cn } from '../../lib/cn'
import { readBy, readLine, type RevealView, type SentCall } from '../../lib/calls'
import { TacticCard } from './TacticCard'

/** How long your card takes to fly from the tray to the pitch, or back, at 1x. */
export const FLY_MS = 300
/** The reveal's beats at 1x, in ms; halved at 2x. Everything has stopped moving by 900. */
const BEAT = { turn: 300, theirs: 40, lift: 550, step: 200, counter: 650, next: 60 }

/**
 * The two calls for an over, lying on the pitch: yours once you lock it in and
 * theirs face down, then both turned over at the reveal to show who read whom.
 */
export function RevealCard({ state, reveal, sent, youBat, opponent, opponentReady, isBot, name, cardName, countered, speed, still, back }: {
  state: 'locked' | 'reveal'
  /** The calls as played: only for the reveal. */
  reveal: RevealView | null
  /** Your call as you sent it; null after a reload or a timeout. */
  sent: SentCall | null
  youBat: boolean
  opponent: string
  /** They have made their call. */
  opponentReady: boolean
  isBot: boolean
  name: (id: string) => string
  cardName: (code?: string) => string
  /** One card halving the other, in words; "" when neither does. */
  countered: string
  speed: 1 | 2
  /** Reduced motion: the same cards and words, nothing moves. */
  still: boolean
  /** The send failed: your card goes back to the tray. */
  back: boolean
}) {
  const t = (ms: number) => ms / speed
  const shown = state === 'reveal' && reveal
  const yourBack: Face = sent
    ? sent.captain
      ? { call: <><Crown size={18} className="shrink-0" aria-hidden /> Captain’s choice</> }
      : { call: (sent.youBat ? APPROACH[sent.approach ?? 'balanced'] : FIELD[sent.field ?? 'balanced']).label, stroke: sent.stroke }
    : { call: state === 'locked' ? 'Your call is in' : 'Your call' }
  let yours: Face | null = null
  let theirs: Face | null = null
  let yourCard: string | undefined = sent?.captain ? undefined : sent?.card
  let theirCard: string | undefined
  let read: ReturnType<typeof readBy> = 'none'
  if (shown) {
    const bat: Face = { call: APPROACH[reveal.approach ?? 'balanced'].label, stroke: reveal.masterstrokeBy === 'bat' ? reveal.masterstroke : undefined }
    const bowl: Face = {
      call: FIELD[reveal.field ?? 'balanced'].label,
      sub: `${name(reveal.bowlerId)} bowls`,
      stroke: reveal.masterstrokeBy === 'bowl' ? reveal.masterstroke : reveal.bowlStroke,
    }
    ;[yours, theirs] = youBat ? [bat, bowl] : [bowl, bat]
    // The bot reads a call left to your captain; the mark sits on its card.
    if (isBot && reveal.botRead) theirs.botRead = true
    ;[yourCard, theirCard] = youBat ? [reveal.batCard, reveal.bowlCard] : [reveal.bowlCard, reveal.batCard]
    read = readBy(reveal.approach, reveal.field, youBat)
  }
  const lines = shown ? [reveal.counter, countered].filter((l): l is string => !!l) : []
  // Whichever of yours lay in the tray flies from there: the tactic card, or else the call itself.
  const flyCard = !!sent?.from && !!yourCard && yourCard === sent.card

  return (
    // Announced by the page's live region (revealSummary, or the waiting line); this is what you see.
    <div
      className="pointer-events-none absolute inset-x-0 top-[21%] z-10 px-2"
      style={{ opacity: back ? 0 : 1, transition: `opacity ${t(FLY_MS)}ms ease-in` }}
    >
      <div className="mx-auto w-full max-w-sm">
        <div className="grid grid-cols-2 gap-2">
          <Side
            you
            back={<CallFace you owner="You" face={yourBack} />}
            face={yours && <CallFace you owner="You" face={yours} />}
            card={yourCard && (
              <Fly key={yourCard} from={flyCard ? sent?.from : undefined} ms={still ? 0 : t(FLY_MS)} back={back}>
                <TacticCard code={yourCard} name={cardName(yourCard)} tone="tactic" size="pitch" />
              </Fly>
            )}
            cardTurns={!!shown && !flyCard && yourCard !== sent?.card}
            fly={!flyCard && sent?.from ? sent.from : undefined}
            lifted={read === 'you'}
            at={0}
            t={t}
            still={still}
            back$={back}
          />
          <Side
            back={<TheirBack owner={opponent} ready={opponentReady || !!shown} />}
            face={theirs && <CallFace owner={opponent} face={theirs} />}
            card={theirCard && <TacticCard code={theirCard} name={cardName(theirCard)} tone="tactic" size="pitch" />}
            cardTurns
            lifted={read === 'them'}
            at={BEAT.theirs}
            t={t}
            still={still}
            back$={false}
          />
        </div>
        {shown && (
          <div className="mt-2 flex flex-col items-center gap-1.5">
            <Line at={BEAT.lift} t={t} still={still} cls={read === 'you' ? 'bg-success text-accent-fg' : read === 'them' ? 'bg-wicket text-wicket-fg' : 'bg-black/70 text-white'}>
              <Brain size={16} className="shrink-0" aria-hidden /> {readLine(read, opponent)}
            </Line>
            {lines.map((line, i) => (
              <Line key={line} at={BEAT.counter + i * BEAT.next} t={t} still={still} cls="bg-black/70 text-white">
                <Swords size={16} className="shrink-0" aria-hidden /> {line}
              </Line>
            ))}
          </div>
        )}
      </div>
    </div>
  )
}

interface Face {
  call: ReactNode
  sub?: string
  stroke?: string
  botRead?: boolean
}

/** One side: its call card, turned over at the reveal, and the tactic card lying on it. */
function Side({ you, back, face, card, cardTurns, fly, lifted, at, t, still, back$ }: {
  you?: boolean
  back: ReactNode
  face: ReactNode
  card: ReactNode
  /** The tactic card turns over with the call, rather than having been there already. */
  cardTurns: boolean
  /** Where the call card flies from, when it is the one that lay in the tray. */
  fly?: { x: number; y: number }
  lifted: boolean
  at: number
  t: (ms: number) => number
  still: boolean
  back$: boolean
}) {
  const turn = !!face && !still
  const beat = { '--at': `${t(at)}ms`, '--half': `${t(BEAT.turn - BEAT.theirs) / 2}ms` } as CSSProperties
  return (
    <div
      data-side={you ? 'you' : 'them'}
      className={cn('relative', lifted && !still && 'call-lift', lifted && 'drop-shadow-[0_10px_14px_rgba(0,0,0,0.35)]')}
      style={{ '--at': `${t(BEAT.lift)}ms`, '--beat': `${t(BEAT.step)}ms`, translate: lifted && still ? '0 -0.5rem' : undefined } as CSSProperties}
    >
      {card && (
        <div className={cn('absolute bottom-[calc(100%-0.5rem)] z-10', you ? 'left-1' : 'right-1', turn && cardTurns && 'call-turn-in')} style={beat}>
          {card}
        </div>
      )}
      <Fly from={fly} ms={still ? 0 : t(FLY_MS)} back={back$}>
        {face ? (
          <div className="relative">
            <div className={cn(turn && 'call-turn-in')} style={beat}>{face}</div>
            {turn && <div className="call-turn-out absolute inset-0" style={beat}>{back}</div>}
          </div>
        ) : back}
      </Fly>
    </div>
  )
}

/** Flies its child in from a point on screen when it first shows, and back there if the send fails. */
function Fly({ from, ms, back, children }: { from?: { x: number; y: number }; ms: number; back: boolean; children: ReactNode }) {
  const ref = useRef<HTMLDivElement>(null)
  // Where it came from and how fast, as it first showed: it lies still after that.
  const [start] = useState(() => ({ from, ms }))
  useLayoutEffect(() => {
    const el = ref.current
    if (!el?.animate || !start.from || !start.ms) return
    el.animate([{ transform: away(el, start.from), opacity: 0.7 }, { transform: 'none', opacity: 1 }], { duration: start.ms, easing: 'cubic-bezier(0.2, 0.8, 0.3, 1)' })
  }, [start])
  useEffect(() => {
    const el = ref.current
    if (!back || !el?.animate || !start.from || !start.ms) return
    el.animate([{ transform: 'none' }, { transform: away(el, start.from) }], { duration: start.ms, easing: 'ease-in', fill: 'forwards' })
  }, [back, start])
  return <div ref={ref}>{children}</div>
}

/** The move that takes an element from where it is back to a point on screen. */
function away(el: HTMLElement, to: { x: number; y: number }) {
  const r = el.getBoundingClientRect()
  return `translate(${to.x - (r.left + r.width / 2)}px, ${to.y - (r.top + r.height / 2)}px) scale(0.85)`
}

function CallFace({ owner, you, face }: { owner: string; you?: boolean; face: Face }) {
  return (
    <div
      className={cn(
        'flex min-h-28 flex-col gap-1 rounded-2xl border-2 p-3 shadow-xl backdrop-blur',
        you ? 'border-cta bg-[color-mix(in_srgb,var(--card-bg)_96%,transparent)]' : 'border-white/25 bg-black/70 text-white',
      )}
    >
      <span className={cn('truncate text-xs font-semibold', you ? 'text-amber-700 dark:text-cta' : 'text-white/75')}>{owner}</span>
      <span className="flex items-center gap-1.5 font-display text-2xl font-bold leading-none text-balance sm:text-3xl">{face.call}</span>
      {face.sub && <span className={cn('text-sm', you ? 'text-muted' : 'text-white/75')}>{face.sub}</span>}
      {(face.stroke || face.botRead) && (
        <span className="mt-auto flex flex-wrap gap-1 pt-1">
          {face.stroke && <Tag cls="bg-cta text-cta-fg"><Sparkles size={11} aria-hidden /> {face.stroke}</Tag>}
          {face.botRead && <Tag cls="bg-wicket text-wicket-fg"><Eye size={11} aria-hidden /> Read your captain’s call</Tag>}
        </span>
      )}
    </div>
  )
}

/** Their call, face down until the reveal. */
function TheirBack({ owner, ready }: { owner: string; ready: boolean }) {
  return (
    <div className="card-back flex min-h-28 flex-col gap-1 rounded-2xl border-2 border-white/25 bg-black/70 p-3 text-white shadow-xl backdrop-blur">
      <span className="truncate text-xs font-semibold text-white/75">{owner}</span>
      <span className="mt-auto flex items-center gap-2 font-display text-xl font-bold leading-none">
        {ready ? <Check size={18} className="shrink-0" aria-hidden /> : <Hourglass size={18} className="shrink-0" aria-hidden />}
        {ready ? 'Ready' : 'Choosing'}
      </span>
    </div>
  )
}

function Line({ at, t, still, cls, children }: { at: number; t: (ms: number) => number; still: boolean; cls: string; children: ReactNode }) {
  return (
    <p
      className={cn('flex w-fit items-center gap-1.5 rounded-full px-3 py-1 font-display text-lg font-bold leading-tight shadow-lg', !still && 'call-line', cls)}
      style={{ '--at': `${t(at)}ms`, '--beat': `${t(BEAT.step)}ms` } as CSSProperties}
    >
      {children}
    </p>
  )
}

function Tag({ cls, children }: { cls: string; children: ReactNode }) {
  return <span className={cn('inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 text-[0.6875rem] font-bold', cls)}>{children}</span>
}
