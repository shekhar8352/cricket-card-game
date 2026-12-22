import { alive, follow, gazeAt, glance, headFor, lifeOf, turnHead, type Gaze } from './bodyLife'
import { BONE, REST, bonesFor, type Frame3, type Vec } from './bodyPose'
import { KEEPER_UP } from './fieldMotion'
import { POSES, STANDING, type Pose } from './figurePose'
import { strokePose } from './matchMotion'

const bad: string[] = []
const check = (cond: boolean, what: string) => { if (!cond) bad.push(what) }
const dot = (a: Vec, b: Vec) => a[0] * b[0] + a[1] * b[1] + a[2] * b[2]
const sub = (a: Vec, b: Vec): Vec => [a[0] - b[0], a[1] - b[1], a[2] - b[2]]
const size = (a: Vec) => Math.hypot(...a)
const unit = (a: Vec) => a.map((v) => v / size(a)) as Vec
const angle = (a: Vec, b: Vec) => (Math.acos(Math.max(-1, Math.min(1, dot(a, b)))) * 180) / Math.PI
const deg = Math.PI / 180

const people: [string, Pose][] = [['fielder', STANDING.ready], ['keeper', POSES.keeper], ['keeper up', KEEPER_UP], ['partner', STANDING.backingUp], ['batter', strokePose('defend', 0)]]

// ---- Eyes on the ball ----
for (const [who, pose] of people) {
  const frames = bonesFor(pose, false)
  const eye = frames[BONE.head].o
  for (const yaw of [-40, 0, 40]) for (const pitch of [-20, 0, 15]) {
    const target: Vec = [eye[0] + 6 * Math.cos(yaw * deg) * Math.cos(pitch * deg), eye[1] + 6 * Math.sin(pitch * deg), eye[2] + 6 * Math.sin(yaw * deg) * Math.cos(pitch * deg)]
    const want = gazeAt(frames, target)
    const { frames: now, eyes } = turnHead(frames, headFor(want), want)
    const head = now[BONE.head]
    const off = angle(head.x, unit(sub(target, eye)))
    check(off < 22, `${who}: ${off.toFixed(0)} degrees off a ball at ${yaw}, ${pitch}`)
    // The eyes make up what the head leaves.
    if (yaw && off > 4) check(Math.sign(eyes.aside) === Math.sign(yaw), `${who}: eyes go the wrong way at ${yaw}`)
    check(Math.abs(eyes.aside) <= 1 && Math.abs(eyes.up) <= 1, `${who}: eyes leave their sockets`)
    // The head stays level, on the same neck, and nothing else moves.
    check(Math.abs(head.z[1]) < 1e-6 && size(sub(head.o, eye)) < 1e-9, `${who}: head tips over or comes off`)
    check(now.every((f, i) => i === BONE.head || f === frames[i]), `${who}: more than the head turns`)
    check(Math.abs(dot(head.x, head.y)) + Math.abs(size(head.x) - 1) + Math.abs(size(head.y) - 1) < 1e-6 && dot([head.x[1] * head.y[2] - head.x[2] * head.y[1], head.x[2] * head.y[0] - head.x[0] * head.y[2], head.x[0] * head.y[1] - head.x[1] * head.y[0]], head.z) > 0.999, `${who}: head out of shape`)
  }
}
// No neck turns further than a neck can, and a ball going round behind doesn't flick the head across.
let was = headFor({ yaw: -Math.PI, pitch: 0 })
for (let y = -180; y <= 180; y += 1) {
  const now = headFor({ yaw: y * deg, pitch: 1.4 })
  check(Math.abs(now.yaw) < 66 * deg && Math.abs(now.pitch) < 41 * deg, `head turns ${(now.yaw / deg).toFixed(0)} for ${y}`)
  check(Math.abs(now.yaw - was.yaw) < 3 * deg, `head flicks at ${y}`)
  was = now
}
check(Math.abs(headFor({ yaw: Math.PI, pitch: 0 }).yaw - headFor({ yaw: -Math.PI, pitch: 0 }).yaw) < 1e-6, 'the head flicks when the ball passes behind')
// It gets there soon but not at once, and as fast whatever the frame rate.
{
  const want: Gaze = { yaw: 1, pitch: 0.2 }
  const once = follow({ yaw: 0, pitch: 0 }, want, 100)
  let steps: Gaze = { yaw: 0, pitch: 0 }
  for (let i = 0; i < 10; i++) steps = follow(steps, want, 10)
  check(once.yaw > 0.5 && once.yaw < 0.95, `after 100 ms the head has turned ${once.yaw}`)
  check(Math.abs(once.yaw - steps.yaw) < 1e-6, 'turns faster at another frame rate')
  check(follow({ yaw: 0, pitch: 0 }, want, 2000).yaw > 0.999, 'never gets there')
}
// Waiting, they look about now and then, not all at once, and mostly ahead.
{
  let away = 0, together = 0, n = 0
  for (let ms = 0; ms < 60000; ms += 100, n++) {
    const [a, b] = [glance('a', ms), glance('b', ms)]
    check(Math.abs(a.yaw) <= 0.8 && Math.abs(a.pitch) <= 0.3, `glances too far, ${a.yaw}`)
    if (a.yaw) away++
    if (a.yaw && b.yaw) together++
  }
  check(away / n > 0.08 && away / n < 0.45, `looks away ${away / n} of the time`)
  check(together < away * 0.7, 'they all look about at once')
}

