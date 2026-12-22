import type { PlayerCard } from '../types/engine'

/**
 * The cricketer's skeleton, on a 100x120 grid, facing right. A pose says where
 * the hips, hands and feet are; jointsOf works out the elbows and knees, so
 * bones keep their length in every pose and hands are really on the bat.
 */

export interface Point { x: number; y: number }

/** Proportions of a person about 97 units tall. The forearm runs to the grip, the shin to the ankle. */
export const BONES = { torso: 28, upperArm: 16, foreArm: 16, thigh: 24, shin: 23 } as const
export const BAT_LENGTH = 46
/** A figure is 97 units tall and a person 1.8 metres; it stands on GROUND. */
export const METRES = 1.8 / 97
export const GROUND = 111
/** Shoulder to grip, straight. */
export const ARM = BONES.upperArm + BONES.foreArm
const NECK_TO_HEAD = 10.5
/** How far down the bat each hand holds it. */
export const TOP_HAND = 3.5
export const BOTTOM_HAND = 10

interface Reach {
  to: Point
  /** Which way the joint goes: 1 is in front of a limb hanging down, and above one held out in front. */
  bend: 1 | -1
}

/** Where a hand is: at a point, or swung about the shoulder (0 is down, 90 forward; out is 1 with the arm straight). Neither: on the bat. */
interface Arm { to?: Point; swing?: { angle: number; out: number }; bend: 1 | -1 }

export interface Pose {
  hip: Point
  /** Degrees the back leans forward. */
  lean: number
  /** Degrees the head is forward of upright. */
  headLean: number
  /** From the neck to the right shoulder; the left one is opposite. Wide when chest-on to you, narrow in profile. */
  shoulder: Point
  /** From the hip to the right leg; the left one is opposite. */
  hipWidth: number
  rightArm: Arm
  leftArm: Arm
  rightFoot: Point
  leftFoot: Point
  /** Degrees each heel is off the ground. */
  rightHeel?: number
  leftHeel?: number
  /** Feet pointing at you, so they look short. */
  sideOn?: boolean
  gear: 'helmet' | 'cap'
  /** The end of the handle, and the way the bat points: 0 is down, 90 is forward. */
  bat?: { top: Point; angle: number }
  /** In the match only, where a shot can go across the pitch: degrees the bat points out of the picture, the way the chest faces. */
  across?: number
  /** How far in front of the chest the end of the handle is, in metres. */
  side?: number
  /** Degrees the chest has turned to face the bowler. */
  twist?: number
  /** In the match only. Degrees the right hand is bent on past the forearm, the way a bowling arm swings; laid back is below 0. */
  wrist?: number
  /** In the match only. Degrees the wrists have rolled: the palm of a hand that lets go of the ball towards where it goes, or the face of a bat to the leg side. */
  roll?: number
  gloves?: 'batting' | 'keeping'
  pads?: boolean
  ball?: boolean
}

export interface Limb { root: Point; mid: Point; end: Point }
export interface Joints {
  hip: Point
  neck: Point
  head: Point
  right: { arm: Limb; leg: Limb }
  left: { arm: Limb; leg: Limb }
  bat?: { top: Point; toe: Point }
  ball?: Point
}

const rad = (deg: number) => (deg * Math.PI) / 180
/** From p, length away: 0 is down, 90 forward, 180 up. */
export const along = (p: Point, deg: number, length: number): Point => ({ x: p.x + length * Math.sin(rad(deg)), y: p.y + length * Math.cos(rad(deg)) })

/** Two bones from root towards a point. Out of reach, the limb is straight and points at it. */
function reach(root: Point, { to, bend }: Reach, upper: number, lower: number): Limb {
  const dx = to.x - root.x
  const dy = to.y - root.y
  const d = Math.hypot(dx, dy) || 1
  const u = { x: dx / d, y: dy / d }
  const r = Math.min(Math.max(d, Math.abs(upper - lower) + 0.1), (upper + lower) * 0.998)
  const a = (r * r + upper * upper - lower * lower) / (2 * r)
  const h = Math.sqrt(Math.max(0, upper * upper - a * a)) * bend
  return {
    root,
    mid: { x: root.x + u.x * a + u.y * h, y: root.y + u.y * a - u.x * h },
    end: { x: root.x + u.x * r, y: root.y + u.y * r },
  }
}

export function jointsOf(p: Pose): Joints {
  const { hip } = p
  const neck = along(hip, 180 - p.lean, BONES.torso)
  const bat = p.bat && { top: p.bat.top, toe: along(p.bat.top, p.bat.angle, BAT_LENGTH) }
  const arm = (side: 1 | -1, a: Arm, onBat: number) => {
    const root = { x: neck.x + side * p.shoulder.x, y: neck.y + side * p.shoulder.y }
    const to = a.swing ? along(root, a.swing.angle, a.swing.out * ARM) : a.to ?? (p.bat ? along(p.bat.top, p.bat.angle, onBat) : root)
    return reach(root, { to, bend: a.bend }, BONES.upperArm, BONES.foreArm)
  }
  const leg = (side: 1 | -1, to: Point) => reach({ x: hip.x + side * p.hipWidth, y: hip.y }, { to, bend: 1 }, BONES.thigh, BONES.shin)
  const right = { arm: arm(1, p.rightArm, BOTTOM_HAND), leg: leg(1, p.rightFoot) }
  const left = { arm: arm(-1, p.leftArm, TOP_HAND), leg: leg(-1, p.leftFoot) }
  const { root, end } = right.arm
  const armLength = Math.hypot(end.x - root.x, end.y - root.y)
  return {
    hip, neck, head: along(neck, 180 - p.headLean, NECK_TO_HEAD), right, left, bat,
    // Just past the fingers, in line with the arm.
    ball: p.ball ? { x: end.x + ((end.x - root.x) / armLength) * 3.4, y: end.y + ((end.y - root.y) / armLength) * 3.4 } : undefined,
  }
}

