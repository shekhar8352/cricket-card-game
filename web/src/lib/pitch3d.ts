import { DELIVERY_MS, type BallScene, type FieldZone } from './ballScene'
import { ROPE, ballTarget, meet, type Point, type Spot } from './fieldShape'
import { ACTIONS, mixPoses, poseAt } from './figureMotion'
import { KEEPER_UP, THROW_MS, throwPose } from './fieldMotion'
import { GROUND, METRES, POSES, jointsOf, type Point as Drawn, type Pose } from './figurePose'
import { RUN_LENGTH, bowlerPose, middleOfBat, strokeFor, STROKES, travelled } from './matchMotion'

/**
 * The ground in three dimensions, in metres: x to the right as the bowler runs
 * in, y up, z back towards the bowler, 0,0,0 in the middle of the pitch. What
 * happens on a ball still comes from ballScene and where it goes from
 * fieldShape; this says where that is in space. No three.js here.
 */
export interface P3 { x: number; y: number; z: number }
export type ViewName = 'close' | 'field'

/** Metres to a unit of the drawn field, whose pitch is centred on 100,92. */
const M = 0.7
export const toWorld = (p: Point): P3 => ({ x: (p.x - 100) * M, y: 0, z: (p.y - 92) * M })
export const ROPE_RADIUS = ROPE * M
/** Half of 22 yards. */
export const STUMPS_Z = 10.06

/**
 * scale: how much bigger than life people, stumps and ball are. From high up a
 * person is five pixels tall, so there they are playing pieces.
 */
export const CAMERAS: Record<ViewName, { from: P3; to: P3; fov: number; scale: number }> = {
  close: { from: { x: 0, y: 7.2, z: 50 }, to: { x: 0, y: 1.25, z: 0 }, fov: 7.4, scale: 1 },
  field: { from: { x: 0, y: 188, z: 122 }, to: { x: 0, y: 0, z: 8.2 }, fov: 35, scale: 4.6 },
}

/** The bowler lets go beside the stumps, over the wicket. */
export const bowlerAt: P3 = { x: -1.15, y: 0, z: 9.3 }
/** Who stands where at the other end, for either hand. */
export const PLACES = (left: boolean) => {
  const side = left ? -1 : 1
  return {
    batter: { x: 0.48 * side, y: 0, z: -9.1 },
    keeper: { x: -0.75 * side, y: 0, z: -14.6 },
    nonStriker: { x: 1.5, y: 0, z: 8.7 },
  }
}

/**
 * A point of a drawn figure, in the world. aside is metres towards the figure's
 * right hand; turn is how far round it faces, in radians: 0 is along +x.
 */
export function worldPoint(p: Drawn, aside: number, at: P3, turn: number, scale: number): P3 {
  const forward = (p.x - 50) * METRES * scale
  const right = aside * scale
  return {
    x: at.x + forward * Math.cos(turn) + right * Math.sin(turn),
    y: at.y + (GROUND - p.y) * METRES * scale,
    z: at.z - forward * Math.sin(turn) + right * Math.cos(turn),
  }
}
/** Facing the batter, and facing the bowler. */
export const DOWN_PITCH = Math.PI / 2
export const UP_PITCH = -Math.PI / 2
/** Half a bowler's shoulders, in metres. */
export const SHOULDER = 0.165

/** Where the ball leaves the hand. */
export function releaseAt(pose: 'pace' | 'spin', scale: number): P3 {
  const { ball } = jointsOf(POSES[pose])
  return worldPoint(ball!, SHOULDER, bowlerAt, DOWN_PITCH, scale)
}

/** The bowler at a moment of the ball, in milliseconds at 1x, and the ball while it is in the hand. */
export function bowlerMove(name: 'pace' | 'spin', ms: number, scale: number): { pose: Pose; at: P3; ball: P3 } {
  const pose = bowlerPose(name, ms)
  // Strides grow with the figure, so the feet don't skate.
  const at = { ...bowlerAt, z: bowlerAt.z + RUN_LENGTH[name] * (1 - travelled(ms)) * scale }
  return { pose, at, ball: worldPoint(jointsOf(pose).ball!, SHOULDER, at, DOWN_PITCH, scale) }
}

/** Which way someone at a faces to look at b. */
export const facing = (a: P3, b: P3) => Math.atan2(a.z - b.z, b.x - a.x)

