import { FIELD_ZONES, ballScene, type FieldZone } from './ballScene'
import { AIM, BAT, KEEPER, ROPE, STUMPS, ballTarget, endsLow, fieldSpots, type Spot } from './fieldShape'
import type { BallEvent, FieldPlan } from '../types/engine'

function ball(outcome: BallEvent['outcome'], zone: string, extra: Partial<BallEvent> = {}): BallEvent {
  return {
    innings: 0, over: 0, ball: 0, seq: 0, bowlerId: 'bw', strikerId: 's1', outcome, runs: 0, legal: true, extras: {},
    shot: { zone, angle: 0, aerial: false, distance: 0.5 }, commentary: '', score: 0, wickets: 0, ...extra,
  }
}

function eq(actual: unknown, expected: unknown, what: string) {
  if (JSON.stringify(actual) !== JSON.stringify(expected)) throw new Error(`${what}: expected ${JSON.stringify(expected)}, got ${JSON.stringify(actual)}`)
}

const plans: FieldPlan[] = ['attack', 'balanced', 'defend']
const outs = (spots: Record<FieldZone, Spot>) => FIELD_ZONES.filter((z) => spots[z].out)
const fromCentre = (p: { x: number; y: number }) => Math.hypot(p.x - 100, p.y - 100)

// Your call is visible: Attack is close in, Protect the rope is back.
{
  eq(plans.map((p) => outs(fieldSpots(p, false, false)).length), [2, 4, 5], 'fielders out, by call')
  const depth = (p: FieldPlan, powerplay: boolean) => FIELD_ZONES.reduce((n, z) => n + fromCentre(fieldSpots(p, powerplay, false)[z]), 0)
  for (const powerplay of [false, true]) {
    eq(depth('attack', powerplay) < depth('balanced', powerplay) && depth('balanced', powerplay) < depth('defend', powerplay), true, `each call stands deeper than the last, powerplay ${powerplay}`)
  }
  for (const p of plans) eq(outs(fieldSpots(p, true, false)), ['long_on', 'third_man'], `${p}: two out in the powerplay`)
  for (const p of plans) for (const z of FIELD_ZONES) {
    const s = fieldSpots(p, false, false)[z]
    eq(s.out ? fromCentre(s) > 52 && fromCentre(s) < 94 : fromCentre(s) < 52, true, `${p} ${z}: out is between the ring and the rope, in is inside the ring`)
  }
  eq(fieldSpots(undefined, false, false), fieldSpots('balanced', false, false), 'no call recorded')
}

// A left-hander's field is the other way round.
{
  const right = fieldSpots('attack', false, false)
  const left = fieldSpots('attack', false, true)
  for (const z of FIELD_ZONES) eq([left[z].x, left[z].y], [200 - right[z].x, right[z].y], `${z} mirrored`)
}

// Where the ball ends.
{
  const spots = fieldSpots('balanced', false, false)
  const target = (b: BallEvent, left = false) => ballTarget(ballScene(b), left ? fieldSpots('balanced', false, true) : spots, left)
  const air = (zone: string) => ({ shot: { zone, angle: 0, aerial: true, distance: 1 } })
  for (const z of FIELD_ZONES) eq(fromCentre(target(ball('four', z, { runs: 4 }))) >= 94, true, `${z}: a four reaches the rope`)
  for (const z of FIELD_ZONES) eq(fromCentre(target(ball('six', z, { runs: 6, ...air(z) }))) > fromCentre(target(ball('four', z, { runs: 4 }))), true, `${z}: a six goes over it`)
  const caught = ball('wicket', 'cover', { dismissal: { type: 'caught', bowlerId: 'bw', text: '' }, ...air('cover') })
  const off = (p: { x: number; y: number }, z: FieldZone) => Math.hypot(p.x - spots[z].x, p.y - spots[z].y)
  eq(target(ball('dot', 'cover')), { x: spots.cover.x, y: spots.cover.y }, 'a dot goes straight to the fielder')
  for (const z of FIELD_ZONES) {
    const c = target(ball('wicket', z, { dismissal: { type: 'caught', bowlerId: 'bw', text: '' }, ...air(z) }))
    eq(off(c, z) >= 5 && off(c, z) <= 16 && fromCentre(c) < 94, true, `${z}: the fielder has to run for a catch, inside the rope`)
    const d = target(ball('dot', z, { chance: { type: 'caught', fielderId: 'f', converted: false }, ...air(z) }))
    eq(d, c, `${z}: a drop comes down where a catch does`)
  }
  eq([target(caught).x < 100, target(caught, true).x > 100], [true, true], 'left-hander: cover is on the other side')
  const runs = [1, 2, 3].map((n) => ballTarget(ballScene(ball((['one', 'two', 'three'] as const)[n - 1], 'cover', { runs: n })), fieldSpots('attack', false, false), false, n))
  eq(runs.map(fromCentre).every((d, i) => i === 0 || d > fromCentre(runs[i - 1])), true, 'more runs, deeper into the field')
  eq(off(target(ball('one', 'cover', { runs: 1 })), 'cover') >= 6, true, 'a run goes into the gap beside the fielder')
  for (const p of plans) for (const z of FIELD_ZONES) for (const left of [false, true]) {
    const t = ballTarget(ballScene(ball('three', z, { runs: 3 })), fieldSpots(p, false, left), left, 3)
    eq(fromCentre(t) < 94, true, `${p} ${z}: runs stay inside the rope`)
  }
  eq(target(ball('wicket', 'keeper', { dismissal: { type: 'caught_behind', bowlerId: 'bw', text: '' } })), KEEPER, 'behind: the keeper')
  eq(target(ball('dot', 'pitch', { shot: { zone: 'pitch', angle: 0, aerial: false, distance: 0.1, leave: true } })), KEEPER, 'left alone: the keeper')
  eq(target(ball('wicket', 'pitch', { dismissal: { type: 'bowled', bowlerId: 'bw', text: '' } })), STUMPS, 'bowled: the stumps')
  eq(target(ball('dot', 'pitch')), BAT, 'on the pads: at the batter')
}

// Big text goes on the half of the picture the ball didn't.
{
  const low = (b: BallEvent) => endsLow(ballScene(b))
  eq([low(ball('six', 'long_on', { runs: 6 })), low(ball('four', 'third_man', { runs: 4 }))], [true, false], 'towards the bowler is low, behind the batter is high')
  eq(low(ball('wicket', 'pitch', { dismissal: { type: 'bowled', bowlerId: 'bw', text: '' } })), false, 'the batter is in the upper half')
}

// How far each batting call aims: further the bolder it is, and Go big at the rope.
eq([AIM.defend < AIM.balanced && AIM.balanced < AIM.attack, AIM.attack === ROPE], [true, true], 'aim grows to the rope')

console.log('fieldShape ok')
