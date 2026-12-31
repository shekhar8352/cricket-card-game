import { bestReplyWords, canStillPlay, cardName, chargeHolder, counteredLine, counterNote, handView, inTen, moveName, momentumAt, momentumWords, oddsRow, opponentHolds, overWinner, planName } from './tactics'
import type { BallEvent, CardOdds, EngineModel, Momentum, OddsCell, TacticCardDef } from '../types/engine'

function eq(actual: unknown, expected: unknown, what: string) {
  if (JSON.stringify(actual) !== JSON.stringify(expected)) throw new Error(`${what}: expected ${JSON.stringify(expected)}, got ${JSON.stringify(actual)}`)
}

const def = (code: string, name: string, side: 'bat' | 'bowl', needs?: TacticCardDef['needs']): TacticCardDef => ({
  code, name, side, needs, description: `${name} does this.`, unlock: 'Always.', effect: { dot: 0, one: 0, two: 0, four: 0, six: 0, wicket: 0 },
})
const model = {
  tacticCards: [
    def('pinch_hitter', 'Pinch hitter', 'bat'), def('rotate_strike', 'Rotate the strike', 'bat'),
    def('take_on_spin', 'Take on the spinner', 'bat', 'spin_bowler'), def('dig_in', 'Dig in', 'bat'),
    def('yorker_plan', 'Yorker plan', 'bowl'), def('bouncer_barrage', 'Bouncer barrage', 'bowl', 'pace_bowler'),
    def('slower_balls', 'Slower balls', 'bowl'), def('spin_choke', 'Spin choke', 'bowl', 'spin_bowler'),
    def('run_saver', 'Run-saver field', 'bowl'),
  ],
  cardCounters: [
    { card: 'yorker_plan', beats: 'pinch_hitter', name: 'Yorked', description: '' },
    { card: 'rotate_strike', beats: 'spin_choke', name: 'Choke broken', description: '' },
    { card: 'pinch_hitter', beats: 'bouncer_barrage', name: 'Hooked away', description: '' },
    { card: 'dig_in', beats: 'slower_balls', name: 'Waited for it', description: '' },
  ],
} as unknown as EngineModel

// A real preview from the engine: over 3, 2 down, a pace bowler on.
const grid = (g: number[][][]): OddsCell[][] => g.map((row) => row.map(([lo, hi, wicket]) => ({ runs: [lo, hi], wicket })))
const NONE = grid([[[7, 11, 1], [4, 9, 2], [3, 8, 4]], [[5, 10, 2], [4, 9, 3], [5, 10, 4]], [[4, 9, 5], [6, 13, 4], [7, 13, 5]]])
const DIG_IN = grid([[[6, 11, 1], [4, 8, 1], [3, 8, 3]], [[5, 10, 1], [4, 9, 1], [5, 10, 2]], [[4, 9, 3], [7, 13, 2], [7, 14, 3]]])
const odds: CardOdds[] = [{ card: '', grid: NONE }, { card: 'dig_in', grid: DIG_IN }]

// The odds for one of your calls, against each of theirs.
{
  const big = oddsRow(odds, '', true, 'attack')!
  eq(big.map((c) => c.theirs), ['defend', 'balanced', 'attack'], 'their fields, in tile order')
  eq(big.map((c) => c.wicket), [5, 4, 5], 'Go big, wickets')
  eq(big.map((c) => c.runs), [[4, 9], [6, 13], [7, 13]], 'Go big, runs')
  eq(big.map((c) => c.shift), [0, 0, 0], 'no card, no arrows')

  const dug = oddsRow(odds, 'dig_in', true, 'attack')!
  eq(dug.map((c) => c.wicket), [3, 2, 3], 'Go big with Dig in, wickets')
  eq(dug.map((c) => c.shift), [-1, -1, -1], 'Dig in lowers every wicket chance')

  const safe = oddsRow(odds, 'dig_in', true, 'defend')!
  eq(safe.map((c) => c.shift), [0, -1, -1], 'an arrow only where the chance moved')

  // Bowling, your field is a column: their batting calls run down it.
  const attack = oddsRow(odds, '', false, 'attack')!
  eq(attack.map((c) => c.theirs), ['defend', 'balanced', 'attack'], 'their batting calls')
  eq(attack.map((c) => c.runs), [[3, 8], [5, 10], [7, 13]], 'an Attack field, runs')

  eq(oddsRow(odds, 'pinch_hitter', true, 'attack'), null, 'a card the server had no grid for')
  eq(oddsRow(undefined, '', true, 'attack'), null, 'a match with no odds')
  eq(oddsRow([{ card: 'dig_in', grid: DIG_IN }], 'dig_in', true, 'attack')!.map((c) => c.shift), [0, 0, 0], 'nothing to compare with')
}