/** Halfway between someone's hands. */
export function handsAt(pose: Pose, at: P3, turn: number, scale: number): P3 {
  const { right, left } = jointsOf(pose)
  return worldPoint({ x: (right.arm.end.x + left.arm.end.x) / 2, y: (right.arm.end.y + left.arm.end.y) / 2 }, 0, at, turn, scale)
}
/** The right hand, for someone chest-on to where they face. */
export const rightHandAt = (pose: Pose, at: P3, turn: number, scale: number) => worldPoint(jointsOf(pose).right.arm.end, SHOULDER, at, turn, scale)

/** Where the fielder the ball goes to meets it, and faces: the ball, or the stumps they throw at. */
export function fielderAt(scene: BallScene, spots: Record<FieldZone, Spot>, left: boolean, runs: number): { at: P3; turn: number } {
  const target = ballTarget(scene, spots, left, runs)
  const at = toWorld(meet(target, scene))
  return { at, turn: facing(at, scene.end === 'run_out' ? { x: 0, y: 0, z: STUMPS_Z } : toWorld(target)) }
}

const ease = (p: number) => { const c = Math.min(1, Math.max(0, p)); return c * c * (3 - 2 * c) }

/** When a ball that stays on the pitch is over: in the keeper's gloves, if it gets there. */
const TAKEN = DELIVERY_MS + 250
/** Balls the keeper takes. */
const toKeeper = (c: BallScene['contact']) => c === 'gloves' || c === 'leave' || c === 'stumped' || c === 'wide'

/**
 * The keeper at a moment of the ball. up: standing up to the stumps, as for a
 * spinner. stumping: how long a stumping has counted, or null.
 */
export function keeperMove(scene: BallScene | null, left: boolean, up: boolean, clock: number, stumping: number | null, scale: number): { pose: Pose; at: P3; hands: P3 } {
  const place = PLACES(left).keeper
  const at = { ...place, z: up ? -STUMPS_Z - 1.25 * Math.min(scale, 3) : place.z }
  let pose: Pose = POSES.keeper
  if (scene && toKeeper(scene.contact)) {
    const { key, ms } = ACTIONS.keeper
    // Takes it as it arrives, gives with it, and keeps hold.
    pose = poseAt('keeper', Math.min(0.76, key + (clock - TAKEN) / ms))
    if (scene.contact === 'wide') at.x += (left ? -1 : 1) * 2.05 * ease((clock - 360) / (TAKEN - 360))
    if (stumping !== null) {
      // To the stumps with it.
      const reach = ease(stumping / STUMPING_MS)
      at.z += (-STUMPS_Z - 0.55 * scale - at.z) * reach
      at.x += -at.x * reach
    }
  } else if (scene && clock > DELIVERY_MS) pose = mixPoses(POSES.keeper, KEEPER_UP, ease((clock - DELIVERY_MS) / 350))
  return { pose, at, hands: handsAt(pose, at, UP_PITCH, scale) }
}
/** How long the gloves take to get to the stumps. */
export const STUMPING_MS = 260

/** A return catch arrives this long after the run-up began. */
const RETURNED = DELIVERY_MS + 450
/** The bowler, reaching out of the follow-through for a ball hit back. */
export function bowlerCatch(name: 'pace' | 'spin', clock: number, scale: number): { pose: Pose; at: P3; hands: P3 } {
  const { pose: going, at } = bowlerMove(name, clock, scale)
  const done = bowlerPose(name, Infinity)
  const to = { x: done.hip.x + 28, y: 48 }
  const pose = mixPoses(going, { ...done, lean: 16, headLean: 4, ball: false, rightArm: { to, bend: -1 }, leftArm: { to, bend: -1 } }, ease((clock - RETURNED + 220) / 200))
  return { pose, at, hands: handsAt(pose, at, DOWN_PITCH, scale) }
}

const lerp = (a: number, b: number, p: number) => a + (b - a) * p
/** From a to b by p, thrown up by h in the middle. */
const arc = (a: P3, b: P3, h: number, p: number): P3 => ({ x: lerp(a.x, b.x, p), y: lerp(a.y, b.y, p) + 4 * h * p * (1 - p), z: lerp(a.z, b.z, p) })

/** Where the ball is as it reaches the batter. For a right-hander: off is -x. */
function reachAt(scene: BallScene, left: boolean, scale: number): P3 {
  const { contact } = scene
  const at = (x: number, y: number, z: number): P3 => ({ x: left ? -x : x, y: y * scale, z })
  switch (contact) {
    case 'bowled': return at(0.03, 0.42, -STUMPS_Z + 0.15)
    case 'pad': return at(0.3, 0.38, -8.7)
    case 'wide': return at(1.35, 0.85, -9)
    case 'leave': case 'gloves': case 'past': case 'stumped': return at(-0.22, 0.75, -9)
    default: {
      // Wherever the middle of the bat is.
      const m = middleOfBat(strokeFor(scene))
      const { batter } = PLACES(left)
      return { x: batter.x + (left ? 1 : -1) * m.s * scale, y: m.u * scale, z: batter.z + m.f * scale }
    }
  }
}

