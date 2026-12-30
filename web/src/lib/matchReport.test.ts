import { chaseRates, countedInnings, inningsReport, mainBalls, scoreLines, shotAreas, shotMarks, shotText, turnText, turningPoint, winCurve } from './matchReport'
import type { BallEvent, InningsResult } from '../types/engine'

function eq(actual: unknown, expected: unknown, what: string) {
  if (JSON.stringify(actual) !== JSON.stringify(expected)) throw new Error(`${what}: expected ${JSON.stringify(expected)}, got ${JSON.stringify(actual)}`)
}

const RUNS = { dot: 0, one: 1, two: 2, three: 3, four: 4, six: 6, wicket: 0, wide: 1, noball: 1, bye: 1 }

/** Plays balls in order: legal balls, overs and the score follow by themselves. a and b bat first, x and y second. */
function play(innings: number, balls: (BallEvent['outcome'] | Partial<BallEvent>)[]): BallEvent[] {
  let legalBalls = 0, score = 0, wickets = 0
  return balls.map((given, seq) => {
    const extra = typeof given === 'string' ? { outcome: given } : given
    const outcome = extra.outcome ?? 'dot'
    const runs = extra.runs ?? RUNS[outcome]
    const legal = outcome !== 'wide' && outcome !== 'noball'
    const at = { over: Math.floor(legalBalls / 6), ball: legalBalls % 6 }
    if (legal) legalBalls++
    score += runs
    if (extra.dismissal) wickets++
    const [strikerId, nonStrikerId] = innings % 2 === 0 ? ['a', 'b'] : ['x', 'y']
    return {
      innings, ...at, seq, bowlerId: at.over % 2 === 0 ? 'p' : 'q', strikerId, nonStrikerId, legal, extras: {},
      shot: { zone: 'cover', angle: 250, aerial: false, distance: 0.38 }, commentary: '', ...extra, outcome, runs, score, wickets,
    }
  })
}
const over = (outcome: BallEvent['outcome']) => Array<BallEvent['outcome']>(6).fill(outcome)
const caught = { outcome: 'wicket', dismissal: { type: 'caught', bowlerId: 'p', fielderId: 'f', text: 'c f b p' } } as const
const runOut = { outcome: 'wicket', runs: 1, dismissal: { type: 'run_out', bowlerId: 'p', fielderId: 'f', text: 'run out' } } as const
const sum = (xs: { runs: number }[]) => xs.reduce((n, x) => n + x.runs, 0)

// A bye counts for the team and the partnership, not for the batter or the bowler.
{
  const r = inningsReport(0, 'home', play(0, ['four', { outcome: 'bye', runs: 2 }, 'one']))
  eq([r.battingSide, r.overs[0].runs, r.stands[0].runs, r.stands[0].extras], ['home', 7, 7, 2], 'the total and the partnership')
  eq([r.batters[0].runs, r.batters[0].balls, r.bowlers[0].runs, r.bowlers[0].balls], [5, 3, 5, 3], 'the batter and the bowler')
  eq([r.duels[0].runs, r.duels[0].balls, r.duels[0].dots], [5, 3, 0], 'head to head')
}

// A run out after a completed run: the batter keeps the run, the bowler gets no wicket.
{
  const r = inningsReport(0, 'home', play(0, ['two', runOut]))
  eq([r.batters[0].runs, r.batters[0].out], [3, true], 'the batter')
  eq([r.bowlers[0].wickets, r.duels[0].wickets], [0, 0], 'the bowler')
  eq([r.overs[0].wickets, r.phases[0]?.wickets], [1, 1], 'the team still loses a wicket')
}

// A wide: a run for the over and against the bowler, but no ball.
{
  const r = inningsReport(0, 'home', play(0, ['wide', 'dot']))
  eq([r.overs[0].runs, r.bowlers[0].runs, r.bowlers[0].balls], [1, 1, 1], 'a wide')
  eq(r.phases[0], { runs: 1, balls: 1, wickets: 0, dots: 1, fours: 0, sixes: 0 }, 'the phase')
}

