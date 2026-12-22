import { ARM, POSES, along, jointsOf, type Point, type Pose, type PoseName } from './figurePose'

/**
 * What each player does when their card comes alive, once: a drive, a lofted
 * drive, a keeper's take, a pace or a spin delivery. An action starts and ends
 * in the card's still pose. Times run from 0 to 1.
 */

interface Swing { angle: number; out: number }
/** A moment of an action. What it leaves out is as in the still pose. */
export interface Frame extends Partial<Pick<Pose, 'hip' | 'lean' | 'headLean' | 'shoulder' | 'rightFoot' | 'leftFoot' | 'rightHeel' | 'leftHeel' | 'bat' | 'across' | 'side' | 'twist' | 'wrist' | 'roll'>> {
  at: number
  right?: Swing
  left?: Swing
  /** Full circles the right arm has gone round, for a still pose after the arm came over. */
  turns?: number
}

interface Action {
  ms: number
  /** When it matters: the ball is let go, hit or taken. */
  key: number
  frames: Frame[]
}

export const ACTIONS: Record<PoseName, Action> = {
  /** Back and across, stride to the pitch of it, through the line, and back to the stance. */
  bat: {
    ms: 1700, key: 0.46,
    frames: [
      { at: 0 },
      { at: 0.2, hip: { x: 43, y: 65 }, lean: 10, headLean: 22, bat: { top: { x: 46, y: 58 }, angle: -148 } },
      { at: 0.34, hip: { x: 48, y: 67.5 }, lean: 18, headLean: 26, leftFoot: { x: 70, y: 106 }, bat: { top: { x: 53, y: 62 }, angle: -150 } },
      { at: 0.46, hip: { x: 50, y: 68 }, lean: 21, headLean: 30, leftFoot: { x: 70, y: 106 }, rightHeel: 22, bat: { top: { x: 69, y: 55 }, angle: 8 } },
      { at: 0.58, hip: { x: 50, y: 68 }, lean: 18, headLean: 26, leftFoot: { x: 70, y: 106 }, rightHeel: 28, bat: { top: { x: 73, y: 53 }, angle: 150 } },
      { at: 0.72, hip: { x: 50, y: 68 }, lean: 18, headLean: 26, leftFoot: { x: 70, y: 106 }, rightHeel: 28, bat: { top: { x: 73, y: 53 }, angle: 152 } },
      { at: 1 },
    ],
  },
  /** Steps out and hits it over the top, then holds the pose. */
  allround: {
    ms: 1700, key: 0.55,
    frames: [
      { at: 0 },
      { at: 0.1, hip: { x: 37.5, y: 67.4 }, lean: 15, bat: { top: { x: 54, y: 55 }, angle: 105 } },
      { at: 0.3, hip: { x: 32, y: 65 }, lean: 8, headLean: 20, rightFoot: { x: 16, y: 106 }, rightHeel: 0, leftFoot: { x: 45, y: 104 }, bat: { top: { x: 36, y: 58 }, angle: -150 } },
      { at: 0.43, hip: { x: 37, y: 67.5 }, lean: 14, rightFoot: { x: 15, y: 104 }, rightHeel: 20, bat: { top: { x: 43, y: 61 }, angle: -158 } },
      { at: 0.55, lean: 20, headLean: 30, bat: { top: { x: 58, y: 56 }, angle: 12 } },
      { at: 0.68, lean: 16, headLean: 22, bat: { top: { x: 67, y: 52 }, angle: 168 } },
      { at: 0.85 },
      { at: 1 },
    ],
  },
  /** Stays down for it, rises with the bounce, takes it in front and gives with the ball. */
  keeper: {
    ms: 1300, key: 0.44,
    frames: [
      { at: 0 },
      { at: 0.22, hip: { x: 36, y: 82 }, lean: 40, headLean: 26 },
      { at: 0.44, hip: { x: 38, y: 74 }, lean: 32, headLean: 26, rightHeel: 24, right: { angle: 72, out: 0.93 }, left: { angle: 77, out: 0.97 } },
      { at: 0.62, hip: { x: 34, y: 76 }, lean: 28, headLean: 30, right: { angle: 50, out: 0.72 }, left: { angle: 58, out: 0.76 } },
      { at: 0.76, hip: { x: 34, y: 77 }, lean: 28, headLean: 30, right: { angle: 50, out: 0.72 }, left: { angle: 58, out: 0.76 } },
      { at: 1 },
    ],
  },
  /** Gather, stride, over the top against a braced front leg, and down past the left knee. */
  pace: {
    ms: 1750, key: 0.48,
    frames: [
      { at: 0 },
      { at: 0.18, hip: { x: 28, y: 62 }, lean: -8, headLean: 6, shoulder: { x: -1, y: 1 }, rightFoot: { x: 18, y: 106 }, rightHeel: 0, leftFoot: { x: 48, y: 88 }, leftHeel: 18, right: { angle: 120, out: 0.55 }, left: { angle: 158, out: 0.94 } },
      { at: 0.33, hip: { x: 36, y: 66.5 }, lean: -2, headLean: 8, shoulder: { x: -2, y: 1 }, rightFoot: { x: 17, y: 103 }, rightHeel: 22, leftFoot: { x: 71, y: 102 }, leftHeel: -16, right: { angle: -48, out: 0.94 }, left: { angle: 118, out: 0.95 }, wrist: -34, roll: 60 },
      { at: 0.41, hip: { x: 42, y: 68.5 }, lean: 8, headLean: 10, shoulder: { x: -1, y: -1.5 }, rightFoot: { x: 16, y: 100 }, rightHeel: 38, right: { angle: -122, out: 0.985 }, left: { angle: 82, out: 0.84 }, wrist: -52, roll: 80 },
      { at: 0.48, turns: -1, roll: 85 },
      { at: 0.58, hip: { x: 53, y: 68 }, lean: 40, headLean: 22, shoulder: { x: 3, y: 0 }, rightFoot: { x: 24, y: 95 }, rightHeel: 58, right: { angle: -304, out: 0.96 }, left: { angle: -34, out: 0.8 }, wrist: 62, roll: 45 },
      { at: 0.7, hip: { x: 58, y: 67 }, lean: 50, headLean: 30, shoulder: { x: 3, y: 1 }, rightFoot: { x: 44, y: 95 }, rightHeel: 52, right: { angle: -366, out: 0.94 }, left: { angle: -66, out: 0.84 }, wrist: 40, roll: 15 },
      { at: 1, turns: -1 },
    ],
  },
  /** A short, upright gather, a pivot on the front foot, and the arm over beside the ear. */
  spin: {
    ms: 1750, key: 0.48,
    frames: [
      { at: 0 },
      { at: 0.19, hip: { x: 31, y: 62 }, lean: 0, headLean: 8, shoulder: { x: -1, y: 1 }, rightFoot: { x: 23, y: 106 }, rightHeel: 0, leftFoot: { x: 47, y: 95 }, leftHeel: 14, right: { angle: 112, out: 0.5 }, left: { angle: 146, out: 0.88 } },
      { at: 0.33, hip: { x: 36, y: 64.5 }, lean: 3, headLean: 8, shoulder: { x: -2, y: 1 }, rightFoot: { x: 24, y: 104 }, rightHeel: 18, leftFoot: { x: 61, y: 104 }, leftHeel: -10, right: { angle: -42, out: 0.9 }, left: { angle: 108, out: 0.9 }, wrist: -24 },
      { at: 0.41, hip: { x: 41, y: 65.2 }, lean: 7, headLean: 9, shoulder: { x: -1, y: -1.5 }, rightFoot: { x: 24, y: 102 }, rightHeel: 32, right: { angle: -118, out: 0.985 }, left: { angle: 72, out: 0.8 }, wrist: -38, roll: -35 },
      { at: 0.48, turns: -1, roll: 15 },
      { at: 0.59, hip: { x: 51, y: 65 }, lean: 26, headLean: 18, shoulder: { x: 3, y: 0 }, rightFoot: { x: 36, y: 97 }, rightHeel: 44, right: { angle: -306, out: 0.92 }, left: { angle: -24, out: 0.72 }, wrist: 42, roll: 65 },
      { at: 0.71, hip: { x: 53, y: 64 }, lean: 28, headLean: 22, shoulder: { x: 3, y: 0 }, rightFoot: { x: 48, y: 102 }, rightHeel: 22, right: { angle: -348, out: 0.9 }, left: { angle: -40, out: 0.74 }, wrist: 26, roll: 30 },
      { at: 1, turns: -1 },
    ],
  },
}

