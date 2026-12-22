import { PerspectiveCamera, Vector3 } from 'three'
import type { BallEvent } from '../types/engine'
import { FIELD_ZONES, ballScene, type BallScene } from './ballScene'
import { DEEP, ROPE, fieldSpots } from './fieldShape'
import { CAMERAS, PLACES, ROPE_RADIUS, bowlerAt, deliveryAt, flightAt, releaseAt, toWorld, worldPoint, type P3, type ViewName } from './pitch3d'
import { POSES, jointsOf } from './figurePose'

function ok(cond: boolean, what: string) {
  if (!cond) throw new Error(what)
}
const dist = (a: P3, b: P3) => Math.hypot(a.x - b.x, a.y - b.y, a.z - b.z)
const views: ViewName[] = ['close', 'field']

/** Where a point is on a square picture: 0,0 is the middle, 1 the right or top edge. */
function seen(view: ViewName, p: P3) {
  const c = CAMERAS[view]
  const camera = new PerspectiveCamera(c.fov, 1, 1, 1000)
  camera.position.set(c.from.x, c.from.y, c.from.z)
  camera.lookAt(c.to.x, c.to.y, c.to.z)
  camera.updateMatrixWorld()
  return new Vector3(p.x, p.y, p.z).project(camera)
}
const inside = (view: ViewName, p: P3, edge: number) => { const s = seen(view, p); return Math.abs(s.x) <= edge && Math.abs(s.y) <= edge }

// The rope is a true circle, and every deep fielder is inside it.
ok(Math.abs(ROPE_RADIUS - (toWorld({ x: 100 + ROPE, y: 100 }).x - toWorld({ x: 100, y: 100 }).x)) < 1e-9, 'rope radius')

// The high camera sees the whole ground: the rope all round, and each deep fielder head to toe.
for (let a = 0; a < 360; a += 15) {
  const c = toWorld({ x: 100, y: 100 })
  const p = { x: c.x + ROPE_RADIUS * Math.cos((a * Math.PI) / 180), y: 0, z: c.z + ROPE_RADIUS * Math.sin((a * Math.PI) / 180) }
  ok(inside('field', p, 0.97), `the rope at ${a} degrees is out of the high picture`)
}
for (const z of FIELD_ZONES) {
  const at = toWorld(DEEP[z])
  ok(inside('field', { ...at, y: 1.8 * CAMERAS.field.scale }, 1), `${z} is out of the high picture`)
}

// Behind the bowler: bowler, ball in hand, batter, keeper and stumps all in shot, and the bowler hides neither batter nor stumps.
for (const left of [false, true]) {
  const places = PLACES(left)
  for (const pose of ['pace', 'spin'] as const) ok(inside('close', releaseAt(pose, 1), 0.95), `${pose}: the hand is out of the close picture`)
  ok(inside('close', { ...bowlerAt, y: 0 }, 0.97), 'the bowler\'s feet are out of the close picture')
  for (const at of [places.batter, places.keeper]) {
    ok(inside('close', { ...at, y: 0 }, 0.9) && inside('close', { ...at, y: 1.9 }, 0.95), `left ${left}: someone at the far end is out of shot`)
    ok(seen('close', at).x > seen('close', bowlerAt).x + 0.2, `left ${left}: the bowler is in the way`)
  }
}

