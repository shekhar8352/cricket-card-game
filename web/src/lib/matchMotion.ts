import { DELIVERY_MS, RUN_UP, type BallScene } from './ballScene'
import { ACTIONS, mixPoses, sample, trackOf, type Frame, type Track } from './figureMotion'
import { BAT_LENGTH, BONES, BOTTOM_HAND, GROUND, METRES, POSES, TOP_HAND, jointsOf, type Pose } from './figurePose'

/**
 * How the bowler and the batter move in the match, in milliseconds from the
 * start of the run-up at 1x. The ball is let go and met when ballScene says, so
 * a shot is built round that and never the other way about.
 */

// ---- The bowler ----

const RELEASE = DELIVERY_MS * RUN_UP
/** When the back foot lands for the delivery stride, and the run is over. */
const LANDS = 130
/** The follow-through is done. */
export const BOWLED_BY = 1150
/** Metres covered between the start of a ball and that landing. */
export const RUN_LENGTH = { pace: 1.05, spin: 0.55 }
/** How much of the run is behind them, 0 to 1. It is over once the back foot is down. */
export const travelled = (ms: number) => Math.min(1, Math.max(0, ms / LANDS))

/** The card's action, fitted between landing, release and after. */
function bowling(name: 'pace' | 'spin', first: Frame, last: Frame[]): Track {
  const { key, frames } = ACTIONS[name]
  const own = frames.filter((f) => f.at > 0 && f.at < 1)
  const gather = own[0].at
  const time = (t: number) => (t <= key ? LANDS + ((t - gather) / (key - gather)) * (RELEASE - LANDS) : RELEASE + (t - key) * 1250)
  return trackOf(POSES[name], [first, ...own.map((f) => ({ ...f, at: time(f.at) })), ...last])
}
const BOWLING = {
  pace: bowling('pace',
    { at: 0, hip: { x: 32, y: 61 }, lean: 13, headLean: 10, shoulder: { x: 1, y: 0 }, rightFoot: { x: 54, y: 90 }, rightHeel: 10, leftFoot: { x: 16, y: 101 }, leftHeel: 46, right: { angle: 20, out: 0.72 }, left: { angle: 66, out: 0.7 } },
    [
      { at: 850, hip: { x: 80, y: 66 }, lean: 26, headLean: 14, shoulder: { x: 1, y: 0 }, rightFoot: { x: 92, y: 106 }, rightHeel: 0, right: { angle: -338, out: 0.86 }, left: { angle: -10, out: 0.84 } },
      { at: BOWLED_BY, hip: { x: 83, y: 64 }, lean: 14, headLean: 8, shoulder: { x: 0, y: 0 }, rightFoot: { x: 92, y: 106 }, rightHeel: 0, right: { angle: -330, out: 0.88 }, left: { angle: 24, out: 0.88 } },
    ]),
  spin: bowling('spin',
    { at: 0, hip: { x: 33, y: 62 }, lean: 8, headLean: 8, shoulder: { x: 1, y: 0 }, rightFoot: { x: 46, y: 97 }, rightHeel: 6, leftFoot: { x: 21, y: 104 }, leftHeel: 30, right: { angle: 30, out: 0.7 }, left: { angle: 60, out: 0.7 } },
    [
      { at: 820, hip: { x: 66, y: 65 }, lean: 16, headLean: 12, shoulder: { x: 1, y: 0 }, rightFoot: { x: 76, y: 106 }, rightHeel: 0, right: { angle: -336, out: 0.86 }, left: { angle: 0, out: 0.84 } },
      { at: BOWLED_BY, hip: { x: 69, y: 63.5 }, lean: 10, headLean: 8, shoulder: { x: 0, y: 0 }, rightFoot: { x: 76, y: 106 }, rightHeel: 0, right: { angle: -330, out: 0.88 }, left: { angle: 24, out: 0.88 } },
    ]),
}
export const bowlerPose = (name: 'pace' | 'spin', ms: number): Pose => sample(POSES[name], BOWLING[name], ms)

