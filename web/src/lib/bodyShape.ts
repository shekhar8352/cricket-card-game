import { BONE, REST, SIZES, type Vec } from './bodyPose'

/**
 * A person, modelled in code: each part is a solid described by how far any
 * point is from its surface, then wrapped in one smooth skin. Muscles, knuckles
 * and a face come from blending round shapes together. Nobody in particular.
 * Lips, brows, eyes and trim are painted on by scene3d/people, not modelled.
 * In metres, at rest: x is the front, y up, z the body's right.
 */

export interface BodyPart {
  position: Float32Array
  normal: Float32Array
  index: Uint32Array
  /** The four bones each point follows, and by how much. */
  bones: Uint8Array
  weights: Float32Array
}
/** near is for close up; far, for somebody behind the play; tiny, for a player a few pixels tall, seen from high up. */
export type Detail = 'near' | 'far' | 'tiny'
export type PartName = 'skin' | 'shirt' | 'collar' | 'trousers' | 'shoes' | 'hair' | 'gloves' | 'mitts' | 'pads' | 'helmet' | 'cap'
/** A collar is too thin to see from far away; there it is only painted on. */
export type Parts = Record<Exclude<PartName, 'collar'>, BodyPart> & { collar?: BodyPart }

type Solid = (x: number, y: number, z: number) => number
type Share = [bone: number, weight: number][]
type Skin = (x: number, y: number, z: number) => Share

// ---- Shapes ----
const clamp = (v: number, lo = 0, hi = 1) => (v < lo ? lo : v > hi ? hi : v)
const smooth = (a: number, b: number, v: number) => { const t = clamp((v - a) / (b - a)); return t * t * (3 - 2 * t) }
/** How long a line is. Many times quicker than Math.hypot, and this is most of the work. */
const length = (x: number, y: number, z = 0) => Math.sqrt(x * x + y * y + z * z)
/** The two together, their join filled in over k. */
const join = (a: number, b: number, k: number) => { const h = Math.max(k - Math.abs(a - b), 0) / k; return Math.min(a, b) - h * h * k * 0.25 }
/** a without b. */
const carve = (a: number, b: number, k: number) => -join(-a, b, k)
/** Only where they overlap, with the corner rounded off. */
const within = (a: number, b: number, k: number) => -join(-a, -b, k)
/** An egg: middle, then half its size each way. */
const egg = (cx: number, cy: number, cz: number, rx: number, ry: number, rz: number): Solid => {
  const least = Math.min(rx, ry, rz)
  return (x, y, z) => {
    const [a, b, c] = [(x - cx) / rx, (y - cy) / ry, (z - cz) / rz]
    const k0 = length(a, b, c)
    const k1 = length(a / rx, b / ry, c / rz)
    return k1 > 1e-6 ? (k0 * (k0 - 1)) / k1 : -least
  }
}
/** A rod from a to b, ra thick at a and rb at b. */
const rod = (a: Vec, b: Vec, ra: number, rb: number): Solid => {
  const [dx, dy, dz] = [b[0] - a[0], b[1] - a[1], b[2] - a[2]]
  const l2 = dx * dx + dy * dy + dz * dz
  return (x, y, z) => {
    const [px, py, pz] = [x - a[0], y - a[1], z - a[2]]
    const t = clamp((px * dx + py * dy + pz * dz) / l2)
    return length(px - dx * t, py - dy * t, pz - dz * t) - ra - (rb - ra) * t
  }
}
/** All of them, each blended into the rest. */
const blend = (k: number, ...parts: Solid[]): Solid => (x, y, z) => {
  let d = parts[0](x, y, z)
  for (let i = 1; i < parts.length; i++) d = join(d, parts[i](x, y, z), k)
  return d
}

// ---- Wrapping a solid in a skin ----
interface Box { from: Vec; to: Vec }

/** Work that can stop for a moment at each yield. */
type Bit<T> = Generator<void, T, void>

