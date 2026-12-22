import { BONES, GROUND, METRES, jointsOf, type Limb, type Pose } from './figurePose'
import { armsOf, type Bone, type V } from './matchMotion'

/**
 * Turns a pose into the bones the smooth body in lib/bodyShape hangs on. In
 * metres from the figure's middle on the ground: forward, up, to its right.
 */

export type Vec = [number, number, number]
/** Where a bone is and how it is turned. At rest x is the body's front, y up, z its right. */
export interface Frame3 { o: Vec; x: Vec; y: Vec; z: Vec }

/** Add BONE.left for the left arm and leg; the left shoulder is the one after the right. */
export const BONE = {
  pelvis: 0, chest: 1, head: 2,
  upperArm: 3, foreArm: 4, wrist: 5, hand: 6, fingers: 7, tips: 8, thigh: 9, shin: 10, foot: 11,
  left: 9, shoulder: 21,
} as const
export const BONE_COUNT = 23

// ---- Vectors ----
export const add = (a: Vec, b: Vec, k = 1): Vec => [a[0] + b[0] * k, a[1] + b[1] * k, a[2] + b[2] * k]
export const sub = (a: Vec, b: Vec) => add(a, b, -1)
export const dot = (a: Vec, b: Vec) => a[0] * b[0] + a[1] * b[1] + a[2] * b[2]
export const cross = (a: Vec, b: Vec): Vec => [a[1] * b[2] - a[2] * b[1], a[2] * b[0] - a[0] * b[2], a[0] * b[1] - a[1] * b[0]]
export const size = (a: Vec) => Math.hypot(a[0], a[1], a[2])
export const unit = (a: Vec): Vec => { const l = size(a) || 1; return [a[0] / l, a[1] / l, a[2] / l] }
/** The part of a at right angles to u. */
export const square = (a: Vec, u: Vec) => add(a, u, -dot(a, u))
const mix = (a: Vec, b: Vec, k: number) => add(a, sub(b, a), k)
/** A frame whose y is exactly this way and whose x is as near front as it can be. */
export const frame = (o: Vec, y: Vec, front: Vec): Frame3 => { const x = unit(square(front, y)); return { o, x, y, z: cross(x, y) } }
/** Leans a frame about its own z, from -y towards x. */
const bent = (f: Frame3, angle: number): Frame3 => {
  const [c, s] = [Math.cos(angle), Math.sin(angle)]
  return { ...f, x: add([f.x[0] * c, f.x[1] * c, f.x[2] * c], f.y, s), y: add([f.y[0] * c, f.y[1] * c, f.y[2] * c], f.x, -s) }
}
/** Turns v about the unit axis k. */
const about = (v: Vec, k: Vec, angle: number): Vec => {
  const [c, s] = [Math.cos(angle), Math.sin(angle)]
  return add(add([v[0] * c, v[1] * c, v[2] * c], cross(k, v), s), k, dot(k, v) * (1 - c))
}
const point = (f: Frame3, p: Vec): Vec => [0, 1, 2].map((i) => f.o[i] + f.x[i] * p[0] + f.y[i] * p[1] + f.z[i] * p[2]) as Vec

// ---- The body at rest: upright, arms held out from its sides ----
const UPPER = BONES.upperArm * METRES
const FORE = BONES.foreArm * METRES
const HIP_AT = (5 + BONES.shin + BONES.thigh) * METRES
export const SIZES = {
  upper: UPPER, fore: FORE, hip: HIP_AT, neck: HIP_AT + BONES.torso * METRES, head: HIP_AT + (BONES.torso + 10.5) * METRES,
  knee: (5 + BONES.shin) * METRES, ankle: 5 * METRES, shoulder: 0.165, hips: 0.1,
  /** From the grip: how far the knuckles are, and behind it, and then the middle of the fingers. */
  knuckles: 0.026, palm: 0.027, finger: 0.038,
}
/** How far back from its grip a hand bends, in metres. */
export const WRIST = 0.06
/** How far on from the grip a ball is held. */
const BALL = 3.4 * METRES
/** How far out the arms are held, in radians, so sleeves and sides are apart. */
export const HELD_OUT = 0.75

const UP: Vec = [0, 1, 0]
const ON: Vec = [1, 0, 0]

function handFrames(hand: Frame3, side: 1 | -1, curl: number): [Frame3, Frame3] {
  // Fingers close towards the palm, which faces in: about x, not z.
  const close = (f: Frame3, a: number): Frame3 => {
    const [c, s] = [Math.cos(a), Math.sin(a) * side]
    return { ...f, y: add([f.y[0] * c, f.y[1] * c, f.y[2] * c], f.z, s), z: add([f.z[0] * c, f.z[1] * c, f.z[2] * c], f.y, -s) }
  }
  const fingers = close({ ...hand, o: point(hand, [0, -SIZES.knuckles, SIZES.palm * side]) }, curl)
  const tips = close({ ...fingers, o: point(fingers, [0, -SIZES.finger, 0]) }, curl * 0.92)
  return [fingers, tips]
}