// A chance out of 10 in words.
{
  eq(inTen(0), 'less than 1 in 10', '0')
  eq(inTen(4), '4 in 10', '4')
  eq(inTen(10), 'more than 9 in 10', '10')
}

// Names, and a code this page has never heard of.
{
  eq(cardName(model, 'dig_in'), 'Dig in', 'known')
  eq(cardName(model, undefined), '', 'none')
  eq(cardName(undefined, 'dig_in'), 'dig in', 'model not loaded')
  const more = { masterstrokes: [{ code: 'trap_set', name: 'Trap set' }], breakCalls: [{ code: 'fast_start', name: 'Fast start' }] } as unknown as EngineModel
  eq([moveName(more, 'trap_set'), moveName(more, 'old_move'), moveName(undefined, 'trap_set')], ['Trap set', 'old move', 'trap set'], 'masterstrokes')
  eq([planName(more, 'fast_start'), planName(more, 'old_plan'), planName(undefined, 'fast_start')], ['Fast start', 'old plan', 'fast start'], 'game plans')
}

// Your hand: what each card does, and why one can't be played.
{
  const hand = handView({ held: ['take_on_spin', 'dig_in'], playable: ['dig_in'], captainCard: 'dig_in', model })
  eq(hand.map((c) => [c.name, c.blocked, c.captain]), [['Take on the spinner', 'Needs a spinner', false], ['Dig in', '', true]], 'a card this bowler rules out')
  eq(hand[1].description, 'Dig in does this.', 'the description')
  eq(handView({ held: ['bouncer_barrage'], playable: [], model })[0].blocked, 'Needs a pace bowler', 'a pace card')
  eq(handView({ held: ['dig_in'], playable: [], model })[0].blocked, 'Can’t be played this over', 'blocked for a reason we don’t know')
  eq(handView({ model }), [], 'an older match with no hands')
}

// What the opponent's cards mean for the one you picked.
{
  const bowls = ['yorker_plan', 'slower_balls', 'spin_choke']
  eq(counterNote('pinch_hitter', bowls, 'pace', 'Sam', model), 'Sam’s Yorker plan would halve it.', 'theirs halves yours')
  eq(counterNote('dig_in', bowls, 'pace', 'Sam', model), 'Halves Sam’s Slower balls.', 'yours halves theirs')
  eq(counterNote('rotate_strike', bowls, 'pace', 'Sam', model), '', 'Spin choke can’t be played by a pace bowler')
  eq(counterNote('rotate_strike', bowls, 'spin', 'Sam', model), 'Halves Sam’s Spin choke.', 'with a spinner on, it can')
  eq(counterNote('pinch_hitter', ['yorker_plan', 'bouncer_barrage'], 'pace', 'Sam', model), 'Halves Sam’s Bouncer barrage. Sam’s Yorker plan would halve it.', 'both ways')
  eq(counterNote('', bowls, 'pace', 'Sam', model), '', 'no card picked')
  eq(counterNote('dig_in', undefined, 'pace', 'Sam', undefined), '', 'nothing known')
}

// What the opponent holds, in one line.
{
  eq(opponentHolds(['yorker_plan', 'slower_balls', 'run_saver'], true, 'Sam', model), 'Sam holds Yorker plan, Slower balls and Run-saver field, and has a review left.', 'three cards and a review')
  eq(opponentHolds(['yorker_plan', 'slower_balls'], false, 'Sam', model), 'Sam holds Yorker plan and Slower balls. No review left.', 'two cards, no review')
  eq(opponentHolds(['yorker_plan'], true, 'Sam', model), 'Sam holds Yorker plan, and has a review left.', 'one card')
  eq(opponentHolds([], true, 'Sam', model), 'Sam has no cards left, but has a review.', 'a review only')
  eq(opponentHolds([], false, 'Sam', model), 'Sam has no cards or reviews left.', 'nothing')
  eq(opponentHolds(undefined, true, 'Sam', model), '', 'an older match')
}