function* wrap(solid: Solid, box: Box, cell: number, skin: Skin): Bit<BodyPart> {
  // Room for the skin to close, and the same grid on both sides of the middle.
  const from = box.from.map((v) => v - cell * 2) as Vec
  const to = box.to.map((v) => v + cell * 2) as Vec
  if (Math.abs(from[2] + to[2]) < 1e-6) { from[2] = -Math.ceil(to[2] / cell) * cell - cell / 2; to[2] = -from[2] }
  const n = [0, 1, 2].map((i) => Math.ceil((to[i] - from[i]) / cell) + 1)
  const [nx, ny, nz] = n
  const at = (i: number, j: number, k: number) => i + nx * (j + ny * k)
  const field = new Float32Array(nx * ny * nz).fill(1)
  // Whole blocks far from the surface are skipped.
  const B = 6
  const reach = (B * cell * Math.sqrt(3)) / 2
  for (let k0 = 0; k0 < nz; k0 += B) for (let j0 = 0; j0 < ny; j0 += B) for (let i0 = 0; i0 < nx; i0 += B) {
    if (!i0) yield
    const half = ((B - 1) / 2) * cell
    const mid = solid(from[0] + i0 * cell + half, from[1] + j0 * cell + half, from[2] + k0 * cell + half)
    const skip = Math.abs(mid) > reach * 1.6 + 0.012
    for (let k = k0; k < Math.min(nz, k0 + B); k++) for (let j = j0; j < Math.min(ny, j0 + B); j++) for (let i = i0; i < Math.min(nx, i0 + B); i++) {
      field[at(i, j, k)] = skip ? mid : solid(from[0] + i * cell, from[1] + j * cell, from[2] + k * cell)
    }
  }
  const position: number[] = []
  const cellPoint = new Int32Array(nx * ny * nz).fill(-1)
  for (let k = 0; k < nz - 1; k++) for (let j = 0; j < ny - 1; j++) for (let i = 0; i < nx - 1; i++) {
    let [x, y, z, crossed] = [0, 0, 0, 0]
    let mask = 0
    for (let c = 0; c < 8; c++) if (field[at(i + (c & 1), j + ((c >> 1) & 1), k + (c >> 2))] < 0) mask |= 1 << c
    if (mask === 0 || mask === 255) continue
    for (let c = 0; c < 8; c++) for (const bit of [1, 2, 4]) {
      if (c & bit) continue
      const e = c | bit
      if (((mask >> c) & 1) === ((mask >> e) & 1)) continue
      const a = field[at(i + (c & 1), j + ((c >> 1) & 1), k + (c >> 2))]
      const b = field[at(i + (e & 1), j + ((e >> 1) & 1), k + (e >> 2))]
      const t = a / (a - b)
      x += (c & 1) + (bit === 1 ? t : 0)
      y += ((c >> 1) & 1) + (bit === 2 ? t : 0)
      z += (c >> 2) + (bit === 4 ? t : 0)
      crossed++
    }
    cellPoint[at(i, j, k)] = position.length / 3
    position.push(from[0] + (i + x / crossed) * cell, from[1] + (j + y / crossed) * cell, from[2] + (k + z / crossed) * cell)
  }
  const index: number[] = []
  const quad = (a: number, b: number, c: number, d: number, flip: boolean) => { if (flip) index.push(a, c, b, a, d, c); else index.push(a, b, c, a, c, d) }
  for (let k = 1; k < nz - 1; k++) for (let j = 1; j < ny - 1; j++) for (let i = 1; i < nx - 1; i++) {
    const here = field[at(i, j, k)] < 0
    const p = (di: number, dj: number, dk: number) => cellPoint[at(i - di, j - dj, k - dk)]
    if (here !== field[at(i + 1, j, k)] < 0) quad(p(0, 1, 1), p(0, 0, 1), p(0, 0, 0), p(0, 1, 0), !here)
    if (here !== field[at(i, j + 1, k)] < 0) quad(p(1, 0, 1), p(1, 0, 0), p(0, 0, 0), p(0, 0, 1), !here)
    if (here !== field[at(i, j, k + 1)] < 0) quad(p(1, 1, 0), p(0, 1, 0), p(0, 0, 0), p(1, 0, 0), !here)
  }
  const count = position.length / 3
  const part: BodyPart = {
    position: new Float32Array(position), normal: new Float32Array(count * 3), index: new Uint32Array(index),
    bones: new Uint8Array(count * 4), weights: new Float32Array(count * 4),
  }
  const e = cell * 0.35
  for (let v = 0; v < count; v++) {
    if (v % 200 === 0) yield
    let [x, y, z] = [position[v * 3], position[v * 3 + 1], position[v * 3 + 2]]
    let g: Vec = [0, 1, 0]
    for (let pass = 0; pass < 2; pass++) {
      const [gx, gy, gz] = [solid(x + e, y, z) - solid(x - e, y, z), solid(x, y + e, z) - solid(x, y - e, z), solid(x, y, z + e) - solid(x, y, z - e)]
      const l = length(gx, gy, gz) || 1
      g = [gx / l, gy / l, gz / l]
      if (pass) break
      // Onto the surface itself, but never far enough to fold.
      const d = clamp(solid(x, y, z), -cell * 0.3, cell * 0.3)
      x -= g[0] * d; y -= g[1] * d; z -= g[2] * d
    }
    part.position.set([x, y, z], v * 3)
    part.normal.set(g, v * 3)
    const share = skin(x, y, z).filter(([, w]) => w > 0.002).sort((a, b) => b[1] - a[1]).slice(0, 4)
    const total = share.reduce((s, [, w]) => s + w, 0)
    share.forEach(([bone, w], i) => { part.bones[v * 4 + i] = bone; part.weights[v * 4 + i] = w / total })
  }
  return part
}