export const BOUNCE = 0.62

export interface Delivery { scene: BallScene; left: boolean; pose: 'pace' | 'spin'; scale: number }
/** From the hand to the batter, by way of the pitch. p runs from 0 to 1. */
export function deliveryAt({ scene, left, pose, scale }: Delivery, p: number): P3 {
  const hand = releaseAt(pose, scale)
  const to = reachAt(scene, left, scale)
  const pitched: P3 = { x: lerp(hand.x, to.x, 0.72), y: 0.04 * scale, z: (pose === 'spin' ? -4.6 : -3.6) + (STROKES[strokeFor(scene)].short ? 1.6 : 0) }
  // Falling all the way to the bounce, then up off it.
  if (p < BOUNCE) { const s = p / BOUNCE; return arc(hand, pitched, 0.16 * scale, s) }
  return arc(pitched, to, 0.05 * scale, (p - BOUNCE) / (1 - BOUNCE))
}

export interface Flight { scene: BallScene; runs: number; spots: Record<FieldZone, Spot>; left: boolean; scale: number; up?: boolean; bowler?: 'pace' | 'spin' }

/** Along the ground: quick off the bat, slowing, with a few low hops. */
function along(a: P3, b: P3, scale: number, p: number): P3 {
  const s = 1 - (1 - p) ** 2
  const low = 0.05 * scale
  const hop = Math.abs(Math.sin(s * Math.PI * 4)) * (1 - s) ** 2 * 0.35 * scale
  return { x: lerp(a.x, b.x, s), y: Math.max(low, lerp(a.y, low, Math.min(1, s * 6))) + hop, z: lerp(a.z, b.z, s) }
}

/** The share of a run out's flight after which the ball is thrown in. */
const THROWN = 0.62
/** From the batter to wherever it ends. p runs from 0 to 1. */
export function flightAt({ scene, runs, spots, left, scale, up = false, bowler = 'pace' }: Flight, p: number): P3 {
  const from = reachAt(scene, left, scale)
  const side = left ? -1 : 1
  if (!scene.to) {
    switch (scene.contact) {
      case 'bowled': return arc(from, { x: 0.3 * side, y: 0.1 * scale, z: -12.4 }, 0.15 * scale, p)
      case 'return': return arc(from, bowlerCatch(bowler, RETURNED, scale).hands, 0.9 * scale, p)
      case 'block': return along(from, { x: -0.7 * side, y: 0, z: -4.6 }, scale, p)
      case 'pad': return along(from, { x: 0.05 * side, y: 0, z: -7.2 }, scale, p)
      default: return arc(from, keeperMove(scene, left, up, TAKEN, null, scale).hands, 0.06 * scale, p)
    }
  }
  const to = toWorld(ballTarget(scene, spots, left, runs))
  if (scene.end === 'run_out') {
    const stumps: P3 = { x: 0, y: 0.5 * scale, z: STUMPS_Z }
    // Out to the fielder, a moment to pick it up, then in to the stumps.
    if (p < 0.5) return along(from, to, scale, p / 0.5)
    const { at, turn } = fielderAt(scene, spots, left, runs)
    const s = (p - 0.5) / (THROWN - 0.5)
    if (s < 1) {
      // Off the grass and into the throwing hand.
      const hand = rightHandAt(throwPose((s - 1) * THROW_MS), at, turn, scale)
      const by = ease(s * 2.2)
      return { x: lerp(to.x, hand.x, by), y: lerp(0.05 * scale, hand.y, by), z: lerp(to.z, hand.z, by) }
    }
    return arc(rightHandAt(throwPose(0), at, turn, scale), stumps, 1.2 * scale, Math.min(1, (p - THROWN) / 0.35))
  }
  if (!scene.air) return along(from, to, scale, p)
  // Off the bat fast, hangs, drops. A catch and a drop come down to the same hands.
  const s = 1 - (1 - p) ** 1.35
  const hands = scene.end === 'caught' || scene.end === 'dropped'
  return arc(from, { ...to, y: scene.end === 'over_rope' ? 5 : (hands ? 1.15 : 0.05) * scale }, 21, s)
}
