import { useState } from 'react'
import { Crown, Sparkles } from 'lucide-react'
import { cn } from '../../lib/cn'
import { APPROACH, FIELD } from '../../lib/strategy'
import { counterNote, handView, oddsRow, opponentHolds } from '../../lib/tactics'
import type { Approach, FieldPlan } from '../../types/engine'
import type { CallPanelProps } from './CallPanel'
import { Actions, CaptainTag, Group, Header, Tile } from './callParts'
import { HandPicker } from './HandPicker'
import { OddsStrip } from './OddsStrip'
import { useSend } from './useSend'

/** Your call for the coming over: how you bat or your field, its odds, a tactic card, and your masterstroke. */
export function OverCall({ m, cards, model, youBat, opponent, tendency, onDone }: CallPanelProps) {
  const p = m.pending!
  const { busy, err, send } = useSend(m, onDone)
  const name = (id?: string) => (id ? cards.get(id)?.name ?? 'A player' : '')
  const cap = p.captainCall ?? {}
  const bowlers = p.nextBowlers ?? []
  const [approach, setApproach] = useState<Approach>()
  const [field, setField] = useState<FieldPlan>()
  const [nextBowler, setNextBowler] = useState(cap.nextBowler && bowlers.includes(cap.nextBowler) ? cap.nextBowler : bowlers[0])
  const [stroke, setStroke] = useState(false)
  const [card, setCard] = useState('')

  const [yours, theirs] = m.youAreHome ? (['home', 'away'] as const) : (['away', 'home'] as const)
  const move = p.stroke ? model?.masterstrokes.find((s) => s.code === p.stroke) : undefined
  const call = youBat ? approach : field
  const detail = youBat
    ? `${name(p.bowler)} bowls this over.${p.striker ? ` ${name(p.striker)} is on strike.` : ''}`
    : `${name(p.bowler)} bowls this over.`
  const holds = opponentHolds(m.hands?.[theirs], !!m.reviewsLeft?.[theirs], opponent, model)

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
        <Group label="Your field">
          {(p.fields ?? []).map((f) => (
            <Tile key={f} on={field === f} onClick={() => setField(f)} name={FIELD[f].label} help={FIELD[f].help} captain={cap.field === f} />
          ))}
        </Group>
      )}
      {p.odds && p.odds.length > 0 && (
        <OddsStrip
          row={call ? oddsRow(p.odds, card, youBat, call) : null}
          call={call ? (youBat ? APPROACH : FIELD)[call].label : ''}
          youBat={youBat}
          opponent={opponent}
          theirLabel={(c) => (youBat ? FIELD : APPROACH)[c].label}
        />
      )}
      <HandPicker
        hand={handView({ held: m.hands?.[yours], playable: p.cards, captainCard: cap.card, model })}
        picked={card}
        onPick={setCard}
        note={counterNote(card, m.hands?.[theirs], p.bowler ? cards.get(p.bowler)?.bowlType : undefined, opponent, model)}
      />
      {(holds || tendency) && (
        <div className="text-sm text-muted leading-snug">
          {holds && <p>{holds}</p>}
          {tendency && <p>{tendency}</p>}
        </div>
      )}
      {!youBat && bowlers.length > 0 && (
        <div role="radiogroup" aria-label="Bowls the next over">
          <p className="text-sm font-semibold mb-1.5">Bowls the next over</p>
          <div className="chip-scroll flex gap-2 overflow-x-auto p-0.5 -m-0.5">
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
                {cap.nextBowler === id && <Crown size={12} className="text-amber-700 dark:text-cta" aria-label="Captain’s pick" />}
              </button>
            ))}
          </div>
        </div>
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
            {m.momentum?.charged[yours] && <span className="block text-sm font-semibold">You have an extra use, from momentum.</span>}
            {move?.description && <span className="block text-sm text-muted">{move.description}</span>}
          </span>
        </button>
      )}
      <Actions
        busy={busy}
        err={err}
        canLock={!!call}
        onLock={() => send(youBat ? { approach, stroke, card } : { field, nextBowler, stroke, card })}
        onCaptain={() => send({ captain: true })}
        note={p.botMayRead ? 'The bot may read your captain’s call.' : undefined}
      />
    </>
  )
}