export const REST: Frame3[] = (() => {
  const flat = (o: Vec): Frame3 => ({ o, x: ON, y: UP, z: [0, 0, 1] })
  const out: Frame3[] = []
  out[BONE.pelvis] = flat([0, SIZES.hip, 0])
  out[BONE.chest] = flat([0, SIZES.neck, 0])
  out[BONE.head] = flat([0, SIZES.head, 0])
  for (const [side, add_] of [[1, 0], [-1, BONE.left]] as const) {
    const root: Vec = [0, SIZES.neck, side * SIZES.shoulder]
    const y: Vec = [0, Math.cos(HELD_OUT), -side * Math.sin(HELD_OUT)]
    const arm = frame(root, y, ON)
    out[BONE.upperArm + add_] = arm
    out[BONE.shoulder + (side === 1 ? 0 : 1)] = arm
    out[BONE.foreArm + add_] = out[BONE.wrist + add_] = { ...arm, o: point(arm, [0, -UPPER, 0]) }
    const hand = out[BONE.hand + add_] = { ...arm, o: point(arm, [0, -UPPER - FORE, 0]) }
    const [fingers, tips] = handFrames(hand, side, 0)
    out[BONE.fingers + add_] = fingers
    out[BONE.tips + add_] = tips
    out[BONE.thigh + add_] = flat([0, SIZES.hip, side * SIZES.hips])
    out[BONE.shin + add_] = flat([0, SIZES.knee, side * SIZES.hips])
    out[BONE.foot + add_] = flat([0, SIZES.ankle, side * SIZES.hips])
  }
  return out
})()

/** Which way a limb's front faces, bent or straight: turned with it from hanging down. across is the body's right. */
export const frontOf = (along: Vec, across: Vec, ahead: Vec): Vec => unit(square(add(cross(across, along), ahead, 0.25), along))

/** Two bones of their true length from root to end, an arm's unless told, bending where the joint was drawn. */
export function solve(root: Vec, elbow: Vec, end: Vec, upper = UPPER, fore = FORE): [Vec, Vec] {
  const way = sub(end, root)
  const d = Math.min(Math.max(size(way), 0.02), (upper + fore) * 0.9995)
  const u = unit(way)
  const a = (d * d + upper * upper - fore * fore) / (2 * d)
  const h = Math.sqrt(Math.max(0, upper * upper - a * a))
  const out = unit(square(sub(elbow, root), u))
  return [add(add(root, u, a), out, h), add(root, u, d)]
}

