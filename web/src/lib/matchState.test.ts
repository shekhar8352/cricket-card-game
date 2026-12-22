import { batLine, bowlLine, computeLive, pressureOn, situation, battedFirstBats, toneForYou, targetLine, chaseLine, standouts, lastOverLine } from './matchState'
import type { InningsState } from './matchState'
import type { BallEvent } from '../types/engine'

let seq = 0
function ball(innings: number, over: number, b: number, outcome: BallEvent['outcome'], runs: number, score: number, wickets = 0, extra: Partial<BallEvent> = {}): BallEvent {
  return {
    innings, over, ball: b, seq: seq++, bowlerId: innings === 0 ? 'bowlA' : 'bowlB', strikerId: innings === 0 ? 's1' : 't1', nonStrikerId: innings === 0 ? 's2' : 't2',
    outcome, runs, legal: outcome !== 'wide' && outcome !== 'noball', extras: {}, shot: { zone: 'cover', angle: 0, aerial: false, distance: 0.5 },
    commentary: '', score, wickets, ...extra,
  }
}

function eq(actual: unknown, expected: unknown, what: string) {
  if (JSON.stringify(actual) !== JSON.stringify(expected)) throw new Error(`${what}: expected ${JSON.stringify(expected)}, got ${JSON.stringify(actual)}`)
}

// Tallies batter, bowler and innings figures
{
  const balls = [
    ball(0, 0, 0, 'four', 4, 4),
    ball(0, 0, 1, 'wide', 1, 5),
    ball(0, 0, 1, 'bye', 2, 7),
    ball(0, 0, 2, 'wicket', 0, 7, 1, { dismissal: { type: 'bowled', bowlerId: 'bowlA', text: 'b A' } }),
  ]
  const st = computeLive(balls)
  eq([st.now.runs, st.now.wickets, st.now.legalBalls, st.now.extras], [7, 1, 3, 3], 'innings totals')
  const s1 = st.now.batters.get('s1')!
  eq([s1.runs, s1.balls, s1.fours, s1.out], [4, 3, 1, true], 'striker line')
  const bw = st.now.bowlers.get('bowlA')!
  eq([bw.balls, bw.runs, bw.wickets], [3, 5, 1], 'bowler line (byes not charged)')
  eq(st.now.partnership, { runs: 0, balls: 0 }, 'partnership resets on wicket')
  eq(st.second, undefined, 'still first innings')
}

// Chase equation in the second innings
{
  const balls = [ball(0, 0, 0, 'six', 6, 6), ball(1, 0, 0, 'one', 1, 1)]
  const st = computeLive(balls)
  eq([st.target, st.needed, st.ballsLeft], [7, 6, 29], 'chase equation')
  eq(situation(st, balls, (id) => id, 'Chasers', 'Setters').headline, 'Chasers need 6 from 29 balls', 'chase headline')
}

// Completed chase
{
  const balls = [ball(0, 0, 0, 'one', 1, 1), ball(1, 0, 0, 'four', 4, 4)]
  const st = computeLive(balls)
  eq([st.needed, st.battingWinProb], [0, 1], 'chase complete')
  eq(situation(st, balls, (id) => id, 'Chasers', 'Setters').headline, 'Chasers have done it!', 'win headline')
}

// The pressure meter lights when the engine's pressure starts: 3 dots in a row since Phase 3.
{
  eq([pressureOn(0), pressureOn(2), pressureOn(3), pressureOn(5)], [false, false, true, true], 'pressure from 3 dots')
}

// The banner's colour is about you, not about the batting side.
{
  const tones = ['good', 'bad', 'hot', 'neutral'] as const
  eq(tones.map((t) => toneForYou(t, false)), ['bad', 'good', 'hot', 'neutral'], 'bowling: their trouble is good news')
  eq(tones.map((t) => toneForYou(t, true)), ['good', 'bad', 'hot', 'neutral'], 'batting: as it is')
}

// A player who hasn't faced or bowled a ball yet has figures too.
{
  const st = computeLive([ball(0, 0, 0, 'four', 4, 4)])
  eq(batLine(st.now, 's1').runs, 4, 'their own figures')
  eq(batLine(st.now, 'new'), { id: 'new', runs: 0, balls: 0, fours: 0, sixes: 0, out: false }, 'a new batter')
  eq(batLine(undefined, 's1'), { id: 's1', runs: 0, balls: 0, fours: 0, sixes: 0, out: false }, 'an innings with no balls yet')
  eq(bowlLine(st.now, 'bowlA').runs, 4, 'the bowler’s figures')
  eq(bowlLine(st.now, 'new'), { id: 'new', balls: 0, runs: 0, wickets: 0, dots: 0 }, 'a new bowler')
}

