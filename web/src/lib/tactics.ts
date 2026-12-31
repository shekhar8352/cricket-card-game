import type { Approach, BallEvent, BowlType, CardOdds, EngineModel, FieldPlan, Momentum, OddsCell, TacticCardDef } from '../types/engine'

/** The order of the odds grid's rows and columns, and of the call tiles. */
const CALLS = ['defend', 'balanced', 'attack'] as const
type Call = (typeof CALLS)[number]

const cardDef = (model: EngineModel | undefined, code?: string) => model?.tacticCards?.find((c) => c.code === code)

/** The name of what has this code, or the code in words if the model doesn't know it. */
const nameIn = (defs: { code: string; name: string }[] | undefined, code: string) => defs?.find((d) => d.code === code)?.name ?? code.replaceAll('_', ' ')

/** A tactic card's name. */
export const cardName = (model: EngineModel | undefined, code?: string) => (code ? nameIn(model?.tacticCards, code) : '')
/** A masterstroke's name. */
export const moveName = (model: EngineModel | undefined, code: string) => nameIn(model?.masterstrokes, code)
/** A game plan's name. */
export const planName = (model: EngineModel | undefined, code: string) => nameIn(model?.breakCalls, code)

/** A chance out of 10 in words, e.g. "4 in 10". */
export function inTen(n: number): string {
  if (n <= 0) return 'less than 1 in 10'
  if (n >= 10) return 'more than 9 in 10'
  return `${n} in 10`
}

export interface OddsAgainst extends OddsCell {
  /** The other side's call these odds are against. */
  theirs: Approach | FieldPlan
  /** Which way the card moved the wicket chance. */
  shift: -1 | 0 | 1
}

/** The odds for one of your calls with the card you picked ("" for none), against each of theirs. null when there are none to show. */
export function oddsRow(odds: CardOdds[] | undefined, card: string, youBat: boolean, call: Approach | FieldPlan): OddsAgainst[] | null {
  const mine = CALLS.indexOf(call)
  const cells = (code: string) => {
    const grid = odds?.find((o) => o.card === code)?.grid
    return grid && (youBat ? grid[mine] : grid.map((row) => row[mine]))
  }
  const row = cells(card)
  if (!row) return null
  const plain = cells('')
  return row.map((c, i) => ({
    theirs: CALLS[i], runs: c.runs, wicket: c.wicket, shift: plain ? (Math.sign(c.wicket - plain[i].wicket) as -1 | 0 | 1) : 0,
  }))
}

export interface HandCard {
  code: string
  name: string
  description: string
  /** Why it can't be played this over; "" when it can. */
  blocked: string
  /** Your captain would play it this over. */
  captain: boolean
}

const NEEDS = { spin_bowler: 'Needs a spinner', pace_bowler: 'Needs a pace bowler' } as const

/** Your hand for the coming over. */
export function handView(o: { held?: string[]; playable?: string[]; captainCard?: string; model?: EngineModel }): HandCard[] {
  return (o.held ?? []).map((code) => {
    const def = cardDef(o.model, code)
    const blocked = o.playable?.includes(code) ? '' : def?.needs ? NEEDS[def.needs] : 'Can’t be played this over'
    return { code, name: cardName(o.model, code), description: def?.description ?? '', blocked, captain: o.captainCard === code }
  })
}

const playableWith = (def: TacticCardDef | undefined, bowler?: BowlType) =>
  !def?.needs || !bowler || def.needs === (bowler === 'spin' ? 'spin_bowler' : 'pace_bowler')

/** What the cards the opponent could play this over mean for the one you picked. */
export function counterNote(card: string, theirs: string[] | undefined, bowler: BowlType | undefined, opponent: string, model?: EngineModel): string {
  if (!card || !theirs) return ''
  const live = theirs.filter((code) => playableWith(cardDef(model, code), bowler))
  const counters = model?.cardCounters ?? []
  const halves = live.filter((code) => counters.some((k) => k.card === card && k.beats === code))
  const halvedBy = live.filter((code) => counters.some((k) => k.card === code && k.beats === card))
  return [
    ...halves.map((code) => `Halves ${opponent}’s ${cardName(model, code)}.`),
    ...halvedBy.map((code) => `${opponent}’s ${cardName(model, code)} would halve it.`),
  ].join(' ')
}