/** The same part for the other side of the body. */
function mirrored(p: BodyPart): BodyPart {
  const out: BodyPart = { position: p.position.slice(), normal: p.normal.slice(), index: p.index.slice(), bones: p.bones.map((b) => (b >= BONE.upperArm ? b + BONE.left : b)), weights: p.weights }
  for (let i = 2; i < out.position.length; i += 3) { out.position[i] *= -1; out.normal[i] *= -1 }
  for (let i = 0; i < out.index.length; i += 3) [out.index[i], out.index[i + 1]] = [out.index[i + 1], out.index[i]]
  return out
}

function together(...parts: BodyPart[]): BodyPart {
  const cat = <T extends Float32Array | Uint8Array | Uint32Array>(make: new (n: number) => T, pick: (p: BodyPart) => T): T => {
    const out = new make(parts.reduce((n, p) => n + pick(p).length, 0))
    let o = 0
    for (const p of parts) { out.set(pick(p), o); o += pick(p).length }
    return out
  }
  const index = cat(Uint32Array, (p) => p.index)
  let [o, base] = [0, 0]
  for (const p of parts) { for (let i = 0; i < p.index.length; i++) index[o + i] += base; o += p.index.length; base += p.position.length / 3 }
  return { position: cat(Float32Array, (p) => p.position), normal: cat(Float32Array, (p) => p.normal), index, bones: cat(Uint8Array, (p) => p.bones), weights: cat(Float32Array, (p) => p.weights) }
}
const pair = (p: BodyPart) => together(p, mirrored(p))

/** From hanging straight down from its own shoulder to where the right arm is held at rest. */
function heldOut(p: BodyPart): BodyPart {
  const f = REST[BONE.upperArm]
  const turn = (a: Float32Array, move: boolean) => {
    for (let i = 0; i < a.length; i += 3) {
      const [x, y, z] = [a[i], a[i + 1], a[i + 2]]
      for (let k = 0; k < 3; k++) a[i + k] = f.x[k] * x + f.y[k] * y + f.z[k] * z + (move ? f.o[k] : 0)
    }
  }
  turn(p.position, true)
  turn(p.normal, false)
  return p
}

// ---- Arms and hands, hanging from the shoulder: the thumb is in front, the palm faces in ----
const ELBOW = -SIZES.upper
const GRIP = ELBOW - SIZES.fore
const PALM = SIZES.palm
const KNUCKLES = GRIP - SIZES.knuckles

/** Each finger: across the hand, how long, how thick. From the first. */
const FINGERS = [[0.031, 0.072, 0.0092], [0.0105, 0.08, 0.0095], [-0.0105, 0.075, 0.009], [-0.03, 0.06, 0.0082]] as const

function handSolid(fat: number, fingers: boolean): Solid {
  const palm = blend(0.022,
    rod([0.02, GRIP + 0.052, PALM - 0.004], [0.027, KNUCKLES, PALM], 0.0165 + fat, 0.0125 + fat),
    rod([-0.012, GRIP + 0.052, PALM - 0.004], [-0.025, KNUCKLES, PALM], 0.0165 + fat, 0.0115 + fat),
    rod([0.004, GRIP + 0.05, PALM - 0.003], [0.002, KNUCKLES, PALM + 0.001], 0.017 + fat, 0.0125 + fat),
    // The heel of the thumb.
    egg(0.03, GRIP + 0.03, PALM - 0.012, 0.017 + fat, 0.028 + fat, 0.015 + fat))
  const thumb = blend(0.012,
    rod([0.032, GRIP + 0.034, PALM - 0.012], [0.05, GRIP - 0.002, PALM - 0.022], 0.0125 + fat, 0.0105 + fat),
    rod([0.05, GRIP - 0.002, PALM - 0.022], [0.051, GRIP - 0.03, PALM - 0.035], 0.0105 + fat, 0.0085 + fat))
  const all = blend(0.014, palm, thumb)
  if (!fingers) return blend(0.02, all, rod([0.018, KNUCKLES, PALM], [0.014, KNUCKLES - 0.06, PALM], 0.013 + fat, 0.011 + fat), rod([-0.018, KNUCKLES, PALM], [-0.014, KNUCKLES - 0.055, PALM], 0.013 + fat, 0.011 + fat))
  const each = FINGERS.map(([x, long, r]) => {
    const tip = KNUCKLES - long
    const bone = rod([x, KNUCKLES + 0.01, PALM], [x * 1.12, tip, PALM], r + 0.001 + fat * 0.7, r - 0.0016 + fat * 0.7)
    const knuckle = egg(x * 1.05, KNUCKLES - long * 0.48, PALM + 0.001, r + 0.0008 + fat * 0.7, 0.008, r + 0.0008 + fat * 0.7)
    return blend(0.004, bone, knuckle)
  })
  return (x, y, z) => {
    let f = 1
    for (const one of each) f = Math.min(f, one(x, y, z))
    return join(all(x, y, z), f, 0.008)
  }
}

