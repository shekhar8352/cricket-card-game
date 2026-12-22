import { BONE, BONE_COUNT, REST, WRIST, bonesFor, handShift, type Frame3 } from './bodyPose'
import { DELIVERY_MS, RUN_UP } from './ballScene'
import { CHEER, KEEPER_UP, chaserPose, gait, runner, throwPose } from './fieldMotion'
import { ACTIONS, poseAt } from './figureMotion'
import { METRES, POSES, STANDING, jointsOf, type Pose } from './figurePose'
import { STROKES, armsOf, bowlerPose, slump, strokePose, type StrokeName } from './matchMotion'

const bad: string[] = []
const check = (cond: boolean, what: string) => { if (!cond) bad.push(what) }
type P = [number, number, number]
const dot = (a: P, b: P) => a[0] * b[0] + a[1] * b[1] + a[2] * b[2]
const far = (a: P, b: P) => Math.hypot(a[0] - b[0], a[1] - b[1], a[2] - b[2])
/** Where a point of the body at rest is once its bone has moved. */
const carried = (bone: number, frames: Frame3[], p: P): P => {
  const r = REST[bone], f = frames[bone]
  const d: P = [p[0] - r.o[0], p[1] - r.o[1], p[2] - r.o[2]]
  const [x, y, z] = [dot(d, r.x), dot(d, r.y), dot(d, r.z)]
  return [0, 1, 2].map((i) => f.o[i] + f.x[i] * x + f.y[i] * y + f.z[i] * z) as P
}

function human(what: string, pose: Pose, left = false) {
  const frames = bonesFor(pose, left)
  check(frames.length === BONE_COUNT, `${what}: ${frames.length} bones`)
  frames.forEach((f, i) => {
    const square = Math.abs(dot(f.x, f.y)) + Math.abs(dot(f.y, f.z)) + Math.abs(dot(f.z, f.x)) + Math.abs(dot(f.x, f.x) - 1) + Math.abs(dot(f.y, f.y) - 1)
    const right = f.x[0] * (f.y[1] * f.z[2] - f.y[2] * f.z[1]) - f.x[1] * (f.y[0] * f.z[2] - f.y[2] * f.z[0]) + f.x[2] * (f.y[0] * f.z[1] - f.y[1] * f.z[0])
    check(square < 1e-4 && Math.abs(right - 1) < 1e-3, `${what}: bone ${i} is bent out of shape`)
  })
  // Joints stay joined.
  for (const s of [0, BONE.left]) for (const [a, b] of [[BONE.upperArm, BONE.foreArm], [BONE.foreArm, BONE.hand], [BONE.thigh, BONE.shin], [BONE.shin, BONE.foot], [BONE.hand, BONE.fingers], [BONE.fingers, BONE.tips]]) {
    const joint = REST[b + s].o
    // A hand bends at the wrist, a little way back from its grip.
    if (b === BONE.hand && !s && pose.wrist) {
      const f = REST[b].y
      const wrist: P = [joint[0] + f[0] * WRIST, joint[1] + f[1] * WRIST, joint[2] + f[2] * WRIST]
      check(far(carried(a, frames, wrist), carried(b, frames, wrist)) < 0.012, `${what}: the wrist comes apart`)
      continue
    }
    const gap = far(carried(a + s, frames, joint), frames[b + s].o)
    check(gap < 0.012, `${what}: ${gap.toFixed(3)} m between bones ${a + s} and ${b + s}`)
  }
  // A shoulder goes half as far as its arm, so the sleeve isn't torn from the shirt.
  for (const side of [0, 1]) {
    const [arm, shoulder] = [BONE.upperArm + side * BONE.left, BONE.shoulder + side]
    const chest = frames[BONE.chest]
    const f = frames[shoulder]
    if (!f) { bad.push(`${what}: no shoulder`); continue }
    // Down the arm as it would be had the arm stayed at rest beside this chest.
    const y = REST[arm].y
    const rest = [0, 1, 2].map((i) => chest.x[i] * y[0] + chest.y[i] * y[1] + chest.z[i] * y[2]) as P
    const angle = (a: P, b: P) => Math.acos(Math.max(-1, Math.min(1, dot(a, b))))
    const [whole, toArm, fromRest] = [angle(rest, frames[arm].y), angle(f.y, frames[arm].y), angle(rest, f.y)]
    check(Math.abs(toArm - whole / 2) < 0.02 && Math.abs(fromRest - whole / 2) < 0.02, `${what}: shoulder ${side} is not halfway`)
    check(far(f.o, frames[arm].o) < 0.001, `${what}: shoulder ${side} is out of place`)
  }
  return frames
}

