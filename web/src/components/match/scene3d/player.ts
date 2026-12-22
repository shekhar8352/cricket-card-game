import { Vector3 } from 'three'
import { jointsOf, type Limb, type Point, type Pose } from '../../../lib/figurePose'
import { armsOf, type V } from '../../../lib/matchMotion'
import { SKIN, shade, type Kit } from '../../../lib/kits'
import { SHOULDER, worldPoint, type P3 } from '../../../lib/pitch3d'
import type { Batch } from './batch'

const WHITE = '#f3f5f8'
const WOOD = '#dfb877'
const STEEL = '#aeb8c4'

export interface Player {
  pose: Pose
  at: P3
  /** Which way they face, in radians: see worldPoint. */
  turn: number
  scale: number
  kit: Kit
  /** Bats left-handed, so stands the other way round. */
  left?: boolean
  /** 0 as they are, 1 black: for a batter who is out, and a field you can't see yet. */
  dim?: number
}

/** Dresses a skeleton from lib/figurePose in the round. */
export function drawPlayer(batch: Batch, { pose, at, turn, scale, kit, left = false, dim = 0 }: Player) {
  const j = jointsOf(pose)
  const sideOn = !!pose.sideOn
  // A batter stands side-on, and swings across the picture as well as along it.
  const top = pose.sideOn && pose.bat ? armsOf(pose, left) : null
  const w = (p: Point, aside = 0) => worldPoint(p, aside, at, turn, scale)
  const paint = (c: string) => (dim ? shade(c, -dim) : c)
  const r = (metres: number) => metres * scale

  const right = new Vector3(Math.sin(turn), 0, Math.cos(turn))
  const forward = new Vector3(Math.cos(turn), 0, -Math.sin(turn))
  const up = new Vector3(0, 1, 0)
  const aim = (v: V) => new Vector3().addScaledVector(forward, v.f).addScaledVector(up, v.u).addScaledVector(right, v.s)
  const local = (v: V): P3 => { const d = aim(v).multiplyScalar(scale); return { x: at.x + d.x, y: at.y + d.y, z: at.z + d.z } }

  const legs: [Limb, number][] = [[j.right.leg, 1], [j.left.leg, -1]]
  for (const [leg, side] of legs) {
    const aside = sideOn ? 0 : side * 0.1
    const [hip, knee, ankle] = [w(leg.root, aside), w(leg.mid, aside), w(leg.end, aside)]
    batch.ball(hip, r(0.105), paint(kit.trousers))
    batch.limb(hip, knee, r(0.1), paint(kit.trousers))
    batch.ball(knee, r(0.076), paint(kit.trousers))
    batch.limb(knee, ankle, r(0.072), paint(kit.trousers))
    if (pose.pads) {
      // A little ahead of the shin, from above the knee to the shoe.
      const ahead = (p: Point, by: number): Point => ({ x: p.x + by, y: p.y })
      const top = w({ x: leg.mid.x + (leg.mid.x - leg.end.x) * 0.24 + 1.4, y: leg.mid.y + (leg.mid.y - leg.end.y) * 0.24 }, aside)
      batch.limb(w(ahead(leg.end, 1), aside), top, r(0.088), paint('#dde3ea'))
      batch.ball(top, r(0.074), paint(WHITE))
      batch.limb(w(ahead(leg.end, 2.2), aside), w(ahead(leg.mid, 2.4), aside), r(0.076), paint(WHITE))
    }
    const shoe = w({ x: leg.end.x + 3, y: leg.end.y + 2.2 }, aside)
    batch.shape('ball', shoe, forward.clone().multiplyScalar(r(0.145)), up.clone().multiplyScalar(r(0.055)), right.clone().multiplyScalar(r(0.058)), paint(WHITE))
  }

  const hip = w(j.hip)
  const neck = top ? local(top.neck) : w(j.neck)
  const spine = new Vector3(neck.x - hip.x, neck.y - hip.y, neck.z - hip.z)
  const spineUp = spine.clone().normalize()
  const front = new Vector3().crossVectors(right, spineUp).normalize()
  const wide = top ? aim(top.wide) : right
  const deep = top ? aim(top.deep) : front
  batch.shape('torso', hip, wide.clone().multiplyScalar(r(0.205)), spine, deep.clone().multiplyScalar(r(0.13)), paint(kit.shirt))
  // The waistband and a band of the trim colour across the chest.
  batch.shape('ball', hip, wide.clone().multiplyScalar(r(0.165)), up.clone().multiplyScalar(r(0.1)), deep.clone().multiplyScalar(r(0.125)), paint(kit.trousers))
  batch.shape('limb', { x: hip.x + spine.x * 0.62, y: hip.y + spine.y * 0.62, z: hip.z + spine.z * 0.62 }, wide.clone().multiplyScalar(r(0.205)), spineUp.clone().multiplyScalar(r(0.045)), deep.clone().multiplyScalar(r(0.133)), paint(kit.trim))

  const sides: [Limb, number][] = [[j.right.arm, 1], [j.left.arm, -1]]
  // Running, the bat is in one hand and the other swings.
  const carrying = !!pose.bat && !!pose.rightArm.swing
  const spread = carrying ? 0.17 : pose.gloves === 'keeping' ? 0.08 : pose.bat ? 0.04 : 0.17
  const arms = top
    ? [top.back, top.front].map((b) => [local(b.root), local(b.mid), local(b.end)])
    : sides.map(([arm, side]) => [w(arm.root, side * SHOULDER), w(arm.mid, side * (spread + 0.05)), w(arm.end, side * spread)])
  for (const [root, elbow, hand] of arms) {
    const cuff = { x: root.x + (elbow.x - root.x) * 0.66, y: root.y + (elbow.y - root.y) * 0.66, z: root.z + (elbow.z - root.z) * 0.66 }
    batch.ball(root, r(0.077), paint(kit.shirt))
    batch.limb(cuff, root, r(0.076), paint(kit.shirt))
    batch.ball(cuff, r(0.066), paint(kit.trim))
    batch.limb(cuff, elbow, r(0.05), paint(SKIN))
    batch.ball(elbow, r(0.045), paint(SKIN))
    batch.limb(elbow, hand, r(0.046), paint(SKIN))
    batch.ball(hand, r(pose.gloves === 'keeping' ? 0.105 : pose.gloves ? 0.068 : 0.048), paint(pose.gloves ? WHITE : SKIN))
  }

  const head = w(j.head, top ? top.neck.s : 0)
  const near = (f: number, u: number): P3 => ({ x: head.x + forward.x * r(f), y: head.y + r(u), z: head.z + forward.z * r(f) })
  batch.limb(neck, head, r(0.062), paint(shade(SKIN, -0.12)))
  batch.shape('ball', head, forward.clone().multiplyScalar(r(0.108)), up.clone().multiplyScalar(r(0.13)), right.clone().multiplyScalar(r(0.096)), paint(SKIN))
  const helmet = pose.gear === 'helmet'
  const size = r(helmet ? 0.142 : 0.121)
  batch.shape('dome', near(-0.012, helmet ? 0.005 : 0.03), forward.clone().multiplyScalar(size), up.clone().multiplyScalar(size), right.clone().multiplyScalar(size * 0.9), paint(kit.helmet))
  batch.shape('box', near(helmet ? 0.15 : 0.155, helmet ? 0.022 : 0.045), forward.clone().multiplyScalar(r(0.11)), up.clone().multiplyScalar(r(0.016)), right.clone().multiplyScalar(r(0.17)), paint(shade(kit.helmet, 0.3)))
  if (helmet) {
    for (const u of [-0.03, -0.07, -0.105]) {
      batch.shape('box', near(0.135, u), forward.clone().multiplyScalar(r(0.012)), up.clone().multiplyScalar(r(0.011)), right.clone().multiplyScalar(r(0.19)), paint(STEEL))
    }
  }

  if (j.bat) {
    const [handle, toe] = top ? [local(top.bat.top), local(top.bat.toe)] : [w(j.bat.top, carrying ? spread : 0), w(j.bat.toe, carrying ? spread : 0)]
    const down = new Vector3(toe.x - handle.x, toe.y - handle.y, toe.z - handle.z)
    const on = (s: number): P3 => ({ x: handle.x + down.x * s, y: handle.y + down.y * s, z: handle.z + down.z * s })
    batch.limb(handle, on(0.34), r(0.02), paint('#262d38'))
    const across = top ? aim(top.bat.width).normalize() : right
    const face = across.clone().multiplyScalar(r(0.112))
    const edge = new Vector3().crossVectors(across, down).normalize().multiplyScalar(r(0.045))
    batch.shape('box', on(0.65), face, down.clone().multiplyScalar(0.7), edge, paint(WOOD))
    batch.shape('box', on(0.46), face.clone().multiplyScalar(1.03), down.clone().multiplyScalar(0.12), edge.clone().multiplyScalar(1.08), paint(kit.trim))
  }
}