// ---- The batter ----

export type StrokeName = 'drive' | 'loft' | 'cut' | 'pull' | 'glance' | 'defend' | 'leave' | 'advance'
/** The shot is over, and held. */
export const STROKE_END = 1000
/** How far in front of the chest the hands rest in the stance. */
const SIDE = 0.3
const REST: Pose = { ...POSES.bat, across: 0, side: SIDE, twist: 0 }
const HIT = DELIVERY_MS

const lift: Frame = { at: 300, hip: { x: 43, y: 65 }, lean: 10, headLean: 22, bat: { top: { x: 46, y: 58 }, angle: -148 }, side: 0.24 }
const stride = { leftFoot: { x: 70, y: 106 } }
/** On the back foot, for a ball that gets up. */
const back = { hip: { x: 40, y: 62.5 }, rightFoot: { x: 29, y: 106 }, leftFoot: { x: 50, y: 106 } }

const FRAMES: Record<StrokeName, Frame[]> = {
  drive: [
    { at: 0 }, lift,
    { at: 480, hip: { x: 48, y: 67.5 }, lean: 18, headLean: 26, ...stride, bat: { top: { x: 53, y: 62 }, angle: -146 }, side: 0.26 },
    { at: HIT, hip: { x: 50, y: 68 }, lean: 21, headLean: 30, ...stride, rightHeel: 22, bat: { top: { x: 69, y: 55 }, angle: 8 }, side: 0.32, twist: 12 },
    { at: 730, hip: { x: 50, y: 68 }, lean: 18, headLean: 26, ...stride, rightHeel: 28, bat: { top: { x: 72, y: 51 }, angle: 150 }, side: 0.24, twist: 30, roll: 26 },
    { at: STROKE_END, hip: { x: 50, y: 68 }, lean: 18, headLean: 26, ...stride, rightHeel: 28, bat: { top: { x: 72, y: 50 }, angle: 154 }, side: 0.22, twist: 30, roll: 30 },
  ],
  loft: [
    { at: 0 }, { ...lift, bat: { top: { x: 44, y: 56 }, angle: -156 } },
    { at: 480, hip: { x: 47, y: 67 }, lean: 13, headLean: 24, ...stride, bat: { top: { x: 50, y: 60 }, angle: -152 }, side: 0.26 },
    { at: HIT, hip: { x: 48, y: 67.5 }, lean: 15, headLean: 28, ...stride, rightHeel: 24, bat: { top: { x: 67, y: 55 }, angle: 18 }, side: 0.32, twist: 18 },
    { at: 740, hip: { x: 50, y: 67 }, lean: 10, headLean: 16, ...stride, rightHeel: 36, bat: { top: { x: 68, y: 34 }, angle: 190 }, side: 0.2, twist: 50, roll: 34 },
    { at: STROKE_END, hip: { x: 50, y: 66.5 }, lean: 6, headLean: 12, ...stride, rightHeel: 40, bat: { top: { x: 62, y: 31 }, angle: 232 }, side: 0.14, twist: 64, roll: 60 },
  ],
  cut: [
    { at: 0 }, { ...lift, bat: { top: { x: 44, y: 50 }, angle: -146 } },
    { at: 480, ...back, lean: 8, headLean: 20, bat: { top: { x: 43, y: 48 }, angle: -118 }, across: 16, side: 0.24 },
    { at: HIT, ...back, lean: 14, headLean: 26, bat: { top: { x: 55, y: 55 }, angle: 12 }, across: 62, side: 0.4, twist: 6 },
    { at: 730, ...back, lean: 14, headLean: 24, bat: { top: { x: 62, y: 50 }, angle: 104 }, across: 22, side: 0.32, twist: 24, roll: -30 },
    { at: STROKE_END, ...back, lean: 12, headLean: 20, bat: { top: { x: 60, y: 44 }, angle: 146 }, across: -18, side: 0.24, twist: 34, roll: -20 },
  ],
  pull: [
    { at: 0 }, { ...lift, bat: { top: { x: 44, y: 50 }, angle: -146 } },
    { at: 480, ...back, lean: 6, headLean: 18, bat: { top: { x: 46, y: 47 }, angle: -104 }, across: 24, side: 0.28, twist: 14 },
    { at: 550, ...back, lean: 7, headLean: 20, bat: { top: { x: 54, y: 49 }, angle: -10 }, across: 66, side: 0.36, twist: 30 },
    { at: HIT, ...back, lean: 8, headLean: 22, bat: { top: { x: 64, y: 50 }, angle: 76 }, across: 32, side: 0.34, twist: 52 },
    { at: 730, ...back, lean: 6, headLean: 16, rightHeel: 26, bat: { top: { x: 66, y: 42 }, angle: 122 }, across: -44, side: 0.14, twist: 78, roll: 66 },
    { at: STROKE_END, ...back, lean: 4, headLean: 12, rightHeel: 34, bat: { top: { x: 62, y: 37 }, angle: 168 }, across: -52, side: 0.06, twist: 88, roll: 84 },
  ],
  glance: [
    { at: 0 }, { ...lift, bat: { top: { x: 50, y: 57 }, angle: -120 } },
    { at: 480, hip: { x: 46, y: 65.5 }, lean: 14, headLean: 24, leftFoot: { x: 64, y: 106 }, bat: { top: { x: 56, y: 57 }, angle: -70 }, side: 0.28 },
    { at: HIT, hip: { x: 47, y: 66 }, lean: 17, headLean: 28, leftFoot: { x: 64, y: 106 }, bat: { top: { x: 67, y: 54 }, angle: 2 }, side: 0.26, twist: 16 },
    { at: 730, hip: { x: 47, y: 66 }, lean: 16, headLean: 24, leftFoot: { x: 64, y: 106 }, bat: { top: { x: 67, y: 53 }, angle: 58 }, across: -40, side: 0.24, twist: 34, roll: 46 },
    { at: STROKE_END, hip: { x: 47, y: 66 }, lean: 16, headLean: 24, leftFoot: { x: 64, y: 106 }, bat: { top: { x: 67, y: 53 }, angle: 64 }, across: -44, side: 0.24, twist: 36, roll: 52 },
  ],
  defend: [
    { at: 0 }, { ...lift, bat: { top: { x: 52, y: 57 }, angle: -96 } },
    { at: 480, hip: { x: 48, y: 67 }, lean: 18, headLean: 28, ...stride, bat: { top: { x: 60, y: 57 }, angle: -52 }, side: 0.28 },
    { at: HIT, hip: { x: 50, y: 68 }, lean: 22, headLean: 32, ...stride, rightHeel: 18, bat: { top: { x: 74, y: 55 }, angle: -10 }, side: 0.28 },
    { at: STROKE_END, hip: { x: 50, y: 68 }, lean: 22, headLean: 32, ...stride, rightHeel: 18, bat: { top: { x: 75, y: 55 }, angle: -6 }, side: 0.28 },
  ],
  leave: [
    { at: 0 }, lift,
    { at: 480, hip: { x: 47, y: 66 }, lean: 14, headLean: 24, leftFoot: { x: 66, y: 106 }, bat: { top: { x: 56, y: 46 }, angle: -160 }, side: 0.2 },
    { at: HIT, hip: { x: 47, y: 66 }, lean: 14, headLean: 26, leftFoot: { x: 66, y: 106 }, bat: { top: { x: 60, y: 38 }, angle: -166 }, side: 0.16 },
    { at: STROKE_END, hip: { x: 47, y: 66 }, lean: 13, headLean: 24, leftFoot: { x: 66, y: 106 }, bat: { top: { x: 60, y: 37 }, angle: -164 }, side: 0.16 },
  ],
  /** Down the pitch, and beaten: out of the crease. */
  advance: [
    { at: 0 },
    { at: 300, hip: { x: 66, y: 64 }, lean: 12, headLean: 22, rightFoot: { x: 62, y: 104 }, rightHeel: 16, leftFoot: { x: 78, y: 102 }, bat: { top: { x: 67, y: 57 }, angle: -140 }, side: 0.26 },
    { at: 480, hip: { x: 85, y: 67.5 }, lean: 18, headLean: 26, rightFoot: { x: 70, y: 106 }, leftFoot: { x: 107, y: 106 }, bat: { top: { x: 90, y: 62 }, angle: -146 }, side: 0.26 },
    { at: HIT, hip: { x: 87, y: 68 }, lean: 21, headLean: 30, rightFoot: { x: 70, y: 106 }, leftFoot: { x: 107, y: 106 }, rightHeel: 20, bat: { top: { x: 106, y: 55 }, angle: 8 }, side: 0.3, twist: 12 },
    { at: 730, hip: { x: 87, y: 68 }, lean: 18, headLean: 24, rightFoot: { x: 70, y: 106 }, leftFoot: { x: 107, y: 106 }, rightHeel: 26, bat: { top: { x: 108, y: 52 }, angle: 128 }, side: 0.24, twist: 28, roll: 24 },
    { at: STROKE_END, hip: { x: 87, y: 68 }, lean: 18, headLean: 24, rightFoot: { x: 70, y: 106 }, leftFoot: { x: 107, y: 106 }, rightHeel: 26, bat: { top: { x: 108, y: 52 }, angle: 134 }, side: 0.24, twist: 28, roll: 28 },
  ],
}
/** short: played off the back foot, to a ball that pitches shorter. */
export const STROKES = Object.fromEntries((Object.keys(FRAMES) as StrokeName[]).map((n) => [n, { track: trackOf(REST, FRAMES[n]), short: n === 'cut' || n === 'pull' }])) as Record<StrokeName, { track: Track; short: boolean }>
export const strokePose = (name: StrokeName, ms: number): Pose => sample(REST, STROKES[name].track, ms)