// Everything adds up to the total. Only the last partnership can be unbroken.
{
  const c = { strikerId: 'c', nonStrikerId: 'b' }
  const balls = play(0, ['four', 'noball', { ...runOut, strikerId: 'a' }, { ...c, outcome: 'six' }, { ...c, outcome: 'bye', runs: 4 }, { strikerId: 'b', nonStrikerId: 'c', outcome: 'one' }])
  const r = inningsReport(0, 'home', balls)
  const total = balls[balls.length - 1].score
  eq([total, sum(r.batters) + 5, sum(r.stands), sum(r.overs)], [17, 17, 17, 17], 'batters and extras, partnerships, overs')
  eq(r.stands, [
    { wicket: 1, runs: 6, balls: 2, extras: 1, unbroken: false, pair: [{ id: 'a', runs: 5, balls: 2 }, { id: 'b', runs: 0, balls: 0 }] },
    { wicket: 2, runs: 11, balls: 3, extras: 4, unbroken: true, pair: [{ id: 'c', runs: 6, balls: 2 }, { id: 'b', runs: 1, balls: 1 }] },
  ], 'partnerships')
  eq(inningsReport(0, 'home', play(0, ['one', caught])).stands.length, 1, 'no empty partnership after the last wicket')
  eq(inningsReport(0, 'home', play(0, ['one', caught])).duels[0].wickets, 1, 'a catch is the bowler’s wicket')
}

// An innings that ends in over 3 has three overs and no last phase.
{
  const r = inningsReport(1, 'away', play(1, [...over('one'), ...over('dot'), 'six']))
  eq(r.overs.map((o) => [o.over, o.runs, o.score, o.bowlerId]), [[0, 6, 6, 'p'], [1, 0, 6, 'q'], [2, 6, 12, 'p']], 'overs')
  eq([r.phases.length, r.phases[0]?.dots, r.phases[1]?.sixes, r.phases[2]], [3, 6, 1, null], 'phases')
}

// Older matches have no calls, and an innings may have no balls.
{
  eq('approach' in inningsReport(0, 'home', play(0, ['one'])).overs[0], false, 'no call')
  const called = inningsReport(0, 'home', play(0, [{ outcome: 'one', approach: 'attack', field: 'defend' }])).overs[0]
  eq([called.approach, called.field], ['attack', 'defend'], 'the calls of the over')
  eq(inningsReport(1, 'away', []), { battingSide: 'away', overs: [], phases: [null, null, null], stands: [], duels: [], batters: [], bowlers: [] }, 'no balls')
}

// Super Over balls change nothing.
{
  const main = [...play(0, [...over('one'), 'four']), ...play(1, ['six', 'four'])]
  const all = [...main, ...play(2, ['six', caught]), ...play(3, ['four'])]
  eq(mainBalls(all), main, 'only the main match')
  eq(inningsReport(0, 'home', all), inningsReport(0, 'home', main), 'the first innings')
  eq(inningsReport(1, 'away', all), inningsReport(1, 'away', main), 'the chase')
  eq(scoreLines(all), scoreLines(main), 'the score lines')
  eq(shotMarks(all, () => false), shotMarks(main, () => false), 'the shots')
  const win = main.map(() => 0.5)
  eq(winCurve(all, win, true), winCurve(main, win, true), 'the win chance')
  eq(turningPoint(all, win.map(() => 50), []), null, 'the turning point')
}

// Both lines start together. A wide counts with the next legal ball, or with the last if none follows.
{
  const lines = scoreLines([...play(0, ['one', 'wide', caught, 'four']), ...play(1, ['two', 'wide'])])
  eq(lines, [{ ball: 0, first: 0, second: 0 }, { ball: 1, first: 1, second: 3 }, { ball: 2, first: 2, firstOut: true }, { ball: 3, first: 6 }], 'score lines')
  eq(scoreLines(play(0, ['one'])), [{ ball: 0, first: 0 }, { ball: 1, first: 1 }], 'no chase yet')
}

// Your chance, from home's numbers. A list that doesn't fit the balls is never drawn.
{
  const balls = play(0, ['one', 'four'])
  eq(winCurve(balls, [0.25, 0.75], true), [25, 75], 'at home')
  eq(winCurve(balls, [0.25, 0.75], false), [75, 25], 'away')
  eq([winCurve(balls, undefined, true), winCurve(balls, null, true), winCurve(balls, [], true), winCurve(balls, [0.5], true), winCurve(balls, [0.5, 0.5, 0.5], true), winCurve([], [], true)], [null, null, null, null, null, null], 'missing or the wrong length')
}