const armSolid: Solid = blend(0.03,
  // The arm itself, then the muscles: shoulder, biceps, triceps, and the two of the forearm.
  rod([0, 0, 0], [0, ELBOW, 0], 0.044, 0.034),
  egg(0, -0.05, 0.006, 0.051, 0.08, 0.05),
  egg(0.014, -0.15, -0.002, 0.036, 0.085, 0.036),
  egg(-0.016, -0.14, 0.004, 0.036, 0.095, 0.036),
  rod([0, ELBOW, 0], [0.002, GRIP + 0.085, 0.016], 0.034, 0.0245),
  egg(0.016, ELBOW - 0.055, 0.012, 0.03, 0.075, 0.03),
  egg(-0.01, ELBOW - 0.06, -0.008, 0.029, 0.08, 0.029),
  egg(-0.02, ELBOW + 0.004, 0, 0.02, 0.024, 0.021))

const armSkin: Skin = (_x, y) => {
  const down = -y
  const fore = smooth(SIZES.upper - 0.045, SIZES.upper + 0.045, down)
  const wrist = smooth(SIZES.upper + 0.05, SIZES.upper + 0.21, down)
  const hand = smooth(-GRIP - 0.078, -GRIP - 0.045, down)
  return [[BONE.upperArm, 1 - fore], [BONE.foreArm, fore * (1 - wrist)], [BONE.wrist, fore * wrist * (1 - hand)], [BONE.hand, hand]]
}
/** The thumb stays with the hand; the fingers close. */
const handSkin: Skin = (x, y, z) => {
  const base = armSkin(x, y, z)
  const thumb = x > 0.0415 && z < PALM - 0.008
  if (thumb) return base
  const finger = smooth(-KNUCKLES - 0.006, -KNUCKLES + 0.008, -y)
  const tip = smooth(-KNUCKLES + SIZES.finger - 0.007, -KNUCKLES + SIZES.finger + 0.007, -y)
  return [...base.map(([b, w]): [number, number] => [b, w * (1 - finger)]), [BONE.fingers, finger * (1 - tip)], [BONE.tips, finger * tip]]
}

// ---- The head ----
const HEAD = SIZES.head
const both = (make: (side: number) => Solid): Solid => { const [r, l] = [make(1), make(-1)]; return (x, y, z) => Math.min(r(x, y, z), l(x, y, z)) }

const skull = blend(0.05,
  egg(-0.014, 0.028, 0, 0.1, 0.092, 0.078),
  egg(0.03, -0.03, 0, 0.062, 0.082, 0.06))