const KEYS = ['hipX', 'hipY', 'lean', 'headLean', 'shoulderX', 'shoulderY', 'rightX', 'rightY', 'leftX', 'leftY', 'rightHeel', 'leftHeel', 'rightAngle', 'rightOut', 'leftAngle', 'leftOut', 'batX', 'batY', 'batAngle', 'across', 'side', 'twist', 'wrist', 'roll'] as const
type Values = Record<(typeof KEYS)[number], number>

function valuesOf(rest: Pose, f: Frame): Values {
  const j = jointsOf(rest)
  const swing = ({ root, end }: { root: Point; end: Point }): Swing => ({
    angle: (Math.atan2(end.x - root.x, end.y - root.y) * 180) / Math.PI, out: Math.hypot(end.x - root.x, end.y - root.y) / ARM,
  })
  const p = { ...rest, ...f }
  const still = swing(j.right.arm)
  const right = f.right ?? { angle: still.angle + 360 * (f.turns ?? 0), out: still.out }
  const left = f.left ?? swing(j.left.arm)
  return {
    hipX: p.hip.x, hipY: p.hip.y, lean: p.lean, headLean: p.headLean, shoulderX: p.shoulder.x, shoulderY: p.shoulder.y,
    rightX: p.rightFoot.x, rightY: p.rightFoot.y, leftX: p.leftFoot.x, leftY: p.leftFoot.y, rightHeel: p.rightHeel ?? 0, leftHeel: p.leftHeel ?? 0,
    rightAngle: right.angle, rightOut: right.out, leftAngle: left.angle, leftOut: left.out,
    batX: p.bat?.top.x ?? 0, batY: p.bat?.top.y ?? 0, batAngle: p.bat?.angle ?? 0,
    across: p.across ?? 0, side: p.side ?? 0, twist: p.twist ?? 0, wrist: p.wrist ?? 0, roll: p.roll ?? 0,
  }
}

