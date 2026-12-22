import { Flame, ScanSearch, Swords, WalletCards } from 'lucide-react'
import type { ReactNode } from 'react'
import { Panel } from '../ui/chrome'
import { bestApproachVs, bestFieldVs } from '../../lib/captaincy'
import { APPROACH, FIELD } from '../../lib/strategy'
import { bestReplyWords, cardName } from '../../lib/tactics'
import { reviewWorks } from '../../lib/reviews'
import type { EngineModel } from '../../types/engine'
import { DeltaChips, Section, Table } from './parts'

const pct = (x: number) => `${Math.round(x * 100)}%`
/** A captain's chance in words, from base + Tactics ÷ divisor. */
const captainChance = (base: number, divisor: number) => `${pct(base)} plus ${100 / divisor}% for every point of Tactics, up to 100%`

function Facts({ items }: { items: [string, ReactNode][] }) {
  return (
    <dl className="grid sm:grid-cols-2 gap-3">
      {items.map(([t, b]) => (
        <div key={t} className="glass border border-border rounded-2xl p-4">
          <dt className="font-bold">{t}</dt>
          <dd className="text-muted text-sm mt-0.5">{b}</dd>
        </div>
      ))}
    </dl>
  )
}

export function TacticCards({ m }: { m: EngineModel }) {
  const { tacticCards, cardCounters, tacticHand: hand } = m
  if (!tacticCards || !cardCounters || !hand) return null
  return (
    <Section id="cards" icon={<WalletCards size={20} />} title="Tactic cards" lede={`Each innings you hold up to ${hand.size} tactic cards. Play one with an over’s call and it changes every ball of that over.`}>
      <Facts
        items={[
          ['Your hand', `Your captain brings 1 card that suits their strongest captaincy rating. The other ${hand.size - 1} are drawn at random from the cards your 7 players unlock. You get batting cards when you bat and bowling cards when you bowl.`],
          ['Playing a card', 'One card an over, and each card once. Cards you don’t play are gone when the innings ends. There are no cards in a Super Over.'],
          ['What the other side sees', 'Both sides see which cards the other holds, and whether they still have a review. Nobody sees a card being played until the reveal.'],
          ['When your captain plays one', `When a call is left to your captain, they play a card if its moment has come, such as Pinch hitter in the powerplay. The chance is ${captainChance(hand.captainPlayBase, hand.captainPlayTacticsDivisor)}. In the last over they always play one if they can.`],
        ]}
      />
      {(['bat', 'bowl'] as const).map((side) => (
        <div key={side}>
          <h3 className="font-bold pt-2 mb-2">{side === 'bat' ? 'Batting cards' : 'Bowling cards'}</h3>
          <div className="grid sm:grid-cols-2 lg:grid-cols-3 gap-3">
            {tacticCards.filter((c) => c.side === side).map((c) => (
              <Panel key={c.code} className="!p-4">
                <p className="font-bold">{c.name}</p>
                <p className="text-sm text-muted">{c.description}</p>
                <DeltaChips d={c.effect} />
                <p className="text-xs text-muted mt-2">{c.unlock === 'Always.' ? 'Any squad can draw this card.' : <><b>Unlocked by:</b> {c.unlock}</>}</p>
              </Panel>
            ))}
          </div>
        </div>
      ))}
      <h3 className="font-bold pt-2">Cards that beat cards</h3>
      <p className="text-sm text-muted">When these meet in the same over, the beaten card works at half strength: each of its numbers is halved, and halves are dropped. The other card works in full.</p>
      <ul className="grid sm:grid-cols-2 gap-3">
        {cardCounters.map((k) => (
          <li key={k.name}>
            <Panel className="!p-4 h-full">
              <p className="flex items-center gap-1.5 text-sm font-semibold"><Swords size={14} className="shrink-0 text-cta" aria-hidden /> {cardName(m, k.card)} beats {cardName(m, k.beats)}</p>
              <p className="font-display text-2xl font-bold text-cta">{k.name}</p>
              <p className="text-sm text-muted">{k.description}</p>
            </Panel>
          </li>
        ))}
      </ul>
    </Section>
  )
}

