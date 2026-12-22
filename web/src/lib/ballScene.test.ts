import { FOLLOW_MS, ballScene, ballTiming, cameraFor, walkOff } from './ballScene'
import { INNINGS_CHANGE_MS, LAST_OVER_BEAT_MS } from './calls'
import { lastBallHold } from './moments'
import { OVERS } from './matchState'
import type { BallEvent } from '../types/engine'

let seq = 0
type Extra = Omit<Partial<BallEvent>, 'shot'> & { shot?: Partial<BallEvent['shot']> }
function ball(outcome: BallEvent['outcome'], zone: string, extra: Extra = {}): BallEvent {
  const { shot, ...rest } = extra
  return {
    innings: 0, over: 1, ball: 0, seq: seq++, bowlerId: 'bw', strikerId: 's1', nonStrikerId: 's2',
    outcome, runs: 0, legal: outcome !== 'wide' && outcome !== 'noball', extras: {}, shot: { zone, angle: 0, aerial: false, distance: 0.5, ...shot },
    commentary: '', score: 0, wickets: 0, ...rest,
  }
}

function eq(actual: unknown, expected: unknown, what: string) {
  if (JSON.stringify(actual) !== JSON.stringify(expected)) throw new Error(`${what}: expected ${JSON.stringify(expected)}, got ${JSON.stringify(actual)}`)
}

const out = (type: string, zone: string, extra: Extra = {}) =>
  ball('wicket', zone, { dismissal: { type, bowlerId: 'bw', text: type }, ...extra })
const chance = (type: string, converted: boolean) => ({ chance: { type, fielderId: 'f', converted } })
const air = { shot: { aerial: true } }

const bowled = out('bowled', 'pitch')
const lbw = out('lbw', 'pitch')
const lbwAppeal = ball('dot', 'pitch')
const behind = out('caught_behind', 'keeper', { ...chance('caught_behind', true), ...air })
const behindDropped = ball('one', 'keeper', { runs: 1, ...chance('caught_behind', false), ...air })
const behindAppeal = ball('dot', 'keeper', air)
const stumped = out('stumped', 'keeper', chance('stumped', true))
const stumpingMissed = ball('dot', 'keeper', chance('stumped', false))
const caughtAndBowled = out('caught_and_bowled', 'pitch', { ...chance('caught_and_bowled', true), ...air })
const returnDropped = ball('dot', 'pitch', { ...chance('caught_and_bowled', false), ...air })
const leave = ball('dot', 'pitch', { shot: { leave: true } })
const wide = ball('wide', 'fine_leg', { runs: 1 })
const noBall = ball('noball', 'pitch', { runs: 1 })
const byes = ball('bye', 'fine_leg', { runs: 2 })
const fourByes = ball('bye', 'fine_leg', { runs: 4 })
const dotCover = ball('dot', 'cover')
const one = ball('one', 'cover', { runs: 1 })
const two = ball('two', 'cover', { runs: 2 })
const three = ball('three', 'cover', { runs: 3 })
const groundFour = ball('four', 'cover', { runs: 4 })
const airFour = ball('four', 'cover', { runs: 4, ...air })
const six = ball('six', 'cover', { runs: 6, ...air })
const caught = out('caught', 'cover', { ...chance('caught', true), ...air })
const dropped = ball('dot', 'cover', { ...chance('caught', false), ...air })
const runOut = out('run_out', 'long_on', { runs: 1 })