/** A batter who is out, ms after hearing it: the bat comes down and so does the head. */
export function slump(from: Pose, ms: number): Pose {
  const p = Math.min(1, Math.max(0, ms / 600))
  const down: Pose = {
    ...from, lean: 18, headLean: 58, across: 0, side: 0.24, twist: 20, bat: { top: { x: from.hip.x + 15, y: 58 }, angle: 4 },
  }
  return mixPoses(from, down, p * p * (3 - 2 * p))
}

/** The shot for where the ball goes. What becomes of it afterwards is not looked at, so a shot can't give it away. */
export function strokeFor({ contact, to, air }: BallScene): StrokeName {
  switch (contact) {
    case 'leave': case 'wide': return 'leave'
    case 'stumped': return 'advance'
    case 'return': return 'loft'
    case 'hit': break
    default: return 'defend'
  }
  switch (to) {
    case 'point': case 'third_man': return 'cut'
    case 'midwicket': case 'square_leg': return 'pull'
    case 'fine_leg': return air ? 'pull' : 'glance'
    default: return air ? 'loft' : 'drive'
  }
}

// ---- A batter's arms and bat in the round ----

/** Metres from a figure's middle: forward, up, and aside to its right. */
export interface V { f: number; u: number; s: number }
export interface Bone { root: V; mid: V; end: V }
/** How far a batter leans over the ball. */
const OVER = 0.1
/** How far down the bat its middle is. */
export const BLADE = 35