export function bonesFor(pose: Pose, left: boolean): Frame3[] {
  const j = jointsOf(pose)
  const at = (p: { x: number; y: number }, aside = 0): Vec => [(p.x - 50) * METRES, (GROUND - p.y) * METRES, aside]
  const of = (v: V): Vec => [v.f, v.u, v.s]
  const top = pose.sideOn && pose.bat ? armsOf(pose, left) : null
  const RIGHT: Vec = [0, 0, 1]
  const out: Frame3[] = []

  // The trunk: hips half as bent as the back.
  const hip = at(j.hip)
  const neck = top ? of(top.neck) : at(j.neck)
  const spine = unit(sub(neck, hip))
  const chest = frame(neck, spine, top ? of(top.deep) : ON)
  out[BONE.chest] = chest
  // A batter's hips are side-on however far the chest has opened.
  const hipsFace: Vec = top ? [0, 0, left ? -1 : 1] : ON
  out[BONE.pelvis] = frame(hip, unit(mix(UP, spine, 0.5)), top ? mix(hipsFace, chest.x, 0.35) : hipsFace)
  // The eyes stay nearly level, and look the way they are going.
  out[BONE.head] = bent({ o: at(j.head, top ? top.neck.s : 0), x: ON, y: UP, z: RIGHT }, (-pose.headLean * 0.25 * Math.PI) / 180)

  // Which of a batter's drawn limbs is the right one depends on the hand they bat with.
  const swap = !!top && left
  const bat = top ? unit(sub(of(top.bat.toe), of(top.bat.top))) : j.bat ? unit(sub(at(j.bat.toe), at(j.bat.top))) : null
  const carrying = !!pose.bat && !!pose.rightArm.swing
  const spread = carrying ? 0.17 : pose.gloves === 'keeping' ? 0.08 : pose.bat ? 0.04 : 0.17
  for (const [side, plus] of [[1, 0], [-1, BONE.left]] as const) {
    const drawnRight = (side === 1) !== swap
    let root: Vec, elbow: Vec, end: Vec
    if (top) {
      const b: Bone = drawnRight ? top.back : top.front
      ;[root, elbow, end] = [of(b.root), of(b.mid), of(b.end)]
    } else {
      const l: Limb = side === 1 ? j.right.arm : j.left.arm
      ;[root, elbow, end] = [at(l.root, side * SIZES.shoulder), at(l.mid, side * (spread + 0.05)), at(l.end, side * spread)]
    }
    const [mid, hold] = solve(root, elbow, end)
    const upper = unit(sub(mid, root))
    const fore = unit(sub(hold, mid))
    // Straight, an arm's front is where swinging would take it; bent, it is the side the forearm is on.
    const loose = frontOf(upper, chest.z, chest.x)
    const flex = square(fore, upper)
    const front = unit(add(flex, loose, 0.12 * Math.max(0, 1 - size(flex) * 3)))
    out[BONE.upperArm + plus] = frame(root, [-upper[0], -upper[1], -upper[2]], front)
    // The shoulder goes halfway from where the arm hangs at rest to where it is.
    const still = REST[BONE.upperArm + plus]
    const inChest = (v: Vec) => add(add(add([0, 0, 0], chest.x, v[0]), chest.y, v[1]), chest.z, v[2])
    const [from, to] = [inChest(still.y), out[BONE.upperArm + plus].y]
    const axis = cross(from, to)
    const swing = Math.atan2(size(axis), dot(from, to)) / 2
    const half = (v: Vec) => about(inChest(v), unit(axis), swing)
    out[BONE.shoulder + (side === 1 ? 0 : 1)] = { o: root, x: half(still.x), y: half(still.y), z: half(still.z) }
    const foreFront = unit(square(add([-upper[0] * size(flex), -upper[1] * size(flex), -upper[2] * size(flex)], front, Math.max(0.05, dot(fore, upper))), fore))
    const forearm = out[BONE.foreArm + plus] = frame(mid, [-fore[0], -fore[1], -fore[2]], foreFront)

    // Round a bat the first finger is nearest the blade. The forearm turns with the hand.
    const grips = !!bat && (!carrying || side === 1)
    let hand: Frame3 = { ...forearm, o: hold }
    if (grips) {
      const along = unit(square(bat, fore))
      // The hands go over with the bat, some of the way.
      const lies = about(unit(square(fore, bat)), bat, ((pose.roll ?? 0) * (left ? 0.5 : -0.5) * Math.PI) / 180)
      hand = frame(hold, [-lies[0], -lies[1], -lies[2]], bat)
      out[BONE.wrist + plus] = frame(mid, forearm.y, along)
    } else if (side === 1 && (pose.wrist || pose.roll)) {
      // The forearm turns with the palm, and the hand bends at the wrist.
      const turn = (f: Frame3, share: number): Frame3 => {
        const a = ((pose.roll ?? 0) * share * Math.PI) / 180
        return { ...f, x: about(f.x, f.y, a), z: about(f.z, f.y, a) }
      }
      const flexed = bent({ ...forearm, o: add(hold, forearm.y, WRIST) }, (-(pose.wrist ?? 0) * Math.PI) / 180)
      hand = turn({ ...flexed, o: point(flexed, [0, -WRIST, 0]) }, 1)
      out[BONE.wrist + plus] = turn(forearm, 0.8)
    } else out[BONE.wrist + plus] = { ...forearm }
    out[BONE.hand + plus] = hand
    const curl = grips ? 1.42 : pose.ball && side === 1 ? 0.5 : pose.gloves === 'keeping' ? 0.25 : 0.45
    const [fingers, tips] = handFrames(hand, side, curl)
    out[BONE.fingers + plus] = fingers
    out[BONE.tips + plus] = tips

    const leg = (drawnRight ? j.right : j.left).leg
    const heel = (drawnRight ? pose.rightHeel : pose.leftHeel) ?? 0
    const aside = top ? 0 : side * SIZES.hips
    const [h, k, a] = [at(leg.root, aside), at(leg.mid, aside), at(leg.end, aside)]
    // Side-on, the back foot is square to the pitch and the front one opens towards the bowler.
    const toes: Vec = top ? unit(add(hipsFace, ON, drawnRight ? 0.35 : 0.9)) : ON
    const across: Vec = cross(toes, UP)
    const [t, s] = [unit(sub(k, h)), unit(sub(a, k))]
    out[BONE.thigh + plus] = frame(h, [-t[0], -t[1], -t[2]], frontOf(t, across, toes))
    out[BONE.shin + plus] = frame(k, [-s[0], -s[1], -s[2]], frontOf(s, across, toes))
    out[BONE.foot + plus] = bent({ o: a, x: toes, y: UP, z: across }, (-heel * Math.PI) / 180)
  }
  return out
}

/** How far a bent wrist has moved what the right hand holds, this far on from the grip. */
export function handShift(frames: Frame3[], beyond = BALL): Vec {
  const [arm, hand] = [frames[BONE.foreArm], frames[BONE.hand]]
  return sub(point(hand, [0, -beyond, 0]), point(arm, [0, -FORE - beyond, 0]))
}
