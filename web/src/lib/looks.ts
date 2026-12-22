/**
 * What somebody looks like, made up from their id: the same every match, and
 * like nobody real. It never goes by their country or name.
 */
export interface Look {
  skin: string
  hair: string
  style: 'short' | 'curly' | 'long' | 'shaved'
  beard: 'none' | 'stubble' | 'full'
  /** What a fielder has on their head. */
  headwear: 'cap' | 'hat' | 'bare'
  /** Against everybody else's 1. */
  height: number
  /** From -1, slight, to 1, heavy; and the same for a jaw and a nose. */
  build: number
  jaw: number
  nose: number
}

/** Deeper skin has the darker hairs, so brows and beards still show. */
const TONES: [skin: string, hairs: string[]][] = [
  ['#e3b08c', ['#2a1b12', '#5a3a1f', '#7a5230']],
  ['#cf9a70', ['#1d1511', '#3b2616', '#2a1b12']],
  ['#b57f55', ['#1d1511', '#17110e']],
  ['#9a6640', ['#17110e', '#1d1511']],
  ['#7b4d30', ['#120d0b', '#17110e']],
  ['#5d3a26', ['#0f0b0a']],
]

/** Numbers from 0 to 1 that depend on nothing but the id. */
export function rolls(id: string) {
  let h = 2166136261
  for (let i = 0; i < id.length; i++) h = Math.imul(h ^ id.charCodeAt(i), 16777619)
  return () => {
    h = (h + 0x6d2b79f5) | 0
    let t = Math.imul(h ^ (h >>> 15), 1 | h)
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296
  }
}

const known = new Map<string, Look>()

export function lookOf(id: string): Look {
  let look = known.get(id)
  if (look) return look
  const roll = rolls(id)
  const pick = <T>(from: readonly T[]) => from[Math.floor(roll() * from.length)]
  /** From -1 to 1, mostly near the middle. */
  const middling = () => roll() + roll() - 1
  const [skin, hairs] = pick(TONES)
  look = {
    skin, hair: pick(hairs),
    style: pick(['short', 'short', 'short', 'curly', 'curly', 'long', 'shaved']),
    beard: pick(['none', 'none', 'stubble', 'full', 'full']),
    headwear: pick(['cap', 'cap', 'cap', 'hat', 'bare']),
    height: 1 + middling() * 0.04, build: middling(), jaw: middling(), nose: middling(),
  }
  known.set(id, look)
  return look
}
