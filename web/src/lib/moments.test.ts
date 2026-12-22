import { RESULT_CARD_MS, appealMoments, ballMoment, inningsMoment, lastBallHold, momentShows, replayMoment, resultMoment, tieMoment, verdictMoment } from './moments'
import type { BatLine, InningsState } from './matchState'
import type { BallEvent } from '../types/engine'

function eq(actual: unknown, expected: unknown, what: string) {
  if (JSON.stringify(actual) !== JSON.stringify(expected)) throw new Error(`${what}: expected ${JSON.stringify(expected)}, got ${JSON.stringify(actual)}`)
}

const NAMES: Record<string, string> = { s: 'Sharma', k: 'Kohli', p: 'Pant', b: 'Bumrah', y: 'Bumrah' }
const name = (id: string) => NAMES[id] ?? 'Player'
const striker: BatLine = { id: 's', runs: 23, balls: 14, fours: 2, sixes: 1, out: false }
const ball = (o: Partial<BallEvent>): BallEvent => ({
  innings: 0, over: 1, ball: 2, seq: 9, bowlerId: 'b', strikerId: 's', nonStrikerId: 'n', outcome: 'dot', runs: 0, legal: true, extras: {},
  shot: { zone: 'cover', angle: 0, aerial: false, distance: 0.5 }, commentary: '', score: 20, wickets: 1, ...o,
})
const out = (type: string, text: string) => ball({ outcome: 'wicket', dismissal: { type, bowlerId: 'b', text } })
const chance = (type: string, fielderId: string, zone = 'cover') => ball({ outcome: 'one', runs: 1, chance: { type, fielderId, converted: false }, shot: { zone, angle: 0, aerial: true, distance: 0.6 } })
const bat = { name, striker, youBat: true }
const bowl = { name, striker, youBat: false }
const said = (m: ReturnType<typeof ballMoment>) => m && [m.kind, m.title, m.line, m.who ?? null]

// Each kind of wicket, in the scorecard's words.
{
  const kinds: [string, string, string][] = [
    ['bowled', 'b Bumrah', 'Bowled'],
    ['lbw', 'lbw b Bumrah', 'LBW'],
    ['caught', 'c Kohli b Bumrah', 'Caught'],
    ['caught_behind', 'c †Pant b Bumrah', 'Caught behind'],
    ['caught_and_bowled', 'c & b Bumrah', 'Caught and bowled'],
    ['stumped', 'st Pant b Bumrah', 'Stumped'],
    ['run_out', 'run out (Kohli/Pant)', 'Run out'],
    ['hit_wicket', 'out', 'Out'],
  ]
  for (const [type, text, title] of kinds) eq(said(ballMoment(out(type, text), bat)), ['wicket', title, text, 'Sharma 23 (14)'], type)
  eq(ballMoment(out('bowled', 'b Bumrah'), bat)?.ball, '0-9', 'a ball moment names its ball')
  eq([ballMoment(out('bowled', 'b Bumrah'), bat)?.forYou, ballMoment(out('bowled', 'b Bumrah'), bowl)?.forYou], [false, true], 'a wicket is bad for the side batting')
}

// Boundaries say where the ball went.
{
  const ground = ball({ outcome: 'four', runs: 4, shot: { zone: 'long_on', angle: 0, aerial: false, distance: 1 } })
  const lofted = ball({ outcome: 'four', runs: 4, shot: { zone: 'long_on', angle: 0, aerial: true, distance: 1 } })
  const six = ball({ outcome: 'six', runs: 6, shot: { zone: 'midwicket', angle: 0, aerial: true, distance: 1.2 } })
  eq(said(ballMoment(ground, bat)), ['four', 'Four', 'To long on', 'Sharma 23 (14)'], 'four along the ground')
  eq(said(ballMoment(lofted, bat)), ['four', 'Four', 'Over long on', 'Sharma 23 (14)'], 'four in the air')
  eq(said(ballMoment(six, bat)), ['six', 'Six', 'Over midwicket', 'Sharma 23 (14)'], 'six')
  eq([ballMoment(ground, bat)?.forYou, ballMoment(six, bowl)?.forYou], [true, false], 'a boundary is good for the side batting')
  eq(said(ballMoment({ ...six, masterstroke: 'all_out_attack', masterstrokeBy: 'bat', ball: 0 }, bat))?.[1], 'Six', 'a masterstroke never hides the ball')
}

