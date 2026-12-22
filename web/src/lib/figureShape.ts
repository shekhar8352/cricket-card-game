import type { Limb, Point } from './figurePose'

/**
 * Outlines for the drawn figure's arms and legs: one shape from end to end,
 * with the muscle on it, instead of a tube for each bone.
 */

/** How far down the limb, 0 at the root, 1 at the elbow or knee and 2 at the end; and how far out its back and front are there. */
export type Girth = [at: number, back: number, front: number]

const n = (v: number) => Math.round(v * 100) / 100
/** How near the joint it starts to curve round. */
const CURVE = 0.24

/** Where the middle of a limb is, and which way its front faces. */
function middle({ root, mid, end }: Limb, at: number): { p: Point; front: Point } {
  const [a, b] = [{ x: mid.x - root.x, y: mid.y - root.y }, { x: end.x - mid.x, y: end.y - mid.y }]
  const on = (t: number): Point => (t < 1 ? { x: root.x + a.x * t, y: root.y + a.y * t } : { x: mid.x + b.x * (t - 1), y: mid.y + b.y * (t - 1) })
  let p = on(at)
  let way = at < 1 ? a : b
  const s = (at - 1 + CURVE) / (2 * CURVE)
  if (s > 0 && s < 1) {
    const [from, to] = [on(1 - CURVE), on(1 + CURVE)]
    const w = [(1 - s) ** 2, 2 * s * (1 - s), s * s]
    p = { x: from.x * w[0] + mid.x * w[1] + to.x * w[2], y: from.y * w[0] + mid.y * w[1] + to.y * w[2] }
    way = { x: a.x * (1 - s) + b.x * s, y: a.y * (1 - s) + b.y * s }
  }
  const l = Math.hypot(way.x, way.y) || 1
  return { p, front: { x: way.y / l, y: -way.x / l } }
}

/** The girth anywhere on the way, easing from one measure to the next. */
function girthAt(girth: Girth[], at: number): [number, number] {
  let i = 0
  while (i < girth.length - 2 && at > girth[i + 1][0]) i++
  const [a, b] = [girth[i], girth[i + 1]]
  const s = Math.min(1, Math.max(0, (at - a[0]) / (b[0] - a[0])))
  const p = s * s * (3 - 2 * s)
  return [a[1] + (b[1] - a[1]) * p, a[2] + (b[2] - a[2]) * p]
}

/** A smooth line past points, from the first to the last or back again: it bends at each and is met halfway between. */
function along(points: Point[], step: 1 | -1) {
  let d = ''
  const last = points.length - 1
  for (let i = 1; i < last; i++) {
    const [a, b] = step === 1 ? [points[i], points[i + 1]] : [points[last - i], points[last - i - 1]]
    d += i === last - 1 ? `Q${n(a.x)} ${n(a.y)} ${n(b.x)} ${n(b.y)}` : `Q${n(a.x)} ${n(a.y)} ${n((a.x + b.x) / 2)} ${n((a.y + b.y) / 2)}`
  }
  return d
}

/**
 * Measures a limb once and gives its outline, or that of a strip of it: from
 * and to are how far across, -1 at the back edge and 1 at the front. fat makes
 * it all wider.
 */
export function limbShape(limb: Limb, girth: Girth[], fat = 1): (from?: number, to?: number) => string {
  const [first, last] = [girth[0][0], girth[girth.length - 1][0]]
  const steps = Math.max(2, Math.round((last - first) * 5))
  const slices = Array.from({ length: steps + 1 }, (_, i) => {
    const at = first + ((last - first) * i) / steps
    return { ...middle(limb, at), wide: girthAt(girth, at) }
  })
  const side = (across: number) => slices.map(({ p, front, wide }): Point => {
    const out = (across < 0 ? across * wide[0] : across * wide[1]) * fat
    return { x: p.x + front.x * out, y: p.y + front.y * out }
  })
  return (from = -1, to = 1) => {
    const [back, front] = [side(from), side(to)]
    const [a, b] = [back[0], front[steps]]
    // The root end is round, so it sits in the body.
    const round = n(first <= 0 ? girth[0][1] * fat * (to - from) * 0.55 : 0)
    return `M${n(a.x)} ${n(a.y)}${along(back, 1)}L${n(b.x)} ${n(b.y)}${along(front, -1)}${round ? `A${round} ${round} 0 0 0 ${n(a.x)} ${n(a.y)}` : ''}Z`
  }
}