// The turning point: the biggest rise or fall in one over, from 10 points.
{
  const balls = [...play(0, [...over('one'), ...over('four')]), ...play(1, [...over('one'), ...over('dot')])]
  const reports = [inningsReport(0, 'home', balls), inningsReport(1, 'away', balls)]
  /** Your chance after each over, flat until the over's last ball. */
  const curve = (start: number, ends: number[]) => ends.flatMap((end, i) => [...Array<number>(5).fill(i ? ends[i - 1] : start), end])
  const turn = (c: number[]) => {
    const t = turningPoint(balls, c, reports)
    return t && [t.innings, t.over, t.from, t.to, t.line.runs]
  }
  eq(turn(curve(50, [55, 75, 70, 40])), [1, 1, 70, 40, 0], 'a fall')
  eq(turn(curve(50, [55, 85, 80, 60])), [0, 1, 55, 85, 24], 'a rise')
  eq(turn(curve(50, [55, 64, 60, 60])), null, '9 points name no over')
  eq(turn(curve(50, [55, 65, 60, 60])), [0, 1, 55, 65, 24], '10 points do')
  // The conditions change at the break, so the chase's first over starts from its first ball.
  eq(turn([...curve(50, [50, 50]), 80, 80, 80, 80, 80, 80, ...Array<number>(6).fill(68)]), [1, 1, 80, 68, 0], 'the jump at the break is not an over')
}

// The rate so far and the rate needed, after each full over of the chase.
{
  const first = inningsReport(0, 'home', play(0, [...over('four'), 'six']))
  const chase = (balls: Parameters<typeof play>[1]) => chaseRates(first, inningsReport(1, 'away', play(1, balls)))
  const ten: BallEvent['outcome'][] = ['four', 'six', 'dot', 'dot', 'dot', 'dot']
  eq(chase([...ten, 'one']), [{ over: 0, rate: 10, required: 5.25 }], 'chasing 31, 10 after over 1')
  eq(chase([...ten, ...ten, ...ten, 'one']).map((r) => r.over), [0, 1, 2], 'one short of the target')
  eq(chase([...ten, ...over('four')]).map((r) => r.over), [0], 'stops once the target is reached')
  eq(chase([...ten, ...ten, ...over('dot'), ...over('dot'), ...over('dot')]).map((r) => r.over), [0, 1, 2, 3], 'nothing is needed after the last over')
  eq(chase([...ten, ...Array<typeof caught>(6).fill(caught)]).map((r) => r.over), [0], 'stops when a side is all out')
  eq(chaseRates(first, inningsReport(1, 'away', [])), [], 'no chase')
}

// Shots go where they were recorded: 0 is behind the batter, clockwise for a right-hander.
{
  const shot = (angle: number, distance: number, aerial = false) => ({ zone: 'cover', angle, distance, aerial })
  const balls = play(0, [{ outcome: 'four', shot: shot(90, 0.98) }, { ...caught, shot: shot(180, 0.72, true) }, 'dot', 'wide', 'bye', { outcome: 'wicket', dismissal: { type: 'bowled', bowlerId: 'p', text: 'b p' } }, { outcome: 'six', shot: shot(0, 1.12, true) }])
  const right = shotMarks(balls, () => false)
  eq(right.map((m) => [m.kind, m.runs, m.batterId]), [['four', 4, 'a'], ['wicket', 0, 'a'], ['six', 6, 'a']], 'scoring shots and catches only')
  eq(right.map((m) => [Math.round(m.x), Math.round(m.y)]), [[192, 100], [100, 168], [100, -5]], 'where they went')
  eq(shotMarks(balls, (id) => id === 'a').map((m) => Math.round(m.x)), [8, 100, 100], 'a left-hander’s go the other way')
}

// Catches behind and by the bowler are recorded at the bat, so they go where the live field shows them.
{
  const at = (type: string, zone: string, angle = 0) => ({ outcome: 'wicket', shot: { zone, angle, aerial: true, distance: 0.18 }, dismissal: { type, bowlerId: 'p', text: type } }) as const
  const marks = shotMarks(play(0, [at('caught_behind', 'keeper'), at('caught_and_bowled', 'pitch'), at('stumped', 'keeper'), at('lbw', 'pitch')]), () => false)
  eq(marks.map((m) => [m.kind, m.x, m.y, m.zone]), [['wicket', 100, 62, 'keeper'], ['wicket', 100, 112, 'bowler']], 'catches by the keeper and the bowler, and no other wickets')
  const single = shotMarks(play(0, [{ outcome: 'one', shot: { zone: 'keeper', angle: 0, aerial: false, distance: 0.12 } }]), () => false)[0]
  eq([single.x, single.y, single.kind], [100, 62, 'runs'], 'a single past the keeper starts from the keeper')
  eq([...marks, single].map(shotText), ['Caught behind', 'Caught by the bowler', '1 run behind the stumps'], 'close to the bat in words')
  const mark = { batterId: 'a', x: 0, y: 0, zone: 'long_off' }
  eq([shotText({ ...mark, kind: 'runs', runs: 2 }), shotText({ ...mark, kind: 'four', runs: 4 }), shotText({ ...mark, kind: 'six', runs: 6 }), shotText({ ...mark, kind: 'wicket', runs: 0 }), shotText({ ...mark, zone: 'pitch', kind: 'runs', runs: 1 })],
    ['2 runs to long off', 'Four to long off', 'Six to long off', 'Caught at long off', '1 run on the pitch'], 'shots in words')
}