// Drops say who dropped it.
{
  eq(said(ballMoment(chance('caught', 'k'), bat)), ['drop', 'Dropped', 'Kohli at cover', null], 'dropped catch')
  eq(said(ballMoment(chance('caught_behind', 'p'), bat)), ['drop', 'Dropped', 'Pant behind the stumps', null], 'dropped behind')
  eq(said(ballMoment(chance('caught_and_bowled', 'b'), bat)), ['drop', 'Dropped', 'Return catch, Bumrah', null], 'dropped return catch')
  eq(said(ballMoment(chance('stumped', 'p'), bat)), ['drop', 'Missed stumping', 'Pant', null], 'missed stumping')
  eq([ballMoment(chance('caught', 'k'), bat)?.forYou, ballMoment(chance('caught', 'k'), bowl)?.forYou], [true, false], 'a drop is good for the side batting')
}

// Balls with no moment of their own.
{
  const reviewed = { kind: 'lbw' as const, onFieldOut: true, cue: 'outside_leg', by: 'home' as const, reviewed: true, overturned: true }
  eq(ballMoment({ ...out('lbw', 'lbw b Bumrah'), review: reviewed }, bat), null, 'a reviewed ball: the review says it')
  eq(ballMoment({ ...ball({ outcome: 'dot' }), review: { ...reviewed, onFieldOut: false, overturned: false } }, bat), null, 'a reviewed not out')
  eq([ballMoment(ball({ outcome: 'dot' }), bat), ballMoment(ball({ outcome: 'one', runs: 1 }), bat), ballMoment(ball({ outcome: 'two', runs: 2 }), bat)], [null, null, null], 'dot, one, two')
  eq(ballMoment(ball({ outcome: 'bye', runs: 4 }), bat), null, 'four byes')
}

// The end of an innings, a tie and the result.
{
  const made: InningsState = {
    innings: 0, runs: 67, wickets: 0, legalBalls: 30, battingOrder: ['s'], overs: [], partnership: { runs: 67, balls: 30 }, fours: 6, sixes: 3, extras: 2,
    batters: new Map([['s', { id: 's', runs: 34, balls: 18, fours: 3, sixes: 2, out: false }]]),
    bowlers: new Map([['y', { id: 'y', balls: 12, runs: 11, wickets: 0, dots: 5 }]]),
  }
  const inn = inningsMoment({ made, batted: 'You', chasing: 'Wolves', superOver: false, name })
  eq([inn.kind, inn.title, inn.line, inn.who, inn.ball, inn.forYou], ['innings', 'You made 67/0', 'Wolves need 68 off 30 balls', 'Top score: Sharma 34 (18).', '', undefined], 'innings moment')
  eq(inningsMoment({ made: { ...made, innings: 2, runs: 9, wickets: 1 }, batted: 'Wolves', chasing: 'You', superOver: true, name }).line, 'You need 10 off 6 balls', 'Super Over innings')
  eq(inningsMoment({ made: { ...made, innings: 2 }, batted: 'You', chasing: 'Wolves', superOver: true, name }).key !== inn.key, true, 'each innings its own key')

  const tie = tieMoment(56)
  eq([tie.kind, tie.title, tie.line, tie.who, tie.ball, tie.forYou], ['tie', 'Scores level', 'Both sides made 56', 'Super Over: 6 balls, 2 wickets', '', undefined], 'tie moment')

  const won = resultMoment({ winner: 'home', margin: 'won by 6 runs' }, true, 'Wolves')
  eq([won.kind, won.title, won.line, won.forYou, won.ball], ['result', 'You won', 'by 6 runs', true, ''], 'you won')
  eq([resultMoment({ winner: 'home', margin: 'won by 3 wickets' }, false, 'Wolves')].map((m) => [m.title, m.line, m.forYou])[0], ['Wolves won', 'by 3 wickets', false], 'they won')
  eq(resultMoment({ winner: 'away', margin: 'won the Super Over on boundaries' }, false, 'Wolves').line, 'the Super Over on boundaries', 'won the Super Over')
  const tied = resultMoment({ winner: 'tie', margin: 'match tied' }, true, 'Wolves')
  eq([tied.title, tied.line, tied.forYou], ['Tied', 'Scores level', undefined], 'tied')
}

