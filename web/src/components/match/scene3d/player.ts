import { Vector3 } from 'three'
import { AHEAD, alive, gazeAt, headFor, turnHead, type Gaze, type Life } from '../../../lib/bodyLife'
import { BONE, bonesFor, type Vec } from '../../../lib/bodyPose'
import type { Detail } from '../../../lib/bodyShape'
import { jointsOf, type Point, type Pose } from '../../../lib/figurePose'
import { armsOf, type V } from '../../../lib/matchMotion'
import { shade, type Kit } from '../../../lib/kits'
import type { Look } from '../../../lib/looks'
import { worldPoint, type P3 } from '../../../lib/pitch3d'
import type { Batch, Shape } from './batch'
import type { People } from './people'

const WHITE = '#f3f5f8'
const WOOD = '#dfb877'
const STEEL = '#aeb8c4'
const SUNHAT = '#efe9da'

export interface Player {
  pose: Pose
  at: P3
  /** Which way they face, in radians: see worldPoint. */
  turn: number
  scale: number
  kit: Kit
  look: Look
  /** Bats left-handed, so stands the other way round. */
  left?: boolean
  /** 0 as they are, 1 black: for a batter who is out, and a field you can't see yet. */
  dim?: number
  /** How big they are on screen: a face and fingers only close up. */
  detail: Detail
  /** What they look at: somewhere on the field, or a way to look. As the pose does, if nothing. */
  sees?: P3 | Gaze
  /** Where the head has got to on its way to look there; at once, if this isn't given. */
  head?: (to: Gaze) => Gaze
  /** Breathing, blinking and shifting their weight, and how much of it, 0 to 1. */
  waiting?: { life: Life; amount: number }
}

/** Puts a person in a pose from lib/figurePose, in their kit, with what they wear and carry over it. */
export function drawPlayer(batch: Batch, people: People, { pose, at, turn, scale: usual, kit, look, left = false, dim = 0, detail, sees, head: headAt = (to) => to, waiting }: Player) {
  const scale = usual * look.height
  const [c, s] = [Math.cos(turn), Math.sin(turn)]
  const { frames: body, shift } = waiting ? alive(bonesFor(pose, left), waiting.life, waiting.amount) : { frames: bonesFor(pose, left), shift: [0, 0, 0] as Vec }
  let want = AHEAD
  if (sees && 'yaw' in sees) want = sees
  else if (sees) {
    const [x, y, z] = [sees.x - at.x, sees.y - at.y, sees.z - at.z].map((d) => d / scale)
    want = gazeAt(body, [x * c - z * s, y, x * s + z * c])
  }
  const { frames, eyes } = turnHead(body, headAt(headFor(want)), want)
  const helmeted = pose.gear === 'helmet'
  const paint = (c: string) => (dim ? shade(c, -dim) : c)
  people.add(frames, at, turn, scale, {
    skin: paint(look.skin), hair: look.style === 'shaved' ? undefined : paint(look.hair), shirt: paint(kit.shirt), collar: paint(kit.trim), trim: paint(kit.trim),
    trousers: paint(kit.trousers), shoes: paint(WHITE),
    gloves: pose.gloves === 'batting' ? paint(WHITE) : undefined, mitts: pose.gloves === 'keeping' ? paint(WHITE) : undefined, pads: pose.pads ? paint(WHITE) : undefined,
    helmet: helmeted ? paint(kit.helmet) : undefined, cap: !helmeted && look.headwear === 'cap' ? paint(kit.helmet) : undefined,
  }, dim ? { ...look, hair: paint(look.hair) } : look, detail, eyes, waiting?.life.blink ?? 0)

  const right = new Vector3(s, 0, c)
  const forward = new Vector3(c, 0, -s)
  const up = new Vector3(0, 1, 0)
  const aim = ([f, u, s]: Vec) => new Vector3().addScaledVector(forward, f).addScaledVector(up, u).addScaledVector(right, s)
  const place = (v: Vec): P3 => { const d = aim(v).multiplyScalar(scale); return { x: at.x + d.x, y: at.y + d.y, z: at.z + d.z } }
  const r = (metres: number) => metres * scale
  /** Things fixed to a bone: placed and sized in metres along its own three axes. */
  const on = (bone: number) => {
    const { o, x, y, z } = frames[bone]
    const spot = ([a, b, c]: Vec) => place([0, 1, 2].map((i) => o[i] + x[i] * a + y[i] * b + z[i] * c) as Vec)
    const [ax, ay, az] = [aim(x), aim(y), aim(z)]
    return {
      spot,
      put: (shape: Shape, where: Vec, [a, b, c]: Vec, color: string) =>
        batch.shape(shape, spot(where), ax.clone().multiplyScalar(r(a)), ay.clone().multiplyScalar(r(b)), az.clone().multiplyScalar(r(c)), paint(color)),
    }
  }

  const head = on(BONE.head)
  if (helmeted) {
    // The grille.
    for (const y of [-0.03, -0.058, -0.086]) head.put('box', [0.137, y, 0], [0.007, 0.006, 0.15], STEEL)
    for (const z of [-0.075, 0, 0.075]) head.put('box', [0.137, -0.034, z], [0.006, 0.11, 0.006], STEEL)
    for (const z of [-0.082, 0.082]) for (const y of [-0.03, -0.086]) head.put('box', [0.09, y, z], [0.1, 0.006, 0.006], STEEL)
  } else if (look.headwear === 'hat') {
    head.put('dome', [-0.0165, 0.045, 0], [0.114, 0.095, 0.095], SUNHAT)
    head.put('dome', [-0.0165, 0.034, 0], [0.19, 0.022, 0.172], SUNHAT)
  }

  const j = jointsOf(pose)
  if (j.bat) {
    // A batter stands side-on, and swings across the picture as well as along it.
    const top = pose.sideOn ? armsOf(pose, left) : null
    const local = (v: V) => place([v.f + shift[0], v.u + shift[1], v.s + shift[2]])
    // Running, it is in one hand.
    const spread = pose.rightArm.swing ? 0.17 : 0.04
    const held = place(shift)
    const w = (p: Point) => worldPoint(p, spread, held, turn, scale)
    const [handle, toe] = top ? [local(top.bat.top), local(top.bat.toe)] : [w(j.bat.top), w(j.bat.toe)]
    const down = new Vector3(toe.x - handle.x, toe.y - handle.y, toe.z - handle.z)
    const along = (s: number): P3 => ({ x: handle.x + down.x * s, y: handle.y + down.y * s, z: handle.z + down.z * s })
    batch.limb(handle, along(0.34), r(0.017), paint('#262d38'))
    const across = top ? aim([top.bat.width.f, top.bat.width.u, top.bat.width.s]).normalize() : right
    const face = across.clone().multiplyScalar(r(0.108))
    const edge = new Vector3().crossVectors(across, down).normalize().multiplyScalar(r(0.045))
    batch.shape('box', along(0.65), face, down.clone().multiplyScalar(0.7), edge, paint(WOOD))
    batch.shape('box', along(0.46), face.clone().multiplyScalar(1.03), down.clone().multiplyScalar(0.12), edge.clone().multiplyScalar(1.08), paint(kit.trim))
  }
}