const add = (a: V, b: V, k = 1): V => ({ f: a.f + b.f * k, u: a.u + b.u * k, s: a.s + b.s * k })
const dot = (a: V, b: V) => a.f * b.f + a.u * b.u + a.s * b.s
const unit = (a: V): V => add({ f: 0, u: 0, s: 0 }, a, 1 / (Math.hypot(a.f, a.u, a.s) || 1))
const rad = (deg: number) => (deg * Math.PI) / 180

/** Two bones from root to a point, the elbow on the side of hint. */
function reach(root: V, to: V, hint: V): Bone {
  const upper = BONES.upperArm * METRES
  const lower = BONES.foreArm * METRES
  const way = add(to, root, -1)
  const d = Math.min(Math.max(Math.hypot(way.f, way.u, way.s), 0.01), (upper + lower) * 0.999)
  const u = unit(way)
  const a = (d * d + upper * upper - lower * lower) / (2 * d)
  const out = unit(add(hint, u, -dot(hint, u)))
  return { root, mid: add(add(root, u, a), out, Math.sqrt(Math.max(0, upper * upper - a * a))), end: add(root, u, d) }
}

export interface BatterTop { neck: V; back: Bone; front: Bone; bat: { top: V; toe: V; width: V; face: V }; wide: V; deep: V }
/** Everything above a batter's hips. A left-hander's is the mirror image. */
export function armsOf(pose: Pose, left: boolean): BatterTop {
  const j = jointsOf(pose)
  const up = (y: number) => (GROUND - y) * METRES
  const on = (x: number) => (x - 50) * METRES
  const turn = rad(pose.twist ?? 0)
  const angle = rad(pose.bat!.angle)
  const across = rad(pose.across ?? 0)
  const { top } = pose.bat!
  const neck: V = { f: on(j.neck.x), u: up(j.neck.y), s: OVER }
  const wide: V = { f: Math.cos(turn), u: 0, s: -Math.sin(turn) }
  const deep: V = { f: Math.sin(turn), u: 0, s: Math.cos(turn) }
  const shoulder = (side: 1 | -1): V => add({ ...neck, u: up(j.neck.y + side * pose.shoulder.y) }, wide, side * pose.shoulder.x * METRES)
  const down: V = { f: Math.sin(angle) * Math.cos(across), u: -Math.cos(angle) * Math.cos(across), s: Math.sin(across) }
  const square: V = { f: Math.cos(angle), u: Math.sin(angle), s: 0 }
  const level: V = { f: down.u * square.s - down.s * square.u, u: down.s * square.f - down.f * square.s, s: down.f * square.u - down.u * square.f }
  // The wrists roll it over once the ball has gone.
  const roll = rad(pose.roll ?? 0)
  const none: V = { f: 0, u: 0, s: 0 }
  const face = add(add(none, square, Math.cos(roll)), level, -Math.sin(roll))
  const width = add(add(none, level, Math.cos(roll)), square, Math.sin(roll))
  const handle: V = { f: on(top.x), u: up(top.y), s: pose.side ?? SIDE }
  const grip = (along: number) => add(handle, down, along * METRES)
  const all: BatterTop = {
    neck,
    back: reach(shoulder(1), grip(BOTTOM_HAND), { f: -0.7, u: -0.6, s: 0.5 }),
    front: reach(shoulder(-1), grip(TOP_HAND), { f: 0.9, u: 0.3, s: 0 }),
    bat: { top: handle, toe: grip(BAT_LENGTH), width, face },
    wide, deep,
  }
  if (!left) return all
  const m = (v: V): V => ({ ...v, s: -v.s })
  const bone = (b: Bone): Bone => ({ root: m(b.root), mid: m(b.mid), end: m(b.end) })
  return { neck: m(neck), back: bone(all.back), front: bone(all.front), bat: { top: m(all.bat.top), toe: m(all.bat.toe), width: m(width), face: m(face) }, wide: m(wide), deep: m(deep) }
}

/** Where a right-hander's bat meets the ball. */
export function middleOfBat(name: StrokeName): V {
  const { bat } = armsOf(strokePose(name, HIT), false)
  return add(bat.top, unit(add(bat.toe, bat.top, -1)), BLADE * METRES)
}