// When a ball's moment may show: over its own ball, with nothing else on the pitch.
{
  const four = ball({ outcome: 'four', runs: 4 })
  const wk = out('bowled', 'b Bumrah')
  const m4 = ballMoment(four, bat)
  const mw = ballMoment(wk, bat)
  const base = { inPlay: false, underReview: false, reveal: false, mode: 'none' as const }
  eq(momentShows({ moment: m4, current: four, ...base }), true, 'its own ball, nothing else on')
  eq(momentShows({ moment: mw, current: wk, ...base, mode: 'batter' }), true, 'a wicket stays while the next batter is picked')
  eq(momentShows({ moment: m4, current: four, ...base, mode: 'batter' }), false, 'only a wicket stays for a batter pick')
  const off: [string, unknown][] = [['inPlay', true], ['underReview', true], ['reveal', true], ['mode', 'over'], ['mode', 'review'], ['mode', 'waiting']]
  for (const [k, v] of off) eq(momentShows({ moment: mw, current: wk, ...base, [k]: v }), false, `gone with ${k} ${v}`)
  eq(momentShows({ moment: m4, current: { ...four, seq: 10 }, ...base }), false, 'an older ball')
  eq(momentShows({ moment: m4, current: undefined, ...base }), false, 'no ball')
  eq(momentShows({ moment: null, current: four, ...base }), false, 'no moment')
}

// An appeal, then the umpire's decision; a review's replay, then its verdict.
{
  const said2 = (m: ReturnType<typeof tieMoment> | null) => m && [m.kind, m.title, m.line, m.forYou ?? null]
  const [shout, call] = appealMoments('lbw', true, '0-9')
  eq([said2(shout), said2(call)], [['appeal', 'How’s that?', 'LBW appeal', null], ['wicket', 'Out', 'Umpire’s decision', null]], 'lbw appeal, given out')
  eq([shout.ball, call.ball, shout.key !== call.key], ['0-9', '0-9', true], 'both halves belong to the ball, each its own key')
  const [behind, notOut] = appealMoments('caught_behind', false, '0-9')
  eq([behind.line, said2(notOut)], ['Caught behind appeal', ['appeal', 'Not out', 'Umpire’s decision', null]], 'caught-behind appeal, given not out')

  const review = { kind: 'lbw' as const, onFieldOut: true, cue: 'outside_leg', by: 'home' as const, reviewed: true, overturned: true }
  const reviewed = ball({ review })
  eq(said2(replayMoment(reviewed)), ['review', 'Replay', 'It pitched outside leg', null], 'the replay, in the hint’s words')
  eq(replayMoment(ball({ review: { ...review, cue: 'no_edge' } }))?.line, 'No edge', 'no edge')
  eq([replayMoment(ball({ review: { ...review, cue: 'smoke' } })), replayMoment(ball({}))], [null, null], 'no hint known, no review: no replay')
  const v = verdictMoment(reviewed, { title: 'Decision overturned', detail: 'Sharma is not out. You keep your review.', good: true })
  eq([said2(v), v.ball, v.key !== replayMoment(reviewed)?.key], [['review', 'Decision overturned', 'Sharma is not out. You keep your review.', true], '0-9', true], 'the verdict')
}

// The end of an innings: the last ball's own card holds for its settle time, then the innings', tie's or result's card.
{
  const groundFour = ball({ outcome: 'four', runs: 4 })
  const bowled = out('bowled', 'b Bumrah')
  eq([lastBallHold(groundFour, 1, false), lastBallHold(groundFour, 2, false)], [1250, 625], 'a four along the ground, at 1x and 2x')
  eq([lastBallHold(bowled, 1, false), lastBallHold(bowled, 1, true)], [3150, 4000], 'bowled, and under reduced motion')
  eq(lastBallHold(undefined, 1, false), 0, 'no ball')
  // A reviewed ball shows its review's result first: the end of the innings waits for it.
  const lbw = out('lbw', 'lbw b Bumrah')
  const reviewedLbw = { ...lbw, review: { kind: 'lbw' as const, onFieldOut: true, cue: 'hitting', by: 'away' as const, reviewed: true, overturned: false } }
  eq([lastBallHold(reviewedLbw, 1, false), lastBallHold(reviewedLbw, 2, false), lastBallHold(reviewedLbw, 1, true)], [3600, 1800, 3600], 'a reviewed ball: its result’s time')
  eq(RESULT_CARD_MS, 2000, 'the result card')
}

console.log('moments ok')