// The momentum bar moves only once an over's last ball has been shown.
{
  const log = [0, 1].flatMap((over) => Array.from({ length: 6 }, (_, i) => ({ innings: 0, over, ball: i, seq: over * 6 + i })) ) as BallEvent[]
  const mo: Momentum = {
    bar: 2, charged: { home: false, away: false },
    overs: [{ innings: 0, over: 0, bar: 1, wonBy: 'home', charged: '' }, { innings: 0, over: 1, bar: 2, wonBy: 'home', charged: '' }],
  }
  eq(momentumAt(mo, log, 11, true), 1, 'one ball of over 2 still to play')
  eq(momentumAt(mo, log, 11, false), -1, 'the same bar from the other side')
  eq(momentumAt(mo, log, 12, true), 2, 'over 2 has played')
  eq(momentumAt(mo, log, 12, false), -2, 'over 2, away')
  eq(momentumAt(mo, log, 0, true), 0, 'nothing shown yet')
  eq(Object.is(momentumAt(mo, log, 0, false), 0), true, 'level is never minus zero')
  eq(momentumAt(mo, log.slice(0, 6), 6, true), 1, 'an over whose balls have not arrived does not count')
  eq(momentumAt(null, log, 12, true), null, 'an older match')
  eq(momentumAt(undefined, log, 12, true), null, 'an older server')

  eq(overWinner(mo, log[11], true), 'you', 'you won the over')
  eq(overWinner(mo, log[11], false), 'them', 'they won the over')
  eq(overWinner({ ...mo, overs: [{ ...mo.overs[0], wonBy: '' }] }, log[0], true), '', 'nobody did')
  eq(overWinner(null, log[0], true), '', 'no momentum')
}

// Momentum in words.
{
  eq(momentumWords(0, 3, 'Sam'), 'Level', 'level')
  eq(momentumWords(2, 3, 'Sam'), 'With you, 2 of 3', 'yours')
  eq(momentumWords(-1, 3, 'Sam'), 'With Sam, 1 of 3', 'theirs')
}

// An extra use can only be played in the innings where the move's side bats or bowls.
{
  eq(canStillPlay('bat', true, 0), true, 'a batting move, batting now')
  eq(canStillPlay('bat', false, 0), true, 'a batting move, bowling first: it waits for the chase')
  eq(canStillPlay('bowl', true, 0), true, 'a bowling move, batting first')
  eq(canStillPlay('bat', true, 1), false, 'a batting move, batted already')
  eq(canStillPlay('bowl', false, 1), false, 'a bowling move, bowled already')
  eq(canStillPlay('bat', false, 1), true, 'a batting move in the chase')
  eq(canStillPlay('bat', false, 2), false, 'no innings left')
  eq(canStillPlay(undefined, true, 1), true, 'move unknown: say what the match says')
}

// Who holds an extra use they can still play.
{
  const both = { home: true, away: true }
  const all = { home: true, away: true }
  eq(chargeHolder({ home: true, away: false }, all, true, 'Sam'), 'You', 'yours')
  eq(chargeHolder({ home: true, away: false }, all, false, 'Sam'), 'Sam', 'theirs')
  eq(chargeHolder(both, all, false, 'Sam'), 'Both', 'both')
  eq(chargeHolder(both, { home: false, away: true }, true, 'Sam'), 'Sam', 'yours came too late')
  eq(chargeHolder({ home: true, away: false }, { home: false, away: true }, true, 'Sam'), '', 'nobody can play one')
  eq(chargeHolder({ home: false, away: false }, all, true, 'Sam'), '', 'nobody')
}

// What wins an over by a read, in words.
{
  type Call = 'defend' | 'balanced' | 'attack'
  const say = (c: Call) => ({ defend: 'D', balanced: 'B', attack: 'A' })[c]
  const one: Record<Call, Call> = { defend: 'defend', balanced: 'attack', attack: 'attack' }
  const three: Record<Call, Call> = { defend: 'attack', balanced: 'balanced', attack: 'defend' }
  eq(bestReplyWords((v: Call) => one[v], say, say), 'D against D, or A against B or A', 'one reply to two calls')
  eq(bestReplyWords((v: Call) => three[v], say, say), 'A against D, B against B, or D against A', 'three pairs')
}

// A countered card, by the counter's name.
{
  eq(counteredLine(model, 'Yorked'), 'Yorked: Pinch hitter at half strength', 'known')
  eq(counteredLine(model, 'New counter'), 'New counter', 'a counter this page has never heard of')
  eq(counteredLine(model, undefined), '', 'none')
}

console.log('tactics ok')