// The side that batted second goes in first in the Super Over.
{
  const sides = [0, 1, 2, 3].map(battedFirstBats)
  if (sides.join() !== 'true,false,false,true') throw new Error(`who bats in each innings: got ${sides.join()}`)
}

// The one line on the scoreboard that says where the match stands.
{
  const chase = (needed: number, ballsLeft: number) => targetLine({ chasing: true, needed, ballsLeft, ballsBowled: 30 - ballsLeft, projected: 0 })
  eq([chase(23, 12), chase(1, 1), chase(1, 0), chase(4, 0), chase(0, 5), chase(-3, 2)], ['Need 23 off 12', 'Need 1 off 1', 'Scores level', '3 short', 'Target reached', 'Target reached'], 'chasing')
  const first = (ballsBowled: number, projected: number) => targetLine({ chasing: false, needed: 0, ballsLeft: 30 - ballsBowled, ballsBowled, projected })
  eq([first(0, 0), first(6, 58)], ['First innings', 'Projected 58'], 'first innings')
  // A side with no wickets left has no balls left either, and the chase is open before its first ball.
  const st = (runs: number, wickets: number, legalBalls: number) => ({ runs, wickets, legalBalls })
  eq([
    chaseLine(59, undefined), chaseLine(59, st(36, 2, 18)), chaseLine(59, st(58, 6, 27)), chaseLine(59, st(55, 6, 27)),
    chaseLine(10, undefined, true), chaseLine(10, st(9, 2, 3), true),
  ], ['Need 59 off 30', 'Need 23 off 12', 'Scores level', '3 short', 'Need 10 off 6', 'Scores level'], 'chase')
}

// Who stood out in an innings: top score, then best bowling.
{
  const inn = (bats: [string, number, number][], bowls: [string, number, number][]): InningsState => ({
    innings: 0, runs: 0, wickets: 0, legalBalls: 0, overs: [], partnership: { runs: 0, balls: 0 }, fours: 0, sixes: 0, extras: 0, battingOrder: bats.map((b) => b[0]),
    batters: new Map(bats.map(([id, runs, balls]) => [id, { id, runs, balls, fours: 0, sixes: 0, out: false }])),
    bowlers: new Map(bowls.map(([id, wickets, runs]) => [id, { id, balls: 12, runs, wickets, dots: 0 }])),
  })
  const name = (id: string) => ({ a: 'Sharma', b: 'Gill', y: 'Bumrah', x: 'Shami' })[id] ?? 'Player'
  eq(standouts(inn([['b', 34, 20], ['a', 34, 18], ['c', 10, 5], ['n', 0, 0]], [['x', 2, 14], ['y', 2, 11], ['z', 1, 3]]), name),
    'Top score: Sharma 34 (18). Best bowling: Bumrah 2/11.', 'most runs, then fewest balls; most wickets, then fewest runs')
  eq(standouts(inn([['a', 34, 18]], [['x', 0, 5]]), name), 'Top score: Sharma 34 (18).', 'no wickets: no best bowling')
  eq(standouts(inn([['n', 0, 0]], []), name), '', 'nobody faced a ball')
}

// The last over, at the foot of the field: from its first ball until the innings is over.
{
  const st = (runs: number, wickets: number, legalBalls: number) => ({ runs, wickets, legalBalls })
  eq([lastOverLine(st(50, 2, 26), 59), lastOverLine(st(52, 3, 26))], ['Last over: need 9 off 4', 'Last over: 52/3'], 'chasing, and batting first')
  eq([lastOverLine(st(40, 1, 24), 59), lastOverLine(st(40, 1, 23), 59), lastOverLine(undefined, 59)], ['Last over: need 19 off 6', '', ''], 'from the over’s first ball')
  eq([lastOverLine(st(60, 2, 27), 59), lastOverLine(st(55, 6, 27), 59), lastOverLine(st(55, 2, 30), 59), lastOverLine(st(52, 3, 30))], ['', '', '', ''], 'nothing once the innings is over')
}

console.log('matchState ok')
