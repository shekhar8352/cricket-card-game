import { bestTeam } from './plan'
import type { EngineModel, PlayerCard as Card, Rarity, Role } from '../types/engine'

/**
 * Client-side mirror of the server's training rules (cards.ApplyXP,
 * cards.XPForSacrifice): lets the page preview a session instantly and pick
 * sacrifices for the player. The server still validates and applies.
 */
export type Progression = EngineModel['progression']

const RARITY_RANK: Record<Rarity, number> = { Bronze: 0, Silver: 1, Gold: 2, Legend: 3 }

/** A skill at a level: training closes `share`% of the gap to 99 by the level cap (engine.GrownBy). */
export function grown(v: number, level: number, cap: number, share = 40) {
  const l = Math.min(Math.max(level, 1), cap)
  if (l === 1) return v
  const d = 100 * (cap - 1)
  return v + Math.floor((2 * (99 - v) * share * (l - 1) + d) / (2 * d))
}

export const capOf = (c: Card, p?: Progression) => c.levelCap ?? p?.levelCaps[c.rarity] ?? 5
/** The level a card can reach now: its cap, or less in a season's first weeks. */
export const limitOf = (c: Card, p?: Progression) => Math.min(capOf(c, p), c.levelLimit ?? capOf(c, p))
/** At this week's limit, with levels still to come: more XP is saved on the card. */
export const isHeld = (c: Card, p?: Progression) => c.level >= limitOf(c, p) && c.level < capOf(c, p)
const perLevel = (p?: Progression) => p?.xpPerLevel ?? 80
export const xpToNext = (level: number, p?: Progression) => level * perLevel(p)

/** XP a card gives when sacrificed: its overall rating on a steep curve, times how well its role suits the target. */
export function sacrificeXP(overall: number, from: Role, to: Role, samePlayer: boolean, p?: Progression) {
  const r = p?.sacrificeXP
  if (!r) return 0
  const mult = samePlayer ? r.sameMult : (r.affinity[from]?.[to] ?? 1)
  return Math.max(r.min, Math.round(r.base * Math.pow(r.growth, overall - r.from) * mult))
}

export const sacXP = (c: Card, target: Card, p?: Progression) => sacrificeXP(c.overall, c.role, target.role, c.playerId === target.playerId, p)

/** Role fit between a sacrificed card and the target: 'same' | 'related' | 'off'. */
export function roleFit(c: Card, target: Card): 'same' | 'related' | 'off' {
  if (c.role === target.role) return 'same'
  const rel = (a: Role, b: Role) => (a === 'BAT' && b === 'WK') || (a === 'AR' && (b === 'BAT' || b === 'BOWL'))
  return rel(c.role, target.role) || rel(target.role, c.role) ? 'related' : 'off'
}

/** XP still needed for `target` to reach level `goal` (capped). */
export function xpNeeded(target: Card, goal: number, p?: Progression) {
  const to = Math.min(goal, capOf(target, p))
  let need = -target.xp
  for (let l = target.level; l < to; l++) need += xpToNext(l, p)
  return Math.max(0, need)
}

/** How much more XP a card can use before its level cap (cards.XPToCap). */
export const xpToCap = (target: Card, p?: Progression) => xpNeeded(target, capOf(target, p), p)

/**
 * Training XP to choose for one more level than the session reaches now, with
 * `cardGain` from sacrificed cards and `chosen` training XP. Null at the limit.
 */
export function nextLevelXP(target: Card, cardGain: number, chosen: number, p?: Progression) {
  const now = applyXP(target, cardGain + chosen, p)
  return now.level >= now.limit ? null : xpNeeded(target, now.level + 1, p) - cardGain
}

/** The XP slider moves in tens. Its last step can be smaller, so all of `max` can be spent. */
export const sliderSteps = (max: number) => Math.ceil(max / 10)
export const stepXP = (step: number, max: number) => Math.min(step * 10, max)

export function applyXP(target: Card, gain: number, p?: Progression) {
  const cap = capOf(target, p)
  const limit = limitOf(target, p)
  let level = target.level
  let xp = target.xp + gain
  while (level < limit && xp >= xpToNext(level, p)) {
    xp -= xpToNext(level, p)
    level++
  }
  // Past the limit, XP is kept while the card can still use it one day.
  const wasted = Math.max(0, xp - xpNeeded({ ...target, level, xp: 0 }, cap, p))
  return { level, xp: xp - wasted, wasted, toNext: xpToNext(level, p), cap, limit }
}

/** Cards worth keeping: never picked automatically, and flagged on confirm. `planned` is the 14 being chosen for a season. */
export const isPrecious = (c: Card, planned?: Set<string>) => !!planned?.has(c.id) || c.rarity === 'Gold' || c.rarity === 'Legend' || c.level > 1 || (c.form?.avg ?? 0) >= 7

/** Cards quick picks must leave alone: the saved team or, without one, the best seven a player could field. */
export function teamCards(all: Card[], inSquad: Set<string>): Set<string> {
  return inSquad.size > 0 ? inSquad : new Set(bestTeam(all, (a, b) => b.overall - a.overall).map((c) => c.id))
}

/** Spare cards quick picks could use on a target: not itself, not needed for the team, not precious. */
export function sparePool(all: Card[], target: Card, team: Set<string>, planned?: Set<string>) {
  return all.filter((c) => c.id !== target.id && !team.has(c.id) && !isPrecious(c, planned))
}

const FIT_RANK = { same: 0, related: 1, off: 2 }

/** Best fuel first: copies of the target, then cards of a matching role, then the cheapest to lose (low rarity, level, overall). */
export function byFodderValue(target: Card) {
  return (a: Card, b: Card) =>
    Number(b.playerId === target.playerId) - Number(a.playerId === target.playerId) ||
    FIT_RANK[roleFit(a, target)] - FIT_RANK[roleFit(b, target)] ||
    RARITY_RANK[a.rarity] - RARITY_RANK[b.rarity] ||
    a.level - b.level ||
    a.overall - b.overall
}

/**
 * Picks spare cards to reach `goal` level with as few cards and as little
 * wasted XP as it can. `pool` should already exclude squad and precious cards.
 */
export function smartPick(target: Card, pool: Card[], goal: number, p?: Progression) {
  const need = xpNeeded(target, goal, p)
  const max = p?.maxSacrifices ?? 20
  if (need <= 0) return []
  const sorted = pool.slice().sort(byFodderValue(target))
  const picked: Card[] = []
  let sum = 0
  for (const c of sorted) {
    if (sum >= need || picked.length >= max) break
    picked.push(c)
    sum += sacXP(c, target, p)
  }
  // Hit the card limit first? Spend the slots on the biggest XP instead.
  if (sum < need && picked.length >= max) {
    picked.splice(0, picked.length, ...sorted.slice().sort((a, b) => sacXP(b, target, p) - sacXP(a, target, p) || byFodderValue(target)(a, b)).slice(0, max))
    sum = picked.reduce((s, c) => s + sacXP(c, target, p), 0)
  }
  // Drop any card the goal can do without, biggest first, to cut waste.
  for (const c of picked.slice().sort((a, b) => sacXP(b, target, p) - sacXP(a, target, p))) {
    const x = sacXP(c, target, p)
    if (sum - x >= need) {
      picked.splice(picked.indexOf(c), 1)
      sum -= x
    }
  }
  return picked.map((c) => c.id)
}

/** The card list with one card replaced by the server's copy. That copy has no match form, so the old one stays. */
export function withCard(cards: Card[] | undefined, saved: Card): Card[] | undefined {
  return cards?.map((c) => (c.id === saved.id ? { ...c, ...saved } : c))
}
