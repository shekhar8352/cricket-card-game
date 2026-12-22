import type { BallScene, Contact } from './ballScene'
import { DELIVERY_MS, FIELD_ZONES, RUN_UP } from './ballScene'
import { BONES, METRES, POSES, jointsOf } from './figurePose'
import { BLADE, STROKES, STROKE_END, BOWLED_BY, armsOf, bowlerPose, middleOfBat, slump, strokeFor, strokePose, type StrokeName, type V } from './matchMotion'
import { bowlerAt, bowlerMove, releaseAt } from './pitch3d'

function ok(cond: boolean, what: string) {
  if (!cond) throw new Error(what)
}
const dist = (a: V, b: V) => Math.hypot(a.f - b.f, a.u - b.u, a.s - b.s)
const flat = (a: { x: number; y: number }, b: { x: number; y: number }) => Math.hypot(a.x - b.x, a.y - b.y)
const STEP = 5
const upTo = (ms: number) => Array.from({ length: Math.round(ms / STEP) + 1 }, (_, i) => i * STEP)
const bad: string[] = []
const check = (cond: boolean, what: string) => { if (!cond) bad.push(what) }

// Every shot: hands never leave the bat, bones keep their length, nothing jumps, and nothing goes through the ground.
for (const name of Object.keys(STROKES) as StrokeName[]) {
  let before: Record<string, V> | undefined
  for (const ms of upTo(STROKE_END + 50)) {
    const pose = strokePose(name, ms)
    const { back, front, bat } = armsOf(pose, false)
    for (const [side, arm] of [['back', back], ['front', front]] as const) {
      check(Math.abs(dist(arm.root, arm.mid) - BONES.upperArm * METRES) < 1e-6 && Math.abs(dist(arm.mid, arm.end) - BONES.foreArm * METRES) < 1e-6, `${name} at ${ms}: ${side} arm stretches`)
      check(Math.abs(dist(bat.top, arm.end) + dist(arm.end, bat.toe) - dist(bat.top, bat.toe)) < 0.012, `${name} at ${ms}: ${side} hand is off the bat`)
    }
    check(bat.toe.u > -0.01, `${name} at ${ms}: the bat is under the ground, ${bat.toe.u}`)
    const now: Record<string, V> = { toe: bat.toe, backElbow: back.mid, frontElbow: front.mid, backHand: back.end, frontHand: front.end }
    if (before) for (const k of Object.keys(now)) check(dist(now[k], before[k]) < (k === 'toe' ? 0.2 : 0.09), `${name} at ${ms}: ${k} jumps ${dist(now[k], before[k]).toFixed(3)}`)
    before = now
    const j = jointsOf(pose)
    for (const leg of [j.right.leg, j.left.leg]) check(leg.end.y < 107.5, `${name} at ${ms}: a foot is under the ground`)
  }
  // Out: the head and the bat go down, still in both hands.
  for (const ms of upTo(700)) {
    const { back, front, bat } = armsOf(slump(strokePose(name, STROKE_END), ms), false)
    for (const arm of [back, front]) check(Math.abs(dist(bat.top, arm.end) + dist(arm.end, bat.toe) - dist(bat.top, bat.toe)) < 0.03, `${name} out at ${ms}: a hand is off the bat`)
    check(bat.toe.u > -0.01, `${name} out at ${ms}: the bat is under the ground`)
  }
  // From the stance, and held at the end.
  check(flat(jointsOf(strokePose(name, 0)).hip, POSES.bat.hip) < 0.01, `${name}: doesn't start in the stance`)
  // The front foot is down before the ball arrives, and stays.
  const planted = jointsOf(strokePose(name, 540)).left.leg.end
  for (const ms of upTo(STROKE_END).filter((m) => m >= 540)) check(flat(jointsOf(strokePose(name, ms)).left.leg.end, planted) < 1.5, `${name} at ${ms}: the front foot slides`)
}
// A left-hander is the mirror image.
{
  const r = armsOf(strokePose('pull', 600), false)
  const l = armsOf(strokePose('pull', 600), true)
  ok(Math.abs(r.bat.toe.s + l.bat.toe.s) < 1e-9 && Math.abs(r.front.mid.s + l.front.mid.s) < 1e-9 && r.bat.toe.f === l.bat.toe.f, 'left-handers mirror')
}

