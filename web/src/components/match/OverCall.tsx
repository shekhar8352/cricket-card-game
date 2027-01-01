import { useState, type MouseEvent, type ReactNode } from 'react'
import { ChevronDown, Crown } from 'lucide-react'
import { shortName } from '../../lib/cardStats'
import { cn } from '../../lib/cn'
import { APPROACH, FIELD } from '../../lib/strategy'
import { counterNote, handView, oddsRow, opponentHolds } from '../../lib/tactics'
import type { Approach, FieldPlan } from '../../types/engine'
import type { Selection } from '../../lib/calls'
import type { CallPanelProps } from './CallPanel'
import { Actions, CallTimer, RadioRow, Tile } from './callParts'
import { HandPicker } from './HandPicker'
import { OddsStrip } from './OddsStrip'
import { useSend } from './useSend'
import { callTip } from '../../lib/guide'
import { Tip } from '../guide/Tip'
import { useTips } from '../guide/useTips'

/** Your call for the coming over: how you bat or your field, its odds, your cards, and who bowls next. */
export function OverCall({ m, cards, model, youBat, opponent, tendency, onDone, onPick, onSent }: CallPanelProps) {
  const p = m.pending!
  const { busy, err, send } = useSend(m, onDone, () => onSent?.(null))
  const cap = p.captainCall ?? {}
  const bowlers = p.nextBowlers ?? []
  const attack = [p.bowler, ...bowlers].map((id) => (id && cards.get(id)?.name) || '')
  const last = (id?: string) => {
    const name = id && cards.get(id)?.name
    return name ? shortName(name, attack) : id ? 'A player' : ''
  }
  const [approach, setApproach] = useState<Approach>()
  const [field, setField] = useState<FieldPlan>()
  const [nextBowler, setNextBowler] = useState(cap.nextBowler && bowlers.includes(cap.nextBowler) ? cap.nextBowler : bowlers[0])
  const [stroke, setStroke] = useState(false)
  const [card, setCard] = useState('')
  // Which of the two the line under the cards is about: the one tapped last.
  const [about, setAbout] = useState<'card' | 'move'>('card')
  const [scout, setScout] = useState(false)

  const [yours, theirs] = m.youAreHome ? (['home', 'away'] as const) : (['away', 'home'] as const)
  const move = p.stroke ? model?.masterstrokes.find((s) => s.code === p.stroke) : undefined
  const call = youBat ? approach : field
  const hand = handView({ held: m.hands?.[yours], playable: p.cards, captainCard: cap.card, model })
  const picked = hand.find((c) => c.code === card)
  // One tip a call: closing it doesn't bring up the next one until the next over.
  const tips = useTips()
  const [tipDone, setTipDone] = useState(false)
  const tip = tipDone ? null : callTip({ bot: m.isBot, youBat, cards: hand.length > 0, bowlers: !youBat && bowlers.length > 1, botReads: !!p.botMayRead }, tips.seen, tips.finished)
  function closeTip() {
    if (tip) tips.close(tip)
    setTipDone(true)
  }
  const aboutMove = stroke && (about === 'move' || !picked)
  const info = aboutMove
    ? { text: move?.description ?? '', note: undefined }
    : picked
      ? { text: picked.description, note: counterNote(card, m.hands?.[theirs], p.bowler ? cards.get(p.bowler)?.bowlType : undefined, opponent, model) }
      : { text: hand.length ? 'One card an over. Each card plays once.' : 'Your masterstroke. Tap it to play it this over.' }

  // Puts your call on the pitch as it goes: from your tactic card, else the call you picked, else the button.
  function lockIn(e: MouseEvent<HTMLButtonElement>, sel: Selection) {
    const tray = e.currentTarget.closest('[aria-label="Your call"]')
    const mine = !('captain' in sel)
    const from = (mine && card && tray?.querySelector(`[data-card="${card}"]`))
      || (mine && tray?.querySelector('[role=radiogroup][aria-label="How you bat"], [role=radiogroup][aria-label="Your field"]')?.querySelector('[aria-checked=true]'))
      || e.currentTarget
    const r = from.getBoundingClientRect()
    onSent?.({
      innings: p.innings, over: p.over, youBat, captain: !mine,
      ...(mine ? { approach, field, card: card || undefined, stroke: stroke ? move?.name ?? 'Masterstroke' : undefined } : {}),
      from: { x: r.left + r.width / 2, y: r.top + r.height / 2 },
    })
    send(sel)
    closeTip()
  }

  return (
    <>
      <div className="-mt-1.5 -mb-1 flex items-center gap-2 lg:my-0">
        <h2 className="shrink-0 font-display text-2xl font-bold leading-none">Over {p.over + 1}</h2>
        <p className="min-w-0 flex-1 truncate text-sm text-muted">{last(p.bowler)} bowls{youBat && p.striker && ` to ${last(p.striker)}`}</p>
        <CallTimer m={m} who="you" compact />
        <button
          type="button"
          aria-expanded={scout}
          aria-controls="scout"
          onClick={() => setScout((s) => !s)}
          className="lg:hidden inline-flex min-h-11 shrink-0 items-center gap-0.5 rounded-lg px-1.5 text-sm font-semibold cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent"
        >
          Scout <ChevronDown size={16} className={cn('transition-transform', scout && 'rotate-180')} aria-hidden />
        </button>
      </div>
      <Scout open={scout}>
        {[opponentHolds(m.hands?.[theirs], !!m.reviewsLeft?.[theirs], opponent, model), tendency, !!p.odds?.length && `The odds leave out ${opponent}’s card and any masterstroke.`]
          .filter(Boolean).map((line) => <p key={String(line)}>{line}</p>)}
      </Scout>
      {tip && <Tip id={tip} onClose={closeTip} onSkipAll={tips.skipAll} />}
      <RadioRow label={youBat ? 'How you bat' : 'Your field'} className="grid grid-cols-3 gap-2">
        {youBat
          ? (p.approaches ?? []).map((a, i) => <Tile key={a} on={approach === a} first={!approach && i === 0} onClick={() => { setApproach(a); onPick?.({ approach: a }) }} name={APPROACH[a].label} captain={cap.approach === a} />)
          : (p.fields ?? []).map((f, i) => <Tile key={f} on={field === f} first={!field && i === 0} onClick={() => { setField(f); onPick?.({ field: f }) }} name={FIELD[f].label} captain={cap.field === f} />)}
      </RadioRow>
      {p.odds && p.odds.length > 0 && (
        <OddsStrip
          row={call ? oddsRow(p.odds, card, youBat, call) : null}
          call={call ? (youBat ? APPROACH : FIELD)[call].label : ''}
          youBat={youBat}
          theirLabel={(c) => (youBat ? FIELD : APPROACH)[c].label}
        />
      )}
      <HandPicker
        hand={hand}
        picked={card}
        onPick={(c) => { setCard(c); setAbout('card') }}
        move={p.stroke ? {
          name: move?.name ?? 'Masterstroke',
          description: move?.description ?? '',
          captain: !!cap.stroke,
          extraUse: !!m.momentum?.charged[yours],
          on: stroke,
          toggle: () => { setStroke((s) => !s); setAbout('move') },
        } : undefined}
        info={info}
      />
      {!youBat && bowlers.length > 0 && (
        <div className="flex items-center gap-2">
          <span className="shrink-0 text-[0.8125rem] font-semibold" aria-hidden>Next over</span>
          <RadioRow label="Bowls the next over" className="chip-scroll -my-0.5 flex min-w-0 gap-1.5 overflow-x-auto p-0.5">
            {bowlers.map((id) => (
              <button
                key={id}
                type="button"
                role="radio"
                aria-checked={nextBowler === id}
                tabIndex={nextBowler === id ? 0 : -1}
                onClick={() => setNextBowler(id)}
                className={cn(
                  'inline-flex min-h-11 items-center gap-1.5 rounded-full border-2 px-3 text-sm cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent',
                  nextBowler === id ? 'border-cta bg-cta/15 font-semibold' : 'border-border hover:bg-black/5 dark:hover:bg-white/5',
                )}
              >
                {last(id)}
                <span className="text-xs text-muted">{cards.get(id)?.bowlType}</span>
                {cap.nextBowler === id && <Crown size={12} className="text-amber-700 dark:text-cta" aria-label="Captain’s pick" />}
              </button>
            ))}
          </RadioRow>
        </div>
      )}
      <Actions
        busy={busy}
        err={err}
        canLock={!!call}
        onLock={(e) => lockIn(e, youBat ? { approach, stroke, card } : { field, nextBowler, stroke, card })}
        onCaptain={(e) => lockIn(e, { captain: true })}
        botMayRead={p.botMayRead}
      />
    </>
  )
}

/** What you know about the opponent. Always open where there is room for it. */
function Scout({ open, children }: { open: boolean; children: ReactNode }) {
  return <div id="scout" className={cn('space-y-1 text-sm leading-snug text-muted lg:block', !open && 'hidden')}>{children}</div>
}