// The shots by area, the most productive first. A single off the pads has no area.
{
  const shot = (zone: string) => ({ zone, angle: 250, distance: 0.9, aerial: false })
  const marks = shotMarks(play(0, [
    { outcome: 'one', shot: shot('cover') }, { outcome: 'four', shot: shot('point') }, { outcome: 'six', shot: shot('cover') }, { ...caught, shot: shot('long_on') }, { outcome: 'one', shot: shot('pitch') },
  ]), () => false)
  eq(shotAreas(marks), [
    { zone: 'cover', shots: 2, runs: 7, fours: 0, sixes: 1, caught: 0 },
    { zone: 'point', shots: 1, runs: 4, fours: 1, sixes: 0, caught: 0 },
    { zone: 'pitch', shots: 1, runs: 1, fours: 0, sixes: 0, caught: 0 },
    { zone: 'long_on', shots: 1, runs: 0, fours: 0, sixes: 0, caught: 1 },
  ], 'areas')
  eq(shotAreas([]), [], 'no shots')
}

// The scorecard counts from the balls: no byes against the bowler, and a run out batter keeps the completed run.
{
  const saved = {
    battingSide: 'home', bowlingSide: 'away', runs: 7, wickets: 1, balls: 4, byes: 2, wides: 0, noBalls: 0, fielders: [],
    batters: [{ cardId: 'a', runs: 4, balls: 4, fours: 1, sixes: 0, notOut: false, dismissal: { text: 'run out (f)' } }, { cardId: 'b', runs: 0, balls: 0, fours: 0, sixes: 0, notOut: true }, { cardId: 'c', runs: 0, balls: 0, fours: 0, sixes: 0, notOut: true }],
    bowlers: [{ cardId: 'p', overs: 0.4, balls: 4, runs: 7, wickets: 0 }, { cardId: 'z', overs: 0, balls: 0, runs: 0, wickets: 0 }],
  } as InningsResult
  const balls = play(0, ['four', { outcome: 'bye', runs: 2 }, 'dot', runOut])
  const card = countedInnings(saved, 0, [...balls, ...play(1, ['six'])])
  eq(card.batters.map((b) => b.runs), [5, 0, 0], 'the batters')
  eq(card.batters[0], { ...saved.batters[0], runs: 5 }, 'how they got out stays')
  eq(card.bowlers, [{ ...saved.bowlers[0], runs: 5 }, saved.bowlers[1]], 'the bowlers')
  eq([card.runs, card.wickets, card.byes, card.battingSide], [7, 1, 2, 'home'], 'the total stays')
  eq(sum(card.batters) + card.byes, card.runs, 'it adds up')
  eq(countedInnings(saved, 0, []), saved, 'no balls: the saved figures')
}

// The turning point in words.
{
  const line = { over: 3, runs: 3, wickets: 2, score: 30, bowlerId: 'q' }
  const turn = { innings: 1, over: 3, from: 60.6, to: 24.2, line }
  eq(turnText({ ...turn, line: { ...line, approach: 'attack', field: 'defend' } }, true, false), 'Over 4 of the chase: 3 runs, 2 wickets. Your chance fell from 61% to 24%. You called Go big, they called Protect the rope.', 'you batted')
  eq(turnText({ ...turn, line: { ...line, approach: 'attack', field: 'defend' } }, false, false).split('. ')[2], 'You called Protect the rope, they called Go big.', 'you bowled')
  eq(turnText({ innings: 0, over: 0, from: 40, to: 55, line: { ...line, runs: 1, wickets: 1 } }, true, false), 'Over 1 of the first innings: 1 run, 1 wicket. Your chance rose from 40% to 55%.', 'one of each, and no calls saved')
  eq(turnText({ ...turn, from: 99.8, to: 0, line: { ...line, runs: 0, wickets: 0 } }, true, true), 'Over 4 of the chase: no runs. Your chance fell from 99% to 0%.', 'only the last ball is certain')
  eq(turnText({ ...turn, to: 0.1 }, true, false).includes('to 1%'), true, 'never certain before the end')
}

console.log('matchReport ok')