const headShape: Solid = (() => {
  const jaw = blend(0.025,
    rod([0.078, -0.098, 0.014], [0.004, -0.062, 0.054], 0.019, 0.02), rod([0.078, -0.098, -0.014], [0.004, -0.062, -0.054], 0.019, 0.02),
    egg(0.083, -0.102, 0, 0.018, 0.017, 0.026))
  const cheeks = both((s) => egg(0.062, -0.028, 0.044 * s, 0.026, 0.021, 0.021))
  const brow = both((s) => rod([0.091, 0.017, 0.012 * s], [0.074, 0.02, 0.05 * s], 0.0095, 0.009))
  const nose = blend(0.012,
    rod([0.09, 0.006, 0], [0.113, -0.03, 0], 0.0075, 0.0105),
    egg(0.103, -0.036, 0.011, 0.011, 0.0078, 0.0078), egg(0.103, -0.036, -0.011, 0.011, 0.0078, 0.0078))
  const lips = blend(0.006, egg(0.0915, -0.0605, 0, 0.0135, 0.0075, 0.024), egg(0.0885, -0.0725, 0, 0.0135, 0.0085, 0.021))
  const sockets = both((s) => egg(0.1, -0.002, 0.0315 * s, 0.0185, 0.0135, 0.02))
  // Closed over the eye: what shows of it is painted on.
  const lids = both((s) => egg(0.0755, -0.004, 0.031 * s, 0.0135, 0.0125, 0.0155))
  const ears = both((s) => blend(0.006, egg(-0.012, -0.012, 0.08 * s, 0.017, 0.03, 0.0075), egg(-0.004, -0.018, 0.075 * s, 0.013, 0.02, 0.009)))
  const shells = both((s) => egg(-0.009, -0.009, 0.0895 * s, 0.0095, 0.018, 0.0065))
  return (x, y, z) => {
    let d = join(skull(x, y, z), jaw(x, y, z), 0.03)
    d = join(d, cheeks(x, y, z), 0.022)
    d = join(d, brow(x, y, z), 0.016)
    d = carve(d, sockets(x, y, z), 0.014)
    d = join(d, nose(x, y, z), 0.012)
    d = join(d, lips(x, y, z), 0.01)
    d = join(d, lids(x, y, z), 0.006)
    d = join(d, ears(x, y, z), 0.008)
    return carve(d, shells(x, y, z), 0.005)
  }
})()
const neckShape = blend(0.03,
  rod([-0.03, SIZES.neck - 0.03, 0], [-0.014, HEAD - 0.06, 0], 0.057, 0.051),
  both((s) => rod([0.012, SIZES.neck - 0.005, 0.02 * s], [-0.012, HEAD - 0.05, 0.047 * s], 0.015, 0.015)))
const headAndNeck: Solid = (x, y, z) => join(headShape(x, y - HEAD, z), Math.max(neckShape(x, y, z), SIZES.neck - 0.07 - y), 0.03)
const headSkin: Skin = (_x, y) => { const up = smooth(SIZES.neck + 0.015, HEAD - 0.07, y); return [[BONE.chest, 1 - up], [BONE.head, up]] }

const hairShape: Solid = (() => {
  const cap = blend(0.05, egg(-0.0165, 0.031, 0, 0.1025, 0.0965, 0.0822), egg(-0.04, -0.005, 0, 0.068, 0.066, 0.0695))
  return (x, y, z) => {
    // Back from the forehead, round the ears, down to the nape. It thins into the skin there, so there's no edge.
    const line = Math.max(x - 0.074 + Math.max(0, 0.062 - y) * 0.95, -0.05 - y, 0.04 - length(x - 0.002, (y + 0.03) * 0.85) - Math.max(0, 0.055 - Math.abs(z)))
    return cap(x, y, z) + 0.03 * smooth(-0.022, 0.012, line)
  }
})()