// What each kind of ball looks like: how it is played, where it goes, how it ends.
{
  const scene = (b: BallEvent) => { const s = ballScene(b); return [s.contact, s.to, s.end] }
  eq(scene(bowled), ['bowled', null, 'close'], 'bowled')
  eq(scene(lbw), ['pad', null, 'close'], 'lbw')
  eq(scene(lbwAppeal), ['pad', null, 'close'], 'an lbw appeal looks like an lbw')
  eq(scene(behind), ['gloves', null, 'close'], 'caught behind')
  eq(scene(behindDropped), ['gloves', null, 'close'], 'dropped by the keeper')
  eq(scene(behindAppeal), ['gloves', null, 'close'], 'an appeal for caught behind looks like one')
  eq(scene(stumped), ['stumped', null, 'close'], 'stumped')
  eq(scene(stumpingMissed), ['stumped', null, 'close'], 'stumping missed')
  eq(scene(caughtAndBowled), ['return', null, 'close'], 'caught and bowled')
  eq(scene(returnDropped), ['return', null, 'close'], 'return catch dropped')
  eq(scene(leave), ['leave', null, 'close'], 'left alone')
  eq(scene(wide), ['wide', null, 'close'], 'wide')
  eq(scene(noBall), ['block', null, 'close'], 'no-ball')
  eq(scene(byes), ['past', 'fine_leg', 'runs'], 'byes')
  eq(scene(fourByes), ['past', 'fine_leg', 'rope'], 'four byes reach the rope')
  eq(scene(dotCover), ['hit', 'cover', 'stopped'], 'dot to a fielder')
  eq(scene(two), ['hit', 'cover', 'runs'], 'two')
  eq(scene(groundFour), ['hit', 'cover', 'rope'], 'four')
  eq(scene(six), ['hit', 'cover', 'over_rope'], 'six')
  eq(scene(caught), ['hit', 'cover', 'caught'], 'caught in the field')
  eq(scene(dropped), ['hit', 'cover', 'dropped'], 'dropped in the field')
  eq(scene(runOut), ['hit', 'long_on', 'run_out'], 'run out')
  eq(scene(ball('one', 'somewhere_new', { runs: 1 })), ['block', null, 'close'], 'a zone the app doesn’t know')
  eq([six, airFour, groundFour].map((b) => ballScene(b).air), [true, true, false], 'in the air')
}

// Time from the bowler's release to the ball settling, then how long it holds.
{
  eq(ballTiming(dotCover), { stage: 1050, settle: 550 }, 'dot to a fielder')
  eq(ballTiming(leave), { stage: 850, settle: 750 }, 'stays close')
  eq([one, two, three].map((b) => ballTiming(b).stage), [1100, 1200, 1300], 'runs')
  eq(ballTiming(byes), ballTiming(two), 'byes take as long as the same runs')
  eq(ballTiming(groundFour), { stage: 1250, settle: 1250 }, 'four along the ground')
  eq(ballTiming(six), { stage: 1500, settle: 1100 }, 'six')
  eq(new Set([six, airFour, caught, dropped].map((b) => ballTiming(b).stage)).size, 1, 'a ball in the air never tells how it ends')
  eq([caughtAndBowled, runOut].map((b) => ballTiming(b).stage), [1050, 1600], 'return catch, run out')
  eq([bowled, dropped].map((b) => ballTiming(b).stage + ballTiming(b).settle), [4000, 3500], 'wicket and drop totals')
  eq(ballTiming(six, true), { stage: 0, settle: 2600 }, 'reduced motion: the same time, no movement')

  // Mirrors match.PlaybackSeconds. Each ball leaves 400 ms, so the six of a full
  // over make room for the longest reveal (REVEAL_CARD_MS). A ball of an innings'
  // last over gets 5 s, and plays after the last over's beat.
  const serverMs = (b: BallEvent) => (b.dismissal || b.chance || b.over >= OVERS - 1 || b.review?.reviewed ? 5000 : b.outcome === 'four' || b.outcome === 'six' ? 3000 : 2000)
  const beat = (b: BallEvent) => (b.innings < 2 && b.over >= OVERS - 1 ? LAST_OVER_BEAT_MS : 0)
  const every = [
    bowled, lbw, lbwAppeal, behind, behindDropped, behindAppeal, stumped, stumpingMissed, caughtAndBowled, returnDropped, leave, wide, noBall,
    byes, fourByes, dotCover, one, two, three, groundFour, airFour, six, caught, dropped, runOut,
  ]
  const lastOver = every.map((b) => ({ ...b, over: OVERS - 1 }))
  for (const b of [...every, ...lastOver]) {
    const { stage, settle } = ballTiming(b)
    eq(beat(b) + stage + settle <= serverMs(b) - 400, true, `${b.dismissal?.type ?? b.outcome} in over ${b.over} fits the server’s time`)
    eq(settle >= 300, true, `${b.dismissal?.type ?? b.outcome} holds before the next ball`)
  }
  eq(beat(lastOver[0]) + ballTiming(lastOver[0]).stage + ballTiming(lastOver[0]).settle, 4600, 'a last-over wicket fills its time')
  // However an innings ends, its card has 2 s of the change-over after the last ball's own.
  for (const b of every) eq(INNINGS_CHANGE_MS - lastBallHold(b, 1, false) >= 2000, true, `the innings card after ${b.dismissal?.type ?? b.outcome}`)
}

