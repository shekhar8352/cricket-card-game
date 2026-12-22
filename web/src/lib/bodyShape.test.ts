import { bodyParts, prepareBodies, type BodyPart } from './bodyShape'
import { BONE, BONE_COUNT, SIZES } from './bodyPose'

const bad: string[] = []
const check = (cond: boolean, what: string) => { if (!cond) bad.push(what) }

// Made a little at a time, so the page never stands still for it.
const began = performance.now()
let [pauses, longest, since] = [0, 0, began]
await prepareBodies(async () => {
  pauses++
  longest = Math.max(longest, performance.now() - since)
  await new Promise((r) => setTimeout(r))
  since = performance.now()
})
const took = performance.now() - began
check(pauses > 10, `only ${pauses} pauses`)
check(longest < 60, `the page stood still for ${longest.toFixed(0)} ms`)
const again = performance.now()
const near = bodyParts('near')
const far = bodyParts('far')
const tiny = bodyParts('tiny')
check(performance.now() - again < 5, 'made twice')

const BATTER = ['skin', 'shirt', 'collar', 'trousers', 'shoes', 'hair', 'gloves', 'pads', 'helmet']
const FIELDER = ['skin', 'shirt', 'trousers', 'shoes', 'hair', 'cap']
const triangles = (parts: Record<string, BodyPart>, worn: string[]) => worn.reduce((n, k) => n + (parts[k]?.index.length ?? 0) / 3, 0)
for (const k of [...BATTER, 'cap', 'mitts']) check(k in near, `close up, no ${k}`)
for (const [detail, parts] of [['near', near], ['far', far], ['tiny', tiny]] as const) for (const [name, part] of Object.entries(parts)) {
  const { position, normal, index, bones, weights } = part
  const count = position.length / 3
  const what = `${detail} ${name}`
  check(count > 20 && index.length > 60, `${what}: nothing there`)
  check([...position, ...normal, ...weights].every(Number.isFinite), `${what}: not a number`)
  // No holes and nothing inside out: each edge is walked once each way.
  const edges = new Map<number, number>()
  for (let i = 0; i < index.length; i += 3) for (let e = 0; e < 3; e++) {
    const [a, b] = [index[i + e], index[i + ((e + 1) % 3)]]
    edges.set(a * count + b, (edges.get(a * count + b) ?? 0) + 1)
  }
  let open = 0
  for (const [k, n] of edges) if (edges.get((k % count) * count + Math.floor(k / count)) !== n) open++
  check(open === 0, `${what}: ${open} open edges`)
  let volume = 0
  for (let i = 0; i < index.length; i += 3) {
    const [a, b, c] = [0, 1, 2].map((k) => [0, 1, 2].map((x) => position[index[i + k] * 3 + x]))
    volume += (a[0] * (b[1] * c[2] - b[2] * c[1]) - a[1] * (b[0] * c[2] - b[2] * c[0]) + a[2] * (b[0] * c[1] - b[1] * c[0])) / 6
  }
  check(volume > 0, `${what}: inside out`)
  // Each point follows bones that exist, by shares that add up.
  for (let v = 0; v < count; v++) {
    const share = weights[v * 4] + weights[v * 4 + 1] + weights[v * 4 + 2] + weights[v * 4 + 3]
    if (Math.abs(share - 1) > 1e-3) { bad.push(`${what}: shares add up to ${share}`); break }
    if ([0, 1, 2, 3].some((k) => bones[v * 4 + k] >= BONE_COUNT)) { bad.push(`${what}: follows no such bone`); break }
  }
  // The same on both sides.
  let side = 0
  for (let v = 0; v < count; v++) side += position[v * 3 + 2]
  check(Math.abs(side / count) < 0.004, `${what}: lopsided by ${side / count}`)
}