// ---- Clothes ----
/** Half the trunk's depth and width, and how far forward its middle is, at each height. */
const TRUNK: [number, number, number, number][] = [
  [0.87, 0.138, 0.186, -0.018], [0.97, 0.132, 0.182, -0.014], [1.08, 0.12, 0.171, -0.002], [1.2, 0.12, 0.174, 0.003], [1.32, 0.122, 0.186, 0.002],
  [1.4, 0.115, 0.186, -0.002], [1.45, 0.1, 0.162, -0.01], [1.485, 0.08, 0.112, -0.02], [1.515, 0.066, 0.069, -0.024], [1.56, 0.062, 0.06, -0.02],
]
const trunkAt = (y: number) => {
  let i = 0
  while (i < TRUNK.length - 2 && y > TRUNK[i + 1][0]) i++
  const [a, b] = [TRUNK[i], TRUNK[i + 1]]
  const [p, q] = [TRUNK[Math.max(0, i - 1)], TRUNK[Math.min(TRUNK.length - 1, i + 2)]]
  const h = b[0] - a[0]
  const t = clamp((y - a[0]) / h)
  return [1, 2, 3].map((k) => {
    const [m0, m1] = [((b[k] - p[k]) / (b[0] - p[0] || 1)) * h, ((q[k] - a[k]) / (q[0] - a[0] || 1)) * h]
    return (2 * t ** 3 - 3 * t * t + 1) * a[k] + (t ** 3 - 2 * t * t + t) * m0 + (3 * t * t - 2 * t ** 3) * b[k] + (t ** 3 - t * t) * m1
  })
}
const armFrame = REST[BONE.upperArm]
/** Down the right arm from its shoulder, whichever side the point is on. */
const intoArm = (x: number, y: number, z: number): Vec => {
  const [dy, dz] = [y - armFrame.o[1], Math.abs(z) - armFrame.o[2]]
  return [x, armFrame.y[1] * dy + armFrame.y[2] * dz, armFrame.z[1] * dy + armFrame.z[2] * dz]
}
const SLEEVE = 0.215
const sleeve = blend(0.04, rod([-0.006, -0.03, -0.036], [0, -SLEEVE - 0.03, 0], 0.036, 0.061), egg(-0.002, -0.095, -0.017, 0.061, 0.085, 0.053))
const HEM = 0.885
const shirtSolid: Solid = (x, y, z) => {
  const [deep, wide, ahead] = trunkAt(y)
  const [a, b] = [(x - ahead) / deep, z / wide]
  // Squarer than an egg across the chest and back.
  const r = (Math.abs(a) ** 2.3 + Math.abs(b) ** 2.3) ** (1 / 2.3)
  let d = (r - 1) * Math.min(deep, wide) * 0.92
  // Chest and shoulder blades.
  d = join(d, egg(0.052, 1.37, 0.085 * Math.sign(z || 1), 0.062, 0.075, 0.09)(x, y, z), 0.06)
  const [ax, ay, az] = intoArm(x, y, z)
  d = join(d, within(sleeve(ax, ay, az), -SLEEVE - ay, 0.012), 0.055)
  return within(within(d, HEM - y, 0.03), y - 1.53, 0.012)
}
const shirtSkin: Skin = (x, y, z) => {
  const [ax, ay, az] = intoArm(x, y, z)
  const off = smooth(0.12, 0.075, length(ax, Math.min(0, az)))
  // Chest, then shoulder, then arm.
  const lifts = smooth(0.075, 0, ay) * off
  const arm = lifts * smooth(-0.015, -0.115, ay)
  const shoulder = lifts - arm
  const chest = smooth(1, 1.27, y)
  // The hem goes with the legs under it; between them it hangs across.
  const leg = smooth(1.02, 0.86, y + Math.max(0, -x) * 0.25)
  const right = smooth(-0.11, 0.11, z)
  const rest = (1 - lifts) * (1 - chest)
  return [
    [BONE.upperArm + (z < 0 ? BONE.left : 0), arm], [BONE.shoulder + (z < 0 ? 1 : 0), shoulder], [BONE.chest, (1 - lifts) * chest], [BONE.pelvis, rest * (1 - leg)],
    [BONE.thigh, rest * leg * right], [BONE.thigh + BONE.left, rest * leg * (1 - right)],
  ]
}

const H = SIZES.hips
const oneLeg = blend(0.035,
  rod([0, 0.93, H - 0.012], [0.004, SIZES.knee, H], 0.086, 0.055),
  egg(0.018, 0.77, H, 0.076, 0.2, 0.076),
  egg(0.012, SIZES.knee, H, 0.05, 0.09, 0.05),
  rod([0, SIZES.knee, H], [-0.006, 0.09, H], 0.054, 0.054),
  egg(-0.022, 0.39, H, 0.054, 0.12, 0.057))
const seatShape = blend(0.05, egg(-0.004, 0.965, 0, 0.114, 0.11, 0.163), egg(-0.052, 0.915, 0.07, 0.078, 0.085, 0.082), egg(-0.052, 0.915, -0.07, 0.078, 0.085, 0.082))
const trousersSolid: Solid = (x, y, z) => Math.max(join(Math.min(oneLeg(x, y, z), oneLeg(x, y, -z)), seatShape(x, y, z), 0.05), 0.062 - y, y - 1.03)
const trousersSkin: Skin = (x, y, z) => {
  const right = smooth(-0.025, 0.025, z)
  const leg = smooth(1.02, 0.86, y + Math.max(0, -x) * 0.25)
  const shin = smooth(SIZES.knee + 0.055, SIZES.knee - 0.055, y)
  return [[BONE.pelvis, 1 - leg], ...([[0, right], [BONE.left, 1 - right]] as const).flatMap(([s, w]): Share => [[BONE.thigh + s, leg * w * (1 - shin)], [BONE.shin + s, leg * w * shin]])]
}

const shoeSolid: Solid = (() => {
  const upper = blend(0.03,
    rod([-0.052, 0.046, H], [0.06, 0.042, H + 0.003], 0.036, 0.04),
    rod([0.06, 0.04, H + 0.003], [0.142, 0.028, H - 0.002], 0.041, 0.03),
    rod([-0.03, 0.095, H], [0.02, 0.07, H], 0.04, 0.036))
  const sole = blend(0.03, egg(-0.04, 0.012, H, 0.056, 0.02, 0.041), egg(0.075, 0.012, H + 0.003, 0.1, 0.02, 0.048))
  return (x, y, z) => Math.max(join(upper(x, y, z), sole(x, y, z), 0.008), -y, y - 0.12)
})()

