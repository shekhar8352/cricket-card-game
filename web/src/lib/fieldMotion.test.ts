import type { BallScene } from './ballScene'
import { DELIVERY_MS } from './ballScene'
import { fieldSpots } from './fieldShape'
import { chaserPose, gait, runner, throwPose, type Gait } from './fieldMotion'
import { BAT_LENGTH, METRES, STANDING, jointsOf, type Point, type Pose } from './figurePose'
import { nextQuality } from './quality'
import { CAMERAS, bowlerCatch, fielderAt, flightAt, handsAt, keeperMove, type P3 } from './pitch3d'

const bad: string[] = []
const check = (cond: boolean, what: string) => { if (!cond) bad.push(what) }
const flat = (a: Point, b: Point) => Math.hypot(a.x - b.x, a.y - b.y)
const dist = (a: P3, b: P3) => Math.hypot(a.x - b.x, a.y - b.y, a.z - b.z)

// Running and walking: a foot on the ground stays where it is, none goes under it, and nothing jumps.
for (const kind of ['run', 'walk'] as Gait[]) {
  let before: Pose | undefined
  let planted = 0
  for (let d = 0; d <= 400; d += 1) {
    const pose = gait(d, kind)
    const j = jointsOf(pose)
    for (const side of ['right', 'left'] as const) {
      const foot = j[side].leg.end
      check(foot.y <= 106.3, `${kind} at ${d}: ${side} foot under the ground, ${foot.y}`)
      check(flat(foot, side === 'right' ? pose.rightFoot : pose.leftFoot) < 0.3, `${kind} at ${d}: ${side} leg can't reach`)
      if (before) {
        const was = jointsOf(before)[side].leg.end
        if (foot.y > 105.9 && was.y > 105.9) { planted++; check(Math.abs(foot.x + 1 - was.x) < 0.25, `${kind} at ${d}: ${side} foot skates`) }
        check(flat(foot, was) < 5, `${kind} at ${d}: ${side} foot jumps ${flat(foot, was)}`)
        check(flat(j[side].arm.end, jointsOf(before)[side].arm.end) < 3, `${kind} at ${d}: ${side} hand jumps`)
      }
    }
    before = pose
  }
  check(planted > 150, `${kind}: hardly touches the ground`)
}
// A batter runs with the bat in hand, and reaches with it at the end.
for (const reach of [0, 0.5, 1]) for (let d = 0; d < 160; d += 10) {
  const { bat, right } = jointsOf(runner(d, reach))
  check(Math.abs(flat(bat!.top, right.arm.end) + flat(right.arm.end, bat!.toe) - BAT_LENGTH) < 0.05, `runner at ${d}: lost the bat`)
}
check(jointsOf(runner(0, 1)).bat!.toe.x > jointsOf(runner(0, 0)).bat!.toe.x + 5, 'reaches for the crease')

// The ball ends in someone's hands: the fielder's, the keeper's or the bowler's.
const spotsFor = (left: boolean) => fieldSpots('balanced', false, left)
const scenes: [string, BallScene, number][] = [
  ['stopped', { contact: 'hit', to: 'cover', air: false, end: 'stopped' }, 0], ['runs', { contact: 'hit', to: 'midwicket', air: false, end: 'runs' }, 2],
  ['caught', { contact: 'hit', to: 'long_on', air: true, end: 'caught' }, 0], ['dropped', { contact: 'hit', to: 'point', air: true, end: 'dropped' }, 1],
]
for (const left of [false, true]) {
  const spots = spotsFor(left)
  const { scale } = CAMERAS.field
  for (const [name, scene, runs] of scenes) {
    const f = fielderAt(scene, spots, left, runs)
    const end = flightAt({ scene, runs, spots, left, scale }, 1)
    const hands = handsAt(chaserPose(scene.end, 0, null), f.at, f.turn, scale)
    check(dist(hands, end) < 0.2 * scale, `${name}, left ${left}: the ball ends ${(dist(hands, end) / scale).toFixed(2)} m from the hands`)
  }
  // A throw leaves the hand.
  const scene: BallScene = { contact: 'hit', to: 'midwicket', air: false, end: 'run_out' }
  const go = (p: number) => flightAt({ scene, runs: 1, spots, left, scale }, p)
  let last = go(0)
  for (let p = 0.01; p <= 1; p += 0.01) { const now = go(p); check(dist(now, last) < 6.5, `run out at ${p.toFixed(2)}: the ball jumps ${dist(now, last)}`); last = now }
  check(go(0.62).y > 1.4 * scale, 'thrown from the ground')

  for (const up of [false, true]) for (const view of ['close', 'field'] as const) for (const contact of ['gloves', 'leave', 'stumped', 'wide'] as const) {
    const s = CAMERAS[view].scale
    const c: BallScene = { contact, to: null, air: false, end: 'close' }
    const k = keeperMove(c, left, up, DELIVERY_MS + 250, null, s)
    const end = flightAt({ scene: c, runs: 0, spots, left, scale: s, up }, 1)
    check(dist(k.hands, end) < 0.05 * s, `${contact}, left ${left}, up ${up}, ${view}: ${(dist(k.hands, end) / s).toFixed(2)} m from the gloves`)
  }
  for (const name of ['pace', 'spin'] as const) {
    const c: BallScene = { contact: 'return', to: null, air: true, end: 'close' }
    const end = flightAt({ scene: c, runs: 0, spots, left, scale: 1, bowler: name }, 1)
    check(dist(bowlerCatch(name, 1050, 1).hands, end) < 0.12, `${name}: the return catch is ${dist(bowlerCatch(name, 1050, 1).hands, end).toFixed(2)} m from the hands`)
  }
}