/** A right-hander stands chest-on to you, left shoulder towards the bowler. A bowler or keeper is in profile. */
export const POSES = {
  /** Waiting for the ball: knees flexed, eyes level, bat tapping behind the back foot. */
  bat: {
    hip: { x: 45, y: 65 }, lean: 15, headLean: 24, shoulder: { x: -7, y: 1.5 }, hipWidth: -3.4,
    rightArm: { bend: -1 }, leftArm: { bend: 1 },
    rightFoot: { x: 35, y: 106 }, leftFoot: { x: 61, y: 106 }, sideOn: true,
    gear: 'helmet', bat: { top: { x: 60, y: 57 }, angle: -21 }, gloves: 'batting', pads: true,
  },
  /** The drive, held: front knee over the foot, high elbow, bat through the line. */
  allround: {
    hip: { x: 39, y: 68 }, lean: 17, headLean: 24, shoulder: { x: -5.4, y: 0.6 }, hipWidth: -3.2,
    rightArm: { bend: -1 }, leftArm: { bend: 1 },
    rightFoot: { x: 14, y: 101 }, leftFoot: { x: 63, y: 106 }, rightHeel: 42,
    gear: 'helmet', bat: { top: { x: 68.5, y: 54 }, angle: 158 }, gloves: 'batting', pads: true,
  },
  /** Down behind the stumps, gloves together and low. */
  keeper: {
    hip: { x: 37, y: 81 }, lean: 36, headLean: 30, shoulder: { x: -2, y: 1 }, hipWidth: -2,
    rightArm: { to: { x: 74, y: 80 }, bend: -1 }, leftArm: { to: { x: 78, y: 77 }, bend: -1 },
    rightFoot: { x: 38, y: 106 }, leftFoot: { x: 53, y: 106 }, rightHeel: 14,
    gear: 'helmet', gloves: 'keeping', pads: true,
  },
  /** Letting go at full stride: front leg braced, right arm straight and high, left arm pulled in. */
  pace: {
    hip: { x: 46, y: 69 }, lean: 17, headLean: 14, shoulder: { x: 0.5, y: -3 }, hipWidth: -3,
    rightArm: { to: { x: 60, y: 0 }, bend: -1 }, leftArm: { to: { x: 65, y: 63 }, bend: -1 },
    rightFoot: { x: 16, y: 98 }, leftFoot: { x: 75, y: 106 }, rightHeel: 48,
    gear: 'cap', ball: true,
  },
  /** Letting go over a tall front leg, off the back toe, the arm a little rounder. */
  spin: {
    hip: { x: 44, y: 65.6 }, lean: 10, headLean: 10, shoulder: { x: 1, y: -3 }, hipWidth: -3,
    rightArm: { to: { x: 68, y: 0 }, bend: -1 }, leftArm: { to: { x: 64, y: 60 }, bend: -1 },
    rightFoot: { x: 24, y: 101 }, leftFoot: { x: 63, y: 106 }, rightHeel: 38,
    gear: 'cap', ball: true,
  },
} satisfies Record<string, Pose>

export type PoseName = keyof typeof POSES

/** The others on the field, who are on no card: a fielder walking in, and the batter at the bowler's end. */
export const STANDING = {
  ready: {
    hip: { x: 45, y: 67 }, lean: 24, headLean: 10, shoulder: { x: 0, y: 0 }, hipWidth: 0,
    rightArm: { swing: { angle: 34, out: 0.84 }, bend: -1 }, leftArm: { swing: { angle: 42, out: 0.84 }, bend: -1 },
    rightFoot: { x: 40, y: 106 }, leftFoot: { x: 57, y: 106 }, rightHeel: 8, gear: 'cap',
  },
  backingUp: {
    hip: { x: 46, y: 63 }, lean: 12, headLean: 8, shoulder: { x: 0, y: 0 }, hipWidth: 0,
    rightArm: { bend: -1 }, leftArm: { bend: -1 },
    rightFoot: { x: 38, y: 106 }, leftFoot: { x: 56, y: 106 }, rightHeel: 6,
    gear: 'helmet', bat: { top: { x: 61, y: 56 }, angle: 14 }, gloves: 'batting', pads: true,
  },
} satisfies Record<string, Pose>

/** Each role is recognisable from its pose. */
export function poseFor(card: Pick<PlayerCard, 'role' | 'bowlType'>): PoseName {
  if (card.role === 'WK') return 'keeper'
  if (card.role === 'AR') return 'allround'
  if (card.role === 'BOWL') return card.bowlType === 'spin' ? 'spin' : 'pace'
  return 'bat'
}