export interface Track { at: number[]; values: Values[]; speeds: Values[] }

/**
 * A smooth curve through the frames that never overshoots one (monotone cubic):
 * limbs flow through the moments of an action, and a planted foot stays planted.
 */
export function trackOf(rest: Pose, frames: Frame[]): Track {
  const at = frames.map((f) => f.at)
  const values = frames.map((f) => valuesOf(rest, f))
  const speeds = values.map((_, i) => {
    const out = {} as Values
    for (const k of KEYS) {
      if (i === 0 || i === values.length - 1) { out[k] = 0; continue }
      const h0 = at[i] - at[i - 1]
      const h1 = at[i + 1] - at[i]
      const d0 = (values[i][k] - values[i - 1][k]) / h0
      const d1 = (values[i + 1][k] - values[i][k]) / h1
      out[k] = d0 * d1 <= 0 ? 0 : (3 * (h0 + h1)) / ((2 * h1 + h0) / d0 + (h1 + 2 * h0) / d1)
    }
    return out
  })
  return { at, values, speeds }
}

const TRACKS = Object.fromEntries((Object.keys(ACTIONS) as PoseName[]).map((n) => [n, trackOf(POSES[n], ACTIONS[n].frames)])) as Record<PoseName, Track>

/** The player at a moment of their action. */
export const poseAt = (name: PoseName, t: number): Pose => sample(POSES[name], TRACKS[name], t)

/** Somewhere along a track; before it starts and after it ends, the first and last moments. */
export function sample(rest: Pose, { at, values, speeds }: Track, t: number): Pose {
  const time = Math.max(at[0], Math.min(at[at.length - 1], t))
  let i = 0
  while (i < at.length - 2 && time > at[i + 1]) i++
  const h = at[i + 1] - at[i]
  const s = (time - at[i]) / h
  const v = {} as Values
  for (const k of KEYS) {
    v[k] = values[i][k] * (1 + 2 * s) * (1 - s) ** 2 + speeds[i][k] * h * s * (1 - s) ** 2
      + values[i + 1][k] * s * s * (3 - 2 * s) + speeds[i + 1][k] * h * s * s * (s - 1)
  }
  return poseFrom(rest, v)
}