// Nobody knows before it counts: a catch and a drop look the same, and so does whether a stumping was made.
for (let ms = -300; ms <= 400; ms += 20) {
  check(JSON.stringify(chaserPose('caught', ms, null)) === JSON.stringify(chaserPose('dropped', ms, null)), `at ${ms}: a drop gives itself away`)
}
check(jointsOf(chaserPose('caught', 1500, 900)).right.arm.end.y < 15 && jointsOf(chaserPose('dropped', 1500, 900)).right.arm.end.y > 10, 'a catch is held up, a drop is not')

// Moves flow.
const flows = (what: string, at: (ms: number) => Pose, from: number, to: number, most: number) => {
  let before: Pose | undefined
  for (let ms = from; ms <= to; ms += 5) {
    const pose = at(ms)
    if (before) {
      const [a, b] = [jointsOf(before), jointsOf(pose)]
      for (const [k, x, y] of [['hand', a.right.arm.end, b.right.arm.end], ['other hand', a.left.arm.end, b.left.arm.end], ['hip', a.hip, b.hip], ['foot', a.left.leg.end, b.left.leg.end]] as const) check(flat(x, y) < most, `${what} at ${ms}: ${k} jumps ${flat(x, y).toFixed(1)}`)
    }
    before = pose
  }
}
flows('throw', throwPose, -140, 400, 9)
for (const end of ['stopped', 'runs', 'caught', 'dropped', 'run_out'] as const) flows(end, (ms) => chaserPose(end, ms, null), -300, 700, 9)
for (const end of ['stopped', 'caught', 'dropped'] as const) flows(`${end} settled`, (ms) => chaserPose(end, ms, ms), 0, 1500, 9)
check(METRES > 0 && !!STANDING.ready, 'has a scale')

// A phone that struggles gets a lighter picture first, and the drawn view only when that isn't enough.
const at = (ms: number, n = 60) => Array.from({ length: n }, () => ms)
check(nextQuality(at(16), 0) === 0, '60 a second stays as it is')
check(nextQuality(at(33.4), 0) === 0, 'held to 30 a second, as phones do to save power, a lighter picture is no smoother')
check(nextQuality(at(40), 0) === 1 && nextQuality(at(40), 1) === 2, 'a slow one steps down')
check(nextQuality(at(110), 0) === 2, 'a very slow one goes straight to the lightest')
check(nextQuality(at(40), 2) === 2, '25 a second on the lightest is watchable')
check(nextQuality(at(70), 2) === 'drawn', 'too slow even then')
check(nextQuality(at(40, 10), 0) === 0 && nextQuality(at(1000), 0) === 0, 'too soon to say, or nobody looking')

if (bad.length) throw new Error(`${bad.length}: ${bad.filter((_, i) => i % Math.ceil(bad.length / 16) === 0).join('\n')}`)
console.log('fieldMotion ok')