/** The opponent's cards and review in one line. Both players see both hands. */
export function opponentHolds(hand: string[] | undefined, reviewLeft: boolean, opponent: string, model?: EngineModel): string {
  if (!hand) return ''
  if (hand.length === 0) return reviewLeft ? `${opponent} has no cards left, but has a review.` : `${opponent} has no cards or reviews left.`
  const names = hand.map((code) => cardName(model, code))
  const list = names.length === 1 ? names[0] : `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}`
  return `${opponent} holds ${list}${reviewLeft ? ', and has a review left.' : '. No review left.'}`
}

/** The line under the reveal when one card halves the other: "Yorked: Pinch hitter at half strength". */
export function counteredLine(model: EngineModel | undefined, counter?: string): string {
  if (!counter) return ''
  const beaten = model?.cardCounters?.find((k) => k.name === counter)?.beats
  return beaten ? `${counter}: ${cardName(model, beaten)} at half strength` : counter
}

/**
 * The momentum bar after the shown balls, positive towards you. An over counts
 * once its last ball has been shown, so the bar never gives the over away.
 * null when the match has no momentum.
 */
export function momentumAt(mo: Momentum | null | undefined, balls: BallEvent[], shownCount: number, youAreHome: boolean): number | null {
  if (!mo) return null
  let bar = 0
  for (const o of mo.overs) {
    const last = balls.findLastIndex((b) => b.innings === o.innings && b.over === o.over)
    if (last < 0 || last >= shownCount) break
    bar = o.bar
  }
  return youAreHome || bar === 0 ? bar : -bar
}

/** Who won b's over, '' while it isn't finished or if neither side did. */
export function overWinner(mo: Momentum | null | undefined, b: BallEvent, youAreHome: boolean): 'you' | 'them' | '' {
  const won = mo?.overs.find((o) => o.innings === b.innings && o.over === b.over)?.wonBy
  if (!won) return ''
  return (won === 'home') === youAreHome ? 'you' : 'them'
}

export function momentumWords(bar: number, max: number, opponent: string): string {
  if (bar === 0) return 'Level'
  return `With ${bar > 0 ? 'you' : opponent}, ${Math.abs(bar)} of ${max}`
}

/**
 * Whether a side can still play its captain's move in this match: a batting
 * move only while it bats, a bowling move only while it bowls. innings is the
 * one being played or up next; 2 or more means none is left.
 */
export function canStillPlay(move: 'bat' | 'bowl' | undefined, batsFirst: boolean, innings: number): boolean {
  if (!move) return true
  return innings <= ((move === 'bat') === batsFirst ? 0 : 1)
}

/** Who holds an extra use of their masterstroke that they can still play: "You", "Both", the opponent, or "". */
export function chargeHolder(charged: Momentum['charged'], playable: Momentum['charged'], youAreHome: boolean, opponent: string): string {
  const [home, away] = [charged.home && playable.home, charged.away && playable.away]
  const [you, them] = youAreHome ? [home, away] : [away, home]
  if (!you && !them) return ''
  return you && them ? 'Both' : you ? 'You' : opponent
}

/** Every pair of calls where one is the best reply to the other: "Go big against Balanced or Attack". */
export function bestReplyWords(best: (theirs: Call) => Call, reply: (c: Call) => string, theirs: (c: Call) => string): string {
  const pairs = new Map<Call, string[]>()
  for (const c of CALLS) pairs.set(best(c), [...(pairs.get(best(c)) ?? []), theirs(c)])
  const list = [...pairs].map(([r, ts]) => `${reply(r)} against ${ts.join(' or ')}`)
  return list.length < 2 ? list.join('') : `${list.slice(0, -1).join(', ')}, or ${list[list.length - 1]}`
}