// ---- Breathing, blinking, shifting weight ----
{
  const ids = ['a', 'b', 'c', 'd']
  for (const id of ids) {
    let shut = 0, blinks = 0, open = true, before = lifeOf(id, 0), low = 1, high = -1
    for (let ms = 0; ms < 60000; ms += 10) {
      const l = lifeOf(id, ms)
      check([l.breath, l.sway].every((v) => v >= -1 && v <= 1) && l.blink >= 0 && l.blink <= 1, `${id}: out of bounds at ${ms}`)
      check(Math.abs(l.breath - before.breath) < 0.03 && Math.abs(l.sway - before.sway) < 0.03 && Math.abs(l.blink - before.blink) < 0.35, `${id}: jumps at ${ms}`)
      if (l.blink > 0.5) { shut++; if (open) blinks++; open = false } else open = true
      low = Math.min(low, l.sway); high = Math.max(high, l.sway)
      before = l
    }
    check(blinks >= 9 && blinks <= 30, `${id}: blinks ${blinks} times a minute`)
    check(shut * 10 < 60000 * 0.05, `${id}: eyes shut for ${shut * 10} ms of a minute`)
    check(low < -0.6 && high > 0.6, `${id}: hardly shifts, ${low} to ${high}`)
  }
  const at = (id: string) => { const l = lifeOf(id, 5000); return `${l.breath.toFixed(1)} ${l.sway.toFixed(1)}` }
  check(new Set(ids.map(at)).size > 2, 'everyone moves together')
}
const ends = (frames: Frame3[], from: number, to: number) => {
  const [a, r, q] = [frames[from], REST[from], REST[to]]
  const d = sub(q.o, r.o)
  const [x, y, z] = [dot(d, r.x), dot(d, r.y), dot(d, r.z)]
  return size(sub([0, 1, 2].map((i) => a.o[i] + a.x[i] * x + a.y[i] * y + a.z[i] * z) as Vec, frames[to].o))
}
for (const [who, pose] of people) for (const left of [false, true]) for (const sway of [-1, -0.4, 0.5, 1]) for (const breath of [-1, 1]) {
  const still = bonesFor(pose, left)
  const { frames, shift } = alive(still, { sway, breath, blink: 0 }, 1)
  for (const side of [0, BONE.left]) {
    // Weight goes from foot to foot, and the feet stay where they are.
    const [foot, was] = [frames[BONE.foot + side], still[BONE.foot + side]]
    check(size(sub(foot.o, was.o)) < 1e-9 && foot.x === was.x, `${who}: a foot slides`)
    for (const [a, b] of [[BONE.thigh, BONE.shin], [BONE.shin, BONE.foot]]) check(ends(frames, a + side, b + side) < 0.012, `${who}, sway ${sway}: ${ends(frames, a + side, b + side).toFixed(3)} m between ${a} and ${b}`)
    check(-dot(frames[BONE.shin + side].y, frames[BONE.thigh + side].x) < 0.12, `${who}: knee bends backwards`)
    check(Math.abs(size(sub(frames[BONE.hand + side].o, still[BONE.hand + side].o)) - size(shift)) < 1e-9, `${who}: a hand comes away from what it holds`)
  }
  const hips = sub(frames[BONE.pelvis].o, still[BONE.pelvis].o)
  check(size(hips) > 0.012 && size(hips) < 0.08, `${who}, sway ${sway}: hips move ${size(hips).toFixed(3)} m`)
  check(size(sub(frames[BONE.head].o, still[BONE.head].o)) < 0.08, `${who}: the head lurches`)
}
{
  // Not while they play: with none of it, everything is exactly as drawn.
  const still = bonesFor(strokePose('drive', 600), false)
  const { frames, shift } = alive(still, { sway: 1, breath: 1, blink: 1 }, 0)
  check(frames === still && size(shift) === 0, 'moves about during a shot')
}

if (bad.length) throw new Error(`${bad.length}: ${bad.filter((_, i) => i % Math.ceil(bad.length / 20) === 0).join('\n')}`)
console.log('bodyLife ok')
