import { lookOf, type Look } from './looks'

const bad: string[] = []
const check = (cond: boolean, what: string) => { if (!cond) bad.push(what) }

// The same person every time, whoever else is on the field.
check(JSON.stringify(lookOf('kohli-1')) === JSON.stringify(lookOf('kohli-1')), 'a player changes from one ball to the next')

const many: Look[] = Array.from({ length: 600 }, (_, i) => lookOf(`player-${i}`))
for (const l of many) {
  // Tall and short, but never so far off that the bat misses the ball or a hand its catch.
  check(l.height >= 0.96 && l.height <= 1.04, `height ${l.height}`)
  for (const k of ['build', 'jaw', 'nose'] as const) check(l[k] >= -1 && l[k] <= 1, `${k} ${l[k]}`)
  check(/^#[0-9a-f]{6}$/.test(l.skin) && /^#[0-9a-f]{6}$/.test(l.hair), `colours ${l.skin} ${l.hair}`)
  // Brows and beard have to show against the skin.
  const light = (hex: string) => [1, 3, 5].reduce((n, i) => n + parseInt(hex.slice(i, i + 2), 16), 0) / 3
  check(light(l.skin) - light(l.hair) > 25, `hair ${l.hair} lost against ${l.skin}`)
}
// Everything turns up, and nothing takes over.
const shares = (pick: (l: Look) => string) => {
  const n: Record<string, number> = {}
  for (const l of many) n[pick(l)] = (n[pick(l)] ?? 0) + 1
  return n
}
for (const [what, pick, kinds] of [['hair', (l: Look) => l.style, 4], ['beard', (l: Look) => l.beard, 3], ['headwear', (l: Look) => l.headwear, 3], ['skin', (l: Look) => l.skin, 5]] as const) {
  const n = shares(pick)
  check(Object.keys(n).length >= kinds, `${what}: only ${Object.keys(n)}`)
  check(Math.min(...Object.values(n)) > 12 && Math.max(...Object.values(n)) < 480, `${what}: ${JSON.stringify(n)}`)
}
// A team doesn't look like brothers.
const eleven = Array.from({ length: 11 }, (_, i) => lookOf(`c${i}`))
check(new Set(eleven.map((l) => `${l.skin}${l.style}${l.beard}`)).size >= 8, 'a team that all looks alike')

if (bad.length) throw new Error(`${bad.length}: ${bad.slice(0, 12).join('\n')}`)
console.log('looks ok')