/** Part of the way, 0 to 1, from one pose to another, dressed as the second. For anyone without a bat. */
export function mixPoses(a: Pose, b: Pose, p: number): Pose {
  if (p <= 0) return a
  if (p >= 1) return b
  const [from, to] = [valuesOf(a, { at: 0 }), valuesOf(b, { at: 0 })]
  const v = {} as Values
  for (const k of KEYS) {
    let by = to[k] - from[k]
    // Arms go the short way round.
    if (k === 'rightAngle' || k === 'leftAngle') by -= 360 * Math.round(by / 360)
    v[k] = from[k] + by * p
  }
  return poseFrom(b, v)
}

function poseFrom(rest: Pose, v: Values): Pose {
  return {
    ...rest,
    hip: { x: v.hipX, y: v.hipY }, lean: v.lean, headLean: v.headLean, shoulder: { x: v.shoulderX, y: v.shoulderY },
    rightFoot: { x: v.rightX, y: v.rightY }, leftFoot: { x: v.leftX, y: v.leftY }, rightHeel: v.rightHeel, leftHeel: v.leftHeel,
    ...(rest.bat
      ? { bat: { top: { x: v.batX, y: v.batY }, angle: v.batAngle }, across: v.across, side: v.side, twist: v.twist, roll: v.roll }
      : {
        rightArm: { bend: rest.rightArm.bend, swing: { angle: v.rightAngle, out: v.rightOut } },
        leftArm: { bend: rest.leftArm.bend, swing: { angle: v.leftAngle, out: v.leftOut } },
        wrist: v.wrist, roll: v.roll,
      }),
  }
}

/** How far down the bat the ball is met: the middle of the blade. */
const MIDDLE = 35
/** The share of an action the ball takes to come in, and to leave. */
const COMES = 0.13
const GOES = 0.09
const mix = (a: Point, b: Point, s: number): Point => ({ x: a.x + (b.x - a.x) * s, y: a.y + (b.y - a.y) * s })

/** From the wrist to the grip, and on to the ball. */
const WRIST = 3.2
const HELD = 3.4
/** The ball in a bowler's hand, which goes with the wrist. */
function inHand(pose: Pose): Point {
  const { mid, end } = jointsOf(pose).right.arm
  const d = Math.hypot(end.x - mid.x, end.y - mid.y)
  const [x, y, a] = [(end.x - mid.x) / d, (end.y - mid.y) / d, ((pose.wrist ?? 0) * Math.PI) / 180]
  const on = WRIST + HELD
  return {
    x: end.x - x * WRIST + (x * Math.cos(a) - y * Math.sin(a)) * on,
    y: end.y - y * WRIST + (x * Math.sin(a) + y * Math.cos(a)) * on,
  }
}

/** Where the ball is during an action, and how solid; nothing while it is out of the picture. */
export function actionBall(name: PoseName, t: number): { at: Point; opacity: number } | undefined {
  const { key } = ACTIONS[name]
  const since = t - key
  if (name === 'pace' || name === 'spin') {
    if (since > 0 && since <= GOES) return { at: mix(jointsOf(poseAt(name, key)).ball!, { x: 122, y: name === 'pace' ? 34 : 22 }, since / GOES), opacity: 1 }
    // A new ball for the still pose.
    const opacity = since <= 0 ? 1 : Math.max(0, (t - 0.88) / 0.12)
    return opacity > 0 ? { at: inHand(poseAt(name, t)), opacity } : undefined
  }

  const met = (at: number): Point => {
    const j = jointsOf(poseAt(name, at))
    return j.bat ? along(j.bat.top, POSE_ANGLE(name, at), MIDDLE) : mix(j.right.arm.end, along(j.left.arm.end, 90, 3), 0.6)
  }
  if (since < -COMES) return undefined
  if (since <= 0) {
    // Pitches in front of them, then comes up.
    const to = met(key)
    const bounce = { x: Math.min(98, to.x + 20), y: 108 }
    const s = (since + COMES) / COMES
    return { at: s < 0.6 ? mix({ x: 118, y: 62 }, bounce, s / 0.6) : mix(bounce, to, (s - 0.6) / 0.4), opacity: 1 }
  }
  if (name === 'keeper') {
    const opacity = Math.min(1, (1 - t) / 0.12)
    return opacity > 0 ? { at: met(t), opacity } : undefined
  }
  return since <= GOES ? { at: mix(met(key), name === 'bat' ? { x: 124, y: 98 } : { x: 116, y: -8 }, since / GOES), opacity: 1 } : undefined
}

const POSE_ANGLE = (name: PoseName, t: number) => poseAt(name, t).bat?.angle ?? 0