// The ball is met on the blade, somewhere a ball can be.
for (const name of ['drive', 'loft', 'cut', 'pull', 'glance', 'defend'] as const) {
  const m = middleOfBat(name)
  const { bat } = armsOf(strokePose(name, DELIVERY_MS), false)
  check(Math.abs(dist(bat.top, m) - BLADE * METRES) < 1e-6, `${name}: not on the middle`)
  check(m.f > 0 && m.f < 1.2 && m.u > 0.2 && m.u < 1.4 && m.s > 0 && m.s < 1.2, `${name}: met at ${JSON.stringify(m)}`)
}
check(middleOfBat('cut').u > 0.5 && middleOfBat('pull').u > 0.8, 'cuts and pulls are off shorter, higher balls')

// The shot suits where the ball goes, and never tells what becomes of it.
const scene = (contact: Contact, to: BallScene['to'], air: boolean, end: BallScene['end']): BallScene => ({ contact, to, air, end })
for (const z of FIELD_ZONES) for (const air of [false, true]) {
  const ends = (['stopped', 'runs', 'rope', 'over_rope', 'caught', 'dropped', 'run_out'] as const).map((e) => strokeFor(scene('hit', z, air, e)))
  ok(new Set(ends).size === 1, `${z}: the shot gives the result away`)
}
ok(strokeFor(scene('hit', 'cover', false, 'runs')) === 'drive' && strokeFor(scene('hit', 'cover', true, 'caught')) === 'loft', 'in front of square is driven')
ok(strokeFor(scene('hit', 'point', false, 'runs')) === 'cut' && strokeFor(scene('hit', 'square_leg', true, 'over_rope')) === 'pull', 'square is cut or pulled')
ok(strokeFor(scene('leave', null, false, 'close')) === 'leave', 'a leave is left')
ok(strokeFor(scene('block', null, false, 'close')) === 'defend', 'a block is defended')

// The bowler runs in, lets go when the ball leaves, with a straight arm, and follows through.
const RELEASE = DELIVERY_MS * RUN_UP
for (const name of ['pace', 'spin'] as const) {
  let before: ReturnType<typeof bowlerMove> | undefined
  for (const ms of upTo(BOWLED_BY + 50)) {
    const now = bowlerMove(name, ms, 1)
    const j = jointsOf(now.pose)
    const place = (p: { x: number; y: number }) => ({ x: -now.at.z / METRES + p.x, y: p.y })
    if (before) {
      const was = jointsOf(before.pose)
      const old = (p: { x: number; y: number }) => ({ x: -before!.at.z / METRES + p.x, y: p.y })
      for (const [k, a, b] of [['hip', j.hip, was.hip], ['hand', j.right.arm.end, was.right.arm.end], ['foot', j.right.leg.end, was.right.leg.end], ['front foot', j.left.leg.end, was.left.leg.end]] as const) {
        check(flat(place(a), old(b)) < 13, `${name} at ${ms}: ${k} jumps ${flat(place(a), old(b)).toFixed(1)}`)
      }
      check(now.at.z <= before.at.z + 1e-9, `${name} at ${ms}: runs backwards`)
    }
    check(j.left.leg.end.y < 107.5 && j.right.leg.end.y < 107.5, `${name} at ${ms}: a foot is under the ground`)
    before = now
  }
  ok(bowlerMove(name, 0, 1).at.z > bowlerAt.z + 0.4, `${name}: has no run-up`)
  const go = bowlerMove(name, RELEASE, 1)
  ok(Math.abs(go.at.z - bowlerAt.z) < 1e-6 && flat(jointsOf(go.pose).ball!, jointsOf(POSES[name]).ball!) < 0.5, `${name}: lets go somewhere else`)
  ok(Math.abs(go.ball.y - releaseAt(name, 1).y) < 0.01, `${name}: the ball isn't in the hand`)
  for (let ms = RELEASE - 35; ms <= RELEASE; ms += 5) {
    const { root, mid, end } = jointsOf(bowlerPose(name, ms)).right.arm
    const c = ((root.x - mid.x) * (end.x - mid.x) + (root.y - mid.y) * (end.y - mid.y)) / (flat(root, mid) * flat(end, mid))
    check((Math.acos(Math.max(-1, Math.min(1, c))) * 180) / Math.PI >= 160, `${name} at ${ms}: throws it`)
  }
  const down = jointsOf(bowlerPose(name, 300)).left.leg.end
  for (const ms of upTo(BOWLED_BY).filter((m) => m >= 300)) check(flat(jointsOf(bowlerPose(name, ms)).left.leg.end, down) < 1.5, `${name} at ${ms}: the front foot slides`)
}

if (bad.length) throw new Error(`${bad.length}: ${bad.filter((_, i) => i % Math.ceil(bad.length / 14) === 0).join('\n')}`)
console.log('matchMotion ok')