let seq = 0
type Extra = Omit<Partial<BallEvent>, 'shot'> & { shot?: Partial<BallEvent['shot']> }
function ball(outcome: BallEvent['outcome'], zone: string, { shot, ...x }: Extra = {}): BallEvent {
  return {
    innings: 0, over: 0, ball: 0, seq: seq++, bowlerId: 'b', strikerId: 's', outcome, runs: 0, legal: true, extras: {},
    shot: { zone, angle: 0, aerial: false, distance: 0.5, ...shot }, commentary: '', score: 0, wickets: 0, ...x,
  }
}
const out = (type: string, zone: string, x: Extra = {}) => ball('wicket', zone, { dismissal: { type, bowlerId: 'b', text: type }, ...x })
const air = { shot: { aerial: true } }
const every: [string, BallEvent][] = [
  ['dot', ball('dot', 'cover')], ['two', ball('two', 'midwicket', { runs: 2 })], ['four', ball('four', 'point', { runs: 4 })],
  ['air four', ball('four', 'long_on', { runs: 4, ...air })], ['six', ball('six', 'long_off', { runs: 6, ...air })],
  ['bowled', out('bowled', 'pitch')], ['lbw', out('lbw', 'pitch')], ['caught', out('caught', 'cover', air)], ['run out', out('run_out', 'midwicket')],
  ['stumped', out('stumped', 'keeper')], ['c and b', out('caught_and_bowled', 'pitch', air)], ['edge', out('caught_behind', 'keeper')],
  ['wide', ball('wide', 'keeper')], ['no-ball', ball('noball', 'pitch')], ['leave', ball('dot', 'keeper', { shot: { leave: true } })],
  ['drop', ball('dot', 'cover', { ...air, chance: { type: 'caught', fielderId: 'f', converted: false } })],
]
const flight = (b: BallEvent, left: boolean, scale: number) => {
  const scene: BallScene = ballScene(b)
  return (p: number) => flightAt({ scene, runs: b.runs, spots: fieldSpots('balanced', false, left), left, scale }, p)
}

for (const [name, b] of every) for (const left of [false, true]) for (const view of views) {
  const { scale } = CAMERAS[view]
  const scene = ballScene(b)
  const go = flight(b, left, scale)
  const comes = (p: number) => deliveryAt({ scene, left, pose: 'pace', scale }, p)
  const what = `${name}, ${left ? 'left' : 'right'}-hander, ${view}`
  // One ball: out of the hand, off the pitch, and on from wherever it reached.
  ok(dist(comes(0), releaseAt('pace', scale)) < 0.01, `${what}: starts out of the hand`)
  ok(dist(comes(1), go(0)) < 0.01, `${what}: jumps at the bat`)
  for (let p = 0; p <= 1; p += 0.02) ok(comes(p).y >= 0 && go(p).y >= 0, `${what}: goes under the ground at ${p}`)
  ok(comes(0.1).z > comes(0.5).z && comes(0.5).z > comes(1).z, `${what}: doesn't come down the pitch`)
}

const six = every.find(([n]) => n === 'six')![1]
const centre = toWorld({ x: 100, y: 100 })
const fromCentre = (p: P3) => Math.hypot(p.x - centre.x, p.z - centre.z)
ok(fromCentre(flight(six, false, 3)(1)) > ROPE_RADIUS + 3, 'a six lands over the rope')
// Every point of the way over the rope is well off the ground.
for (let p = 0; p <= 1; p += 0.01) { const at = flight(six, false, 3)(p); if (Math.abs(fromCentre(at) - ROPE_RADIUS) < 2) ok(at.y > 3, 'a six clears the rope') }
// Nothing in the air tells a catch from a drop.
{
  const caught = flight(every.find(([n]) => n === 'caught')![1], false, 3)
  const drop = flight(every.find(([n]) => n === 'drop')![1], false, 3)
  for (let p = 0; p <= 1; p += 0.05) ok(dist(caught(p), drop(p)) < 1e-9, 'a drop flies as a catch does')
}
// Left-handers are the other way round.
ok(PLACES(true).batter.x === -PLACES(false).batter.x, 'left-handers stand on the other side')

// Someone facing the bowler faces up the pitch, with their feet on the grass and bones their own length.
{
  const j = jointsOf(POSES.pace)
  const at = { x: 0, y: 0, z: 0 }
  const foot = worldPoint({ x: 73, y: 111 }, 0, at, 0, 1)
  ok(Math.abs(foot.y) < 1e-9, 'feet on the ground')
  const a = worldPoint(j.right.arm.root, 0.2, at, 1, 2)
  const b = worldPoint(j.right.arm.mid, 0.2, at, 1, 2)
  const a0 = worldPoint(j.right.arm.root, 0.2, at, 0, 1)
  const b0 = worldPoint(j.right.arm.mid, 0.2, at, 0, 1)
  ok(Math.abs(dist(a, b) - 2 * dist(a0, b0)) < 1e-9, 'turning and scaling keep the shape')
}

console.log('pitch3d ok')