export function MomentumRules({ m }: { m: EngineModel }) {
  const r = m.momentum
  if (!r) return null
  return (
    <Section id="momentum" icon={<Flame size={20} />} title="Momentum" lede="Win overs to fill the momentum bar. A full bar gives you an extra use of your masterstroke.">
      <Facts
        items={[
          ['The batting side wins an over', `By scoring at least ${r.runsAbovePar} above par without losing a wicket, by reading the field, or by passing the target.`],
          ['The bowling side wins an over', `By keeping it at least ${r.runsBelowPar} below par, by taking ${r.wickets} or more wickets, by reading the batters’ call, or by bowling them out.`],
          ['Reading the other side', <>
            Making the best reply to their call. For the batting side that’s {bestReplyWords(bestApproachVs, (a) => APPROACH[a].label, (f) => FIELD[f].label)}.
            For the bowling side it’s {bestReplyWords(bestFieldVs, (f) => FIELD[f].label, (a) => APPROACH[a].label)}. The match page marks it “You read them”, or that they read you.
          </>],
          ['Nobody wins it', `When both sides earn it, or neither does. If an over goes ${r.runsAbovePar} or more above par, its wickets don’t win it for the bowling side.`],
          ['Par for an over', 'Batting first, it’s the pitch’s par divided by the innings’ overs. In a chase, it’s the runs still needed divided by the overs left.'],
          ['The bar', `It starts level, with ${r.max} steps each way. Each over moves it 1 step towards the side that won it. It carries on through the innings break. There’s no momentum in a Super Over.`],
          ['A full bar', 'Gives that side 1 extra masterstroke use and goes back to level. You can use it even if you’ve already played your masterstroke or its condition isn’t met. A batting move still needs you to bat, and a bowling move needs you to bowl. You can hold 1 at a time. If the bar fills again before you use it, you don’t get a second.'],
          ['When your captain uses it', `When a call is left to your captain, the chance is ${captainChance(r.captainPlayBase, r.captainPlayTacticsDivisor)}. In the last over they always use it, unless they’re bowling and the batters play a masterstroke in the same over.`],
          ['What it doesn’t do', 'Momentum never changes a ball’s odds, and it isn’t part of your win chance.'],
        ]}
      />
    </Section>
  )
}

export function Reviews({ m }: { m: EngineModel }) {
  const r = m.reviews
  if (!r) return null
  const works = (out: boolean, cue: string) => {
    const p = reviewWorks(r, out, cue)
    return p == null ? '' : pct(p)
  }
  const c = m.calls
  return (
    <Section id="reviews" icon={<ScanSearch size={20} />} title="Reviews" lede="Umpires get close calls wrong. Each side has 1 review an innings to challenge one.">
      <Facts
        items={[
          ['Given out', 'Every lbw and every catch behind is a close call. The batting side can review it.'],
          ['Given not out', `On ${pct(r.closeDotShare)} of dot balls, the bowlers appeal and the umpire says no. The bowling side can review it. The appeal is for lbw ${pct(r.appealLbwSpin)} of the time off a spinner and ${pct(r.appealLbwPace)} off a pace bowler. The rest are for a catch behind.`],
          ['How often umpires are wrong', `${pct(r.umpireWrongOut)} of the time when they give a close call out, and ${pct(r.umpireWrongNotOut)} when they give it not out.`],
          ['The replay', `Before you decide, a replay suggests what happened. It’s right ${pct(r.cueRight)} of the time.`],
          ['Your review', 'If the call is overturned, you keep your review. If it stands, you’ve used it. With no review left, the umpire’s call stands and play goes on.'],
          ['Time to decide', c?.reviewGraceSeconds
            ? `${c.reviewGraceSeconds} seconds${c.reviewAppealSeconds ? `, plus ${c.reviewAppealSeconds} for the ball and the appeal to play` : ''}. This timer runs against bots too. If it runs out, the umpire’s call stands.`
            : 'Each review has a timer. If it runs out, the umpire’s call stands.'],
          ['When your captain decides', `They only review when the replay disagrees with the umpire. The chance is ${captainChance(r.captainReviewBase, r.captainReviewTacticsDivisor)}.`],
          ['What it changes', 'Only the ball under review. A wicket can become a dot ball, or a dot ball a wicket, and play goes on from there. There are no reviews on a free hit or in a Super Over.'],
        ]}
      />
      <h3 className="font-bold pt-2">How often a review works</h3>
      <Table caption="How often a review overturns the umpire">
        <thead>
          <tr className="text-xs uppercase tracking-wider text-muted">
            <th scope="col" className="px-3 py-2 text-left">The umpire says</th>
            <th scope="col" className="px-3 py-2 text-center">Replay disagrees</th>
            <th scope="col" className="px-3 py-2 text-center">Replay agrees</th>
          </tr>
        </thead>
        <tbody>
          {([['Out', true, 'no_edge', 'faint_edge'], ['Not out', false, 'faint_edge', 'no_edge']] as const).map(([label, out, against, withIt]) => (
            <tr key={label} className="border-t border-border">
              <th scope="row" className="px-3 py-2 text-left">{label}</th>
              <td className="px-3 py-2 text-center font-display text-xl font-bold tabular">{works(out, against)}</td>
              <td className="px-3 py-2 text-center font-display text-xl font-bold tabular">{works(out, withIt)}</td>
            </tr>
          ))}
        </tbody>
      </Table>
    </Section>
  )
}