// The hands are where they always were, so bat and ball still meet them.
const batters = Object.keys(STROKES) as StrokeName[]
for (const left of [false, true]) for (const name of batters) for (let ms = 0; ms <= 1000; ms += 40) {
  const pose = strokePose(name, ms)
  const what = `${name} at ${ms}, left ${left}`
  const frames = human(what, pose, left)
  const top = armsOf(pose, left)
  for (const [arm, side] of [[top.back, left ? BONE.left : 0], [top.front, left ? 0 : BONE.left]] as const) {
    check(far(frames[BONE.hand + side].o, [arm.end.f, arm.end.u, arm.end.s]) < 0.02, `${what}: a hand has left the bat`)
  }
  // The chest faces the way it did, and the eyes look down the pitch.
  check(dot(frames[BONE.chest].x, [top.deep.f, top.deep.u, top.deep.s]) > 0.8, `${what}: chest the wrong way`)
  check(frames[BONE.head].x[0] > 0.7, `${what}: not watching the ball`)
}
const others: [string, Pose][] = [
  ...Object.entries(STANDING), ['keeper', POSES.keeper], ['keeper up', KEEPER_UP], ['cheer', CHEER], ['out', slump(strokePose('drive', 1000), 600)],
  ...[0, 0.2, 0.44, 0.7, 1].map((t): [string, Pose] => [`take ${t}`, poseAt('keeper', t * (ACTIONS.keeper.key / 0.44))]),
  ...['stopped', 'caught', 'dropped'].flatMap((end) => [-80, 0, 300].map((ms): [string, Pose] => [`${end} ${ms}`, chaserPose(end as 'caught', ms, ms > 0 ? ms : null)])),
]
for (let ms = 0; ms <= 1150; ms += 25) for (const n of ['pace', 'spin'] as const) others.push([`${n} at ${ms}`, bowlerPose(n, ms)])
for (let d = 0; d < 160; d += 10) others.push([`run ${d}`, gait(d, 'run')], [`runner ${d}`, runner(d, 0.5)], [`walk ${d}`, gait(d, 'walk')])
for (let ms = -120; ms <= 400; ms += 20) others.push([`throw ${ms}`, throwPose(ms)])
for (const [what, pose] of others) {
  const frames = human(what, pose)
  const j = jointsOf(pose)
  for (const [limb, side] of [[j.right, 0], [j.left, BONE.left]] as const) {
    const o = frames[BONE.hand + side].o
    const bend = side ? [0, 0, 0] : handShift(frames, 0)
    if (!pose.sideOn) check(Math.hypot(o[0] - bend[0] - (limb.arm.end.x - 50) * METRES, o[1] - bend[1] - (111 - limb.arm.end.y) * METRES) < 0.03, `${what}: a hand has moved`)
    // Elbows and knees only bend the way they can.
    const [a, b] = [frames[BONE.upperArm + side], frames[BONE.foreArm + side]]
    check(-dot(b.y, a.x) > -0.12, `${what}: elbow bends backwards`)
    const [t, s] = [frames[BONE.thigh + side], frames[BONE.shin + side]]
    check(-dot(s.y, t.x) < 0.12, `${what}: knee bends backwards`)
  }
}

