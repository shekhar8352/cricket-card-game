import type { BallEnd } from './ballScene'
import { mixPoses, sample, trackOf } from './figureMotion'
import { POSES, STANDING, TOP_HAND, along, jointsOf, type Pose } from './figurePose'

/** How fielders and running batters move in the match. Distances are in figure units, times in milliseconds at 1x. */

export type Gait = 'run' | 'walk'
/** One step, the share of a cycle each foot is down, and how high it comes through. */
const GAITS = {
  run: { step: 75, down: 0.28, lift: 25, arms: 46, out: 0.74, lean: 15 },
  walk: { step: 36, down: 0.6, lift: 7, arms: 20, out: 0.94, lean: 3 },
}
const HIP = 48

/** Someone who has gone this far. A foot that is down moves back as fast as they go forward, so it stays put. */
export function gait(distance: number, kind: Gait): Pose {
  const { step, down, lift, arms, out, lean } = GAITS[kind]
  const cycle = (((distance / (2 * step)) % 1) + 1) % 1
  const reach = step * down
  const foot = (phase: number) => {
    if (phase < down) return { x: HIP + reach * (1 - (2 * phase) / down), y: 106 }
    const s = (phase - down) / (1 - down)
    return { x: HIP - reach * Math.cos(Math.PI * s), y: 106 - lift * Math.sin(Math.PI * s) }
  }
  const swing = Math.cos(cycle * 2 * Math.PI)
  return {
    ...STANDING.ready,
    hip: { x: HIP, y: 66 - 0.7 * (1 - Math.cos(cycle * 4 * Math.PI)) }, lean, headLean: 8,
    rightFoot: foot(cycle), leftFoot: foot((cycle + 0.5) % 1), rightHeel: 0,
    // Each arm goes with the other leg.
    rightArm: { swing: { angle: 14 - arms * swing, out }, bend: -1 },
    leftArm: { swing: { angle: 14 + arms * swing, out }, bend: -1 },
  }
}

/** A batter running with the bat in one hand. reach, 0 to 1: stretching it out for the crease. */
export function runner(distance: number, reach: number): Pose {
  const g = gait(distance, 'run')
  const pose: Pose = {
    ...STANDING.backingUp, hip: g.hip, lean: g.lean + 16 * reach, headLean: 8 + 10 * reach, rightFoot: g.rightFoot, leftFoot: g.leftFoot, leftArm: g.leftArm,
    rightArm: { swing: { angle: 36 + 26 * reach, out: 0.86 + 0.1 * reach }, bend: -1 },
  }
  const angle = 82 - 22 * reach
  // The bat is wherever that hand is.
  const hand = jointsOf(pose).right.arm.end
  return { ...pose, bat: { top: along(hand, angle + 180, TOP_HAND), angle } }
}

const both = (x: number, y: number): Pick<Pose, 'rightArm' | 'leftArm'> => ({ rightArm: { to: { x, y }, bend: -1 }, leftArm: { to: { x, y }, bend: -1 } })
const READY: Pose = STANDING.ready
/** Down on one bent knee, both hands behind the ball. */
const PICK_UP: Pose = { ...READY, hip: { x: 48, y: 81 }, lean: 70, headLean: 50, rightFoot: { x: 36, y: 104 }, leftFoot: { x: 66, y: 106 }, rightHeel: 20, ...both(82, 101) }
/** Hands together at the chest, waiting for it. */
const CATCH: Pose = { ...READY, hip: { x: 49, y: 67 }, lean: 14, headLean: 4, rightFoot: { x: 40, y: 106 }, leftFoot: { x: 60, y: 106 }, rightHeel: 0, ...both(82, 49) }
/** Both arms up. */
export const CHEER: Pose = {
  ...READY, hip: { x: 49, y: 63 }, lean: -3, headLean: -4, rightFoot: { x: 42, y: 106 }, leftFoot: { x: 57, y: 106 }, rightHeel: 0,
  rightArm: { swing: { angle: 172, out: 0.97 }, bend: -1 }, leftArm: { swing: { angle: 160, out: 0.94 }, bend: -1 },
}
/** Hands on the head. */
const DESPAIR: Pose = {
  ...READY, hip: { x: 49, y: 65 }, lean: 8, headLean: 20, rightFoot: { x: 42, y: 106 }, leftFoot: { x: 57, y: 106 }, rightHeel: 0,
  rightArm: { to: { x: 60, y: 20 }, bend: 1 }, leftArm: { to: { x: 58, y: 19 }, bend: 1 },
}

const smooth = (p: number) => { const c = Math.min(1, Math.max(0, p)); return c * c * (3 - 2 * c) }

/** From picking it up to letting it go. */
export const THROW_MS = 120
const THROW = trackOf(PICK_UP, [
  { at: -THROW_MS },
  { at: -52, hip: { x: 46, y: 71 }, lean: 16, headLean: 14, right: { angle: -72, out: 0.84 }, left: { angle: 96, out: 0.92 }, wrist: -40, roll: 50 },
  { at: 0, hip: { x: 50, y: 68 }, lean: 16, headLean: 12, right: { angle: -188, out: 0.98 }, left: { angle: 40, out: 0.8 }, roll: 80 },
  { at: 150, hip: { x: 54, y: 68 }, lean: 34, headLean: 18, right: { angle: -310, out: 0.94 }, left: { angle: -30, out: 0.8 }, wrist: 50, roll: 70 },
  { at: 400, hip: { x: 51, y: 66 }, lean: 18, headLean: 10, right: { angle: -330, out: 0.9 }, left: { angle: 20, out: 0.88 } },
])
/** Milliseconds from letting go. */
export const throwPose = (ms: number): Pose => sample(PICK_UP, THROW, ms)

/** How long before the ball they get ready for it. */
export const SET_MS = 160
/**
 * The fielder the ball goes to, ms after it reaches them. settled is how long
 * the result has counted, or null: until then a catch and a drop are the same.
 */
export function chaserPose(end: BallEnd, ms: number, settled: number | null): Pose {
  const coming = smooth((ms + SET_MS) / SET_MS)
  if (end === 'run_out') return ms <= 0 ? mixPoses(READY, PICK_UP, coming) : throwPose(ms - THROW_MS)
  if (end === 'caught' || end === 'dropped') {
    const set = mixPoses(READY, CATCH, coming)
    if (settled === null) return set
    return mixPoses(set, end === 'caught' ? CHEER : DESPAIR, smooth((settled - (end === 'caught' ? 120 : 260)) / 320))
  }
  // The ball beat them to the rope.
  if (end === 'rope' || end === 'over_rope') return READY
  const down = mixPoses(READY, PICK_UP, coming)
  return settled === null ? down : mixPoses(down, READY, smooth((settled - 80) / 320))
}

/** Raises a cheer over whatever they were doing. */
export const cheering = (from: Pose, ms: number): Pose => mixPoses(from, { ...CHEER, gear: from.gear, gloves: from.gloves, pads: from.pads }, smooth(ms / 300))

/** The keeper, up from the crouch once the ball has gone elsewhere. */
export const KEEPER_UP: Pose = {
  ...POSES.keeper, hip: { x: 46, y: 66 }, lean: 18, headLean: 10, rightFoot: { x: 40, y: 106 }, leftFoot: { x: 56, y: 106 }, rightHeel: 0,
  rightArm: { swing: { angle: 36, out: 0.84 }, bend: -1 }, leftArm: { swing: { angle: 44, out: 0.84 }, bend: -1 },
}