// ---- Kit ----
/** Folded over round the neck, open in front to two points. */
const collarSolid: Solid = (x, y, z) => {
  const r = length(x + 0.022, z * 0.97)
  const top = 1.545 - x * 0.22
  // From the fold at the top, out and down over the shoulders.
  const [ax, ay, bx, by] = [0.0625, top, 0.091, top - 0.043 - Math.max(0, x) * 0.12]
  const t = clamp(((r - ax) * (bx - ax) + (y - ay) * (by - ay)) / ((bx - ax) ** 2 + (by - ay) ** 2))
  const d = length(r - ax - (bx - ax) * t, y - ay - (by - ay) * t) - 0.0092
  const open = x > 0 ? 0.007 + (top - y) * 0.42 - Math.abs(z) : -1
  return within(d, open, 0.006)
}

/** Strapped to the shin: canes, a roll across the knee, a flap above it and one over the shoe. */
const padSolid: Solid = (() => {
  const knee = SIZES.knee
  const top = knee + 0.165
  return (x, y, z) => {
    const side = z - H
    const up = clamp((y - 0.08) / (top - 0.08))
    const r = length(x + 0.004, side)
    const inner = 0.05 + 0.026 * smooth(0.55, 1, up)
    const rolls = [-0.035, 0.012, 0.059].reduce((n, at) => n + 0.013 * Math.exp(-(((y - knee - at) / 0.015) ** 2)), 0)
    const foot = 0.022 * smooth(0.16, 0.07, y)
    const outer = 0.083 + 0.019 * up + rolls + foot
    const shell = within(Math.max(r - outer, inner - r) * 0.9, Math.max(-0.014 - x, y - top + side * side * 9, 0.062 + side * side * 4 - y) * 0.75, 0.016)
    // Straps round the calf.
    let straps = 1
    for (const at of [0.17, 0.3, knee - 0.05]) straps = Math.min(straps, Math.max(Math.abs(r - 0.0675) - 0.0085, Math.abs(y - at) - 0.013, x - 0.01))
    return join(shell, straps, 0.004)
  }
})()

/** A shell with the face left open, down over the ears, and a peak. */
const helmetSolid: Solid = (() => {
  const shell = egg(-0.012, 0.024, 0, 0.129, 0.126, 0.108)
  const peak = egg(0.098, 0.034, 0, 0.074, 0.0135, 0.086)
  const ridge = egg(-0.012, 0.03, 0, 0.128, 0.127, 0.016)
  return (x, y, z) => {
    const rim = -0.066 + 0.092 * smooth(0.012, 0.05, x) + 0.018 * smooth(-0.04, -0.1, x)
    const d = within(join(shell(x, y, z), ridge(x, y, z), 0.012), rim - y, 0.01)
    return join(d, peak(x, y + z * z * 1.4 + Math.max(0, x - 0.1) * 0.12, z), 0.012)
  }
})()
const capSolid: Solid = (() => {
  const crown = egg(-0.0165, 0.036, 0, 0.1145, 0.108, 0.0935)
  const peak = egg(0.098, 0.031, 0, 0.076, 0.0135, 0.073)
  const button = egg(-0.0165, 0.143, 0, 0.009, 0.006, 0.009)
  return (x, y, z) => {
    const d = join(within(crown(x, y, z), 0.022 + x * 0.06 - y, 0.008), button(x, y, z), 0.004)
    return join(d, peak(x, y + z * z * 4 + Math.max(0, x - 0.1) * 0.15, z), 0.01)
  }
})()

const made: Partial<Record<Detail, Parts>> = {}
const DETAILS: Detail[] = ['near', 'far', 'tiny']

/** Every part of a body, made once; at once, if prepareBodies hasn't yet. */
export function bodyParts(detail: Detail): Parts {
  if (made[detail]) return made[detail]
  const work = make(detail)
  let step = work.next()
  while (!step.done) step = work.next()
  return (made[detail] = step.value)
}

let making: Promise<void> | undefined
/** Makes them all ahead of time, once, resting every few milliseconds so the page goes on answering. */
export function prepareBodies(rest = () => new Promise<void>((done) => { setTimeout(done) }), atMost = 6): Promise<void> {
  return (making ??= makeAll(rest, atMost))
}