// Nothing spins or jumps between one moment and the next.
const flows = (what: string, at: (ms: number) => Pose, to: number, from = 0) => {
  let before: Frame3[] | undefined
  for (let ms = from; ms <= to; ms += 5) {
    const now = bonesFor(at(ms), false)
    if (before) now.forEach((f, i) => {
      const turned = Math.acos(Math.min(1, dot(f.x, before![i].x)))
      // An arm that is nearly straight may roll quickly: it is round, so nobody sees it.
      const round = [BONE.upperArm, BONE.foreArm, BONE.wrist].some((b) => i === b || i === b + BONE.left)
      check(turned < (round ? 1.2 : 0.6), `${what} at ${ms}: bone ${i} spins ${turned.toFixed(2)}`)
    })
    before = now
  }
}
for (const n of batters) flows(n, (ms) => strokePose(n, ms), 1000)
for (const n of ['pace', 'spin'] as const) flows(n, (ms) => bowlerPose(n, ms), DELIVERY_MS * 1.9)
flows('throw', throwPose, 400, -120)
flows('run', (ms) => gait(ms / 3, 'run'), 900)

// The wrist is laid back as the arm comes up, straight as the ball goes, and through after it.
{
  const RELEASE = DELIVERY_MS * RUN_UP
  /** Degrees the hand is ahead of the forearm, the way the arm is swinging. */
  const ahead = (at: (ms: number) => Pose, ms: number) => {
    const f = bonesFor(at(ms), false)
    const [hand, arm] = [f[BONE.hand], f[BONE.foreArm]]
    return (Math.atan2(dot(hand.y, arm.x), dot(hand.y, arm.y)) * 180) / Math.PI
  }
  const arms: [string, (ms: number) => Pose, number, number][] = [
    ['pace', (ms) => bowlerPose('pace', ms), RELEASE, 40], ['spin', (ms) => bowlerPose('spin', ms), RELEASE, 25], ['throw', throwPose, 0, 25],
  ]
  for (const [name, at, go, much] of arms) {
    const [before, now, after] = [Math.min(...[20, 40, 60, 80].map((b) => ahead(at, go - b))), ahead(at, go), Math.max(...[20, 40, 60, 80, 120].map((b) => ahead(at, go + b)))]
    check(before < -much * 0.6, `${name}: wrist isn't laid back, ${before.toFixed(0)}`)
    check(Math.abs(now) < 2, `${name}: wrist is bent ${now.toFixed(0)} as the ball goes`)
    check(after > much * 0.6, `${name}: wrist doesn't come through, ${after.toFixed(0)}`)
    check(Math.hypot(...handShift(bonesFor(at(go), false))) < 0.003, `${name}: the ball goes from somewhere else`)
  }
  // Fingers across the seam behind it for pace; a spinner's come over the ball.
  const palm = (ms: number) => bonesFor(bowlerPose('spin', ms), false)[BONE.hand].z
  check(dot(palm(RELEASE - 40), palm(RELEASE + 60)) < 0.75, 'spin: the hand does not turn over the ball')
}
// A batter's wrists turn the bat over after it has met the ball, and never before.
for (const left of [false, true]) {
  const face = (n: StrokeName, ms: number, rolled = true) => { const p = strokePose(n, ms); const w = armsOf(rolled ? p : { ...p, roll: 0 }, left).bat.width; return [w.f, w.u, w.s] as P }
  const angle = (n: StrokeName, ms: number) => (Math.acos(Math.min(1, dot(face(n, ms), face(n, ms, false)))) * 180) / Math.PI
  for (const n of batters) check(angle(n, DELIVERY_MS) < 0.5, `${n}: meets the ball with the face turned ${angle(n, DELIVERY_MS).toFixed(0)}`)
  for (const [n, least] of [['drive', 15], ['loft', 15], ['pull', 40], ['glance', 25], ['cut', 15]] as const) check(angle(n, 760) > least, `${n}: wrists don't roll, ${angle(n, 760).toFixed(0)}`)
  for (const n of ['defend', 'leave'] as const) check(angle(n, 760) < 5, `${n}: wrists roll`)
}

if (bad.length) throw new Error(`${bad.length}: ${bad.filter((_, i) => i % Math.ceil(bad.length / 24) === 0).join('\n')}`)
console.log('bodyPose ok')