// A person's size.
const span = (part: BodyPart, axis: number) => {
  let [lo, hi] = [Infinity, -Infinity]
  for (let i = axis; i < part.position.length; i += 3) { lo = Math.min(lo, part.position[i]); hi = Math.max(hi, part.position[i]) }
  return [lo, hi]
}
check(span(near.skin, 1)[1] > 1.76 && span(near.skin, 1)[1] < 1.84, `1.8 m tall, not ${span(near.skin, 1)[1]}`)
check(Math.abs(span(near.shoes, 1)[0]) < 0.012, `stands on the ground, not ${span(near.shoes, 1)[0]}`)
// Only sleeves follow an arm, and no bare arm is hidden under one, where it could poke through.
for (const parts of [near, far, tiny]) {
  const { position, bones, weights } = parts.shirt
  for (let v = 0; v < position.length / 3; v++) {
    const arm = [0, 1, 2, 3].reduce((n, k) => n + (bones[v * 4 + k] % BONE.left === BONE.upperArm ? weights[v * 4 + k] : 0), 0)
    if (position[v * 3 + 1] < 1.2 && arm > 0.02) { bad.push(`the shirt's side at ${position[v * 3 + 1].toFixed(2)} m follows an arm`); break }
  }
}
// The hem goes with the legs under it, so a raised knee doesn't come through.
for (const parts of [near, far, tiny]) {
  const { position, bones, weights } = parts.shirt
  for (let v = 0; v < position.length / 3; v++) {
    if (position[v * 3 + 1] > 0.9 || Math.abs(position[v * 3 + 2]) < 0.13) continue
    const leg = [0, 1, 2, 3].reduce((n, k) => n + (bones[v * 4 + k] % BONE.left === BONE.thigh % BONE.left && bones[v * 4 + k] >= BONE.thigh ? weights[v * 4 + k] : 0), 0)
    if (leg < 0.6) { bad.push(`the hem follows the leg by only ${leg.toFixed(2)}`); break }
  }
}
// The simpler bodies are the same people: nothing shrinks away or swells.
for (const k of FIELDER) for (const axis of [0, 1, 2]) for (const [name, parts] of [['far', far], ['tiny', tiny]] as const) {
  const [a, b] = [span((near as Record<string, BodyPart>)[k], axis), span((parts as Record<string, BodyPart>)[k], axis)]
  check(Math.abs(a[0] - b[0]) < 0.04 && Math.abs(a[1] - b[1]) < 0.04, `${name} ${k} goes from ${b.map((v) => v.toFixed(3))}, not ${a.map((v) => v.toFixed(3))}`)
}
let highest = 0
for (let i = 0; i < near.skin.position.length; i += 3) if (Math.abs(near.skin.position[i + 2]) > 0.16) highest = Math.max(highest, near.skin.position[i + 1])
check(highest < 1.42, `an arm starts at ${highest.toFixed(2)} m, too far up its sleeve`)
// Kit goes round what it covers: a helmet over the hair, a pad in front of the shin, a mitt bigger than a hand.
const widest = (p: BodyPart) => Math.max(...span(p, 2))
if (near.helmet && near.cap && near.pads && near.mitts) {
  for (const k of ['helmet', 'cap'] as const) check(widest(near[k]) > widest(near.hair) && span(near[k], 1)[1] > span(near.hair, 1)[1], `the ${k} is inside the hair`)
  check(span(near.cap, 0)[1] > span(near.hair, 0)[1] + 0.05, 'a cap with no peak')
  check(span(near.pads, 1)[0] < 0.12 && span(near.pads, 1)[1] > 0.62 && span(near.pads, 1)[1] < 0.75, `pads from ${span(near.pads, 1)}`)
  const follows = (p: BodyPart, bones: number[]) => p.bones.every((b, i) => p.weights[i] < 1e-3 || bones.includes(b))
  check(follows(near.pads, [BONE.shin, BONE.shin + BONE.left]) && follows(near.helmet, [BONE.head]) && follows(near.cap, [BONE.head]), 'kit that comes loose')
  check(widest(near.mitts) > widest(near.gloves), 'keeping gloves no bigger than batting ones')
  // The face is clear of the helmet, so eyes can be seen through the grille.
  const { position } = near.helmet
  for (let i = 0; i < position.length; i += 3) if (position[i] > 0.06 && Math.abs(position[i + 2]) < 0.06 && position[i + 1] < SIZES.head + 0.005) { bad.push('the helmet covers the eyes'); break }
}
// Light enough for a phone: four people close up, some fielders behind them, or fifteen seen from high up.
check(triangles(near, BATTER) < 48000, `close up: ${triangles(near, BATTER)} triangles`)
check(triangles(far, FIELDER) < 6500, `far away: ${triangles(far, FIELDER)} triangles`)
check(triangles(tiny, FIELDER) < 2500, `from high up: ${triangles(tiny, FIELDER)} triangles`)
check(took < 1500, `took ${took} ms to make`)

if (bad.length) throw new Error(`${bad.length}: ${bad.slice(0, 16).join('\n')}`)
console.log('bodyShape ok', { near: triangles(near, BATTER), far: triangles(far, FIELDER), tiny: triangles(tiny, FIELDER), pauses, longest: Math.round(longest), ms: Math.round(took) })