async function makeAll(rest: () => Promise<void>, atMost: number) {
  let began = performance.now()
  for (const detail of DETAILS) {
    if (made[detail]) continue
    const work = make(detail)
    let step = work.next()
    while (!step.done) {
      if (performance.now() - began > atMost) {
        await rest()
        began = performance.now()
      }
      step = work.next()
    }
    made[detail] ??= step.value
  }
}

function* make(detail: Detail): Bit<Parts> {
  const near = detail === 'near'
  const c = (close: number, away: number, high = away) => (near ? close : detail === 'far' ? away : high)
  const hand = handSolid(near ? 0 : 0.004, near)
  const arm: Solid = (x, y, z) => Math.max(join(armSolid(x, y, z), hand(x, y, z), 0.02), y + SLEEVE - 0.035)
  const armBox: Box = { from: [-0.075, KNUCKLES - 0.1, -0.075], to: [0.085, -0.17, 0.075] }
  const head = yield* wrap(headAndNeck, { from: [-0.14, SIZES.neck - 0.09, -0.11], to: [0.15, HEAD + 0.14, 0.11] }, c(0.009, 0.026, 0.045), headSkin)
  const glove = handSolid(0.0065, near)
  const cuff = rod([0.002, GRIP + 0.052, 0.018], [0.002, GRIP + 0.105, 0.015], 0.036, 0.04)
  const gloveSolid: Solid = (x, y, z) => join(glove(x, y, z), Math.max(cuff(x, y, z), y - GRIP - 0.11), 0.02)
  // A keeper's: fuller, long in the cuff, with a web from the thumb to the first finger.
  const mitt = handSolid(0.0115, near)
  const web = egg(0.043, GRIP - 0.016, PALM - 0.008, 0.017, 0.03, 0.009)
  const longCuff = rod([0.002, GRIP + 0.05, 0.018], [0.002, GRIP + 0.12, 0.014], 0.043, 0.05)
  const mittSolid: Solid = (x, y, z) => join(join(mitt(x, y, z), web(x, y, z), 0.014), Math.max(longCuff(x, y, z), y - GRIP - 0.125), 0.02)
  const onHead = (solid: Solid): Solid => (x, y, z) => solid(x, y - HEAD, z)
  const headOnly: Skin = () => [[BONE.head, 1]]
  return {
    ...(near ? { collar: yield* wrap(collarSolid, { from: [-0.125, 1.47, -0.1], to: [0.08, 1.58, 0.1] }, 0.008, () => [[BONE.chest, 1]]) } : null),
    pads: pair(yield* wrap(padSolid, { from: [-0.08, 0.05, H - 0.11], to: [0.13, SIZES.knee + 0.18, H + 0.11] }, c(0.0155, 0.034), () => [[BONE.shin, 1]])),
    helmet: yield* wrap(onHead(helmetSolid), { from: [-0.145, HEAD - 0.075, -0.112], to: [0.175, HEAD + 0.155, 0.112] }, c(0.014, 0.03), headOnly),
    cap: yield* wrap(onHead(capSolid), { from: [-0.135, HEAD - 0.03, -0.1], to: [0.175, HEAD + 0.155, 0.1] }, c(0.0105, 0.03), headOnly),
    mitts: pair(heldOut(yield* wrap(mittSolid, { from: [-0.075, KNUCKLES - 0.11, -0.055], to: [0.085, GRIP + 0.14, 0.08] }, c(0.0105, 0.028), handSkin))),
    skin: together(head, pair(heldOut(yield* wrap(arm, armBox, c(0.0095, 0.024, 0.042), handSkin)))),
    shirt: yield* wrap(shirtSolid, { from: [-0.18, HEM - 0.02, -0.42], to: [0.19, 1.56, 0.42] }, c(0.021, 0.045, 0.07), shirtSkin),
    trousers: yield* wrap(trousersSolid, { from: [-0.17, 0.05, -0.23], to: [0.17, 1.05, 0.23] }, c(0.021, 0.045, 0.07), trousersSkin),
    shoes: pair(yield* wrap(shoeSolid, { from: [-0.1, -0.01, H - 0.06], to: [0.18, 0.13, H + 0.06] }, c(0.015, 0.03, 0.042), () => [[BONE.foot, 1]])),
    hair: yield* wrap((x, y, z) => hairShape(x, y - HEAD, z), { from: [-0.13, HEAD - 0.08, -0.095], to: [0.1, HEAD + 0.14, 0.095] }, c(0.014, 0.026, 0.042), headOnly),
    gloves: pair(heldOut(yield* wrap(gloveSolid, { from: [-0.065, KNUCKLES - 0.1, -0.05], to: [0.08, GRIP + 0.12, 0.07] }, c(0.0095, 0.026), handSkin))),
  }
}