// Which view shows the ball.
{
  const cam = (o: Partial<Parameters<typeof cameraFor>[0]>) =>
    cameraFor({ scene: ballScene(one), playing: true, contacted: false, speed: 1, still: false, reveal: false, ...o })
  eq(cam({}), 'close', 'every delivery starts close')
  eq(cam({ contacted: true }), 'field', 'then the view follows the ball')
  eq(cam({ playing: false, contacted: true }), 'field', 'and stays with it')
  eq(cam({ scene: ballScene(bowled), contacted: true }), 'close', 'a ball that never leaves the pitch stays close')
  eq(cam({ scene: ballScene(bowled), playing: false, contacted: true }), 'close', 'also once it settles')
  eq([cam({ speed: 2 }), cam({ still: true }), cam({ reveal: true }), cam({ scene: null })], ['field', 'field', 'field', 'field'], 'at 2x, with reduced motion, at a reveal and before any ball: the field')
  eq(cam({ scene: ballScene(bowled), speed: 2, playing: false, contacted: true }), 'field', 'at 2x the field shows a bowled too')
  eq(cam({ scene: ballScene(bowled), still: true, playing: false, contacted: true }), 'close', 'reduced motion: a still close-up of a ball that never left the pitch')
}

// The out batter walks off: faded after the wicket counts, at once when nothing moves.
{
  eq([walkOff(false, true), walkOff(false, false)], [undefined, undefined], 'not out: drawn as is')
  eq(walkOff(true, true), { opacity: 0.35, transition: 'opacity 300ms ease-out 400ms' }, 'out, watched: fades 400 ms after')
  eq(walkOff(true, false), { opacity: 0.35, transition: 'none' }, 'out, still: faded from the start')
}

// In 3D the close view stays for the shot, a moment past the bat, and never longer than the ball is in play.
{
  const hit = { scene: ballScene({ innings: 0, over: 0, ball: 0, seq: 0, bowlerId: 'b', strikerId: 's', outcome: 'dot', runs: 0, legal: true, extras: {}, shot: { zone: 'cover', angle: 0, aerial: false, distance: 0.5 }, commentary: '', score: 0, wickets: 0 }), playing: true, contacted: true, still: false, reveal: false } as const
  if (cameraFor({ ...hit, speed: 1, following: true }) !== 'close') throw new Error('the shot is cut off')
  if (cameraFor({ ...hit, speed: 1, following: false }) !== 'field' || cameraFor({ ...hit, speed: 2, following: true }) !== 'field') throw new Error('stays close too long')
  if (cameraFor({ ...hit, playing: false, speed: 1, following: true }) !== 'field') throw new Error('stays close once settled')
  if (FOLLOW_MS > 200) throw new Error('too little of a stopped ball would be left')
}

console.log('ballScene ok')
