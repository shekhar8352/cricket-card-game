import { capOf } from './training'
import type { PlayerCard as Card, Rarity, Role, SeasonState } from '../types/engine'

/**
 * Client-side mirror of the server's rules for the 14 cards a player takes into
 * a season (internal/season/squad.go). The server still checks every choice.
 */
export const SQUAD_SIZE = 14

/** Season dates in the player's own time zone and way of writing them. */
export const day = (at: string) => new Date(at).toLocaleDateString(undefined, { day: 'numeric', month: 'long' })
export const weekday = (at: string) => new Date(at).toLocaleDateString(undefined, { weekday: 'long', day: 'numeric', month: 'long' })
export const moment = (at: string) => new Date(at).toLocaleString(undefined, { day: 'numeric', month: 'long', hour: 'numeric', minute: '2-digit' })

/** A weekly limit in words. No card goes past level 10, so there each card's own maximum counts. */
export const levelWords = (limit: number) => (limit >= 10 ? 'their own maximum' : `level ${limit}`)

/** What a player has to do to join the season's leaderboard, or null if they are on it. */
export function joinBoard({ now, owes, placement }: SeasonState): string | null {
  if (!now) return null
  if (owes) return 'Choose your 14 and play 5 placement matches to join.'
  if (!placement) return null
  const left = placement.of - placement.played
  if (left === placement.of) return `Play your ${left} placement matches to join.`
  return `Play ${left} more placement ${left === 1 ? 'match' : 'matches'} to join.`
}

/** Places for each role, and how many a team of seven needs. */
const ROLES: { role: Role; total: number; need: number; one: string }[] = [
  { role: 'BAT', total: 5, need: 3, one: 'batter' },
  { role: 'WK', total: 2, need: 1, one: 'keeper' },
  { role: 'AR', total: 3, need: 1, one: 'all-rounder' },
  { role: 'BOWL', total: 4, need: 2, one: 'bowler' },
]

/** Places for each rarity, highest first. A lower rarity can take a higher one's place. */
const RARITIES: { rarity: Rarity; total: number }[] = [
  { rarity: 'Legend', total: 2 },
  { rarity: 'Gold', total: 6 },
  { rarity: 'Silver', total: 4 },
  { rarity: 'Bronze', total: 2 },
]
const rank = (r: Rarity) => RARITIES.findIndex((x) => x.rarity === r)

const count = (cards: Card[], role: Role) => cards.filter((c) => c.role === role).length

type Problem = { kind: 'copy'; card: Card } | { kind: 'role'; total: number; one: string } | { kind: 'rarity'; total: number; upto: string }

/** The first limit these cards break, or null. */
function broken(cards: Card[]): Problem | null {
  const seen = new Set<string>()
  for (const c of cards) {
    if (seen.has(c.playerId)) return { kind: 'copy', card: c }
    seen.add(c.playerId)
  }
  for (const r of ROLES) if (count(cards, r.role) > r.total) return { kind: 'role', total: r.total, one: r.one }
  let total = 0
  for (let i = 0; i < RARITIES.length - 1; i++) {
    total += RARITIES[i].total
    if (cards.filter((c) => rank(c.rarity) <= i).length > total) {
      const names = RARITIES.slice(0, i + 1).map((x) => x.rarity)
      return { kind: 'rarity', total, upto: names.length < 3 ? names.join(' and ') : `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}` }
    }
  }
  return null
}

const upper = (s: string) => s[0].toUpperCase() + s.slice(1)

/** Why a card can't join the chosen ones, or null if it can. */
export function whyNot(card: Card, chosen: Card[]): string | null {
  const p = broken([...chosen, card])
  if (!p) return null
  if (p.kind === 'copy') return 'Another copy is in your 14'
  return p.kind === 'role' ? `${upper(p.one)} places are full` : `${p.upto} places are full`
}

/** A card's rating once it is back at level 1 (engine.Overall). */
export function ratingAtLevelOne({ role, attrs: a }: Card) {
  const mix = (...parts: [number, number][]) => Math.floor(parts.reduce((sum, [skill, share]) => sum + skill * share, 0) / 100)
  const rating = {
    BAT: () => mix([a.technique, 25], [a.power, 20], [a.timing, 15], [a.vs_pace, 10], [a.vs_spin, 10], [a.temperament, 10], [a.running, 10]),
    WK: () => mix(
      [mix([a.technique, 30], [a.power, 20], [a.timing, 20], [a.temperament, 15], [a.running, 15]), 55],
      [mix([a.keeping, 50], [a.stumping, 30], [a.reflexes, 20]), 45],
    ),
    AR: () => mix(
      [mix([a.technique, 35], [a.power, 25], [a.timing, 20], [a.vs_pace, 10], [a.vs_spin, 10]), 50],
      [mix([a.accuracy, 30], [a.variation, 25], [a.wicket_taking, 30], [a.movement, 15]), 50],
    ),
    BOWL: () => mix([a.accuracy, 25], [a.variation, 20], [a.wicket_taking, 25], [a.movement, 15], [a.death_bowling, 15]),
  }[role]()
  return Math.min(99, Math.max(1, rating))
}

/** Best first, by what a card is worth after the reset: its rating at level 1, how far it can train, then a badge that can't be earned again. */
export function byWorth(a: Card, b: Card) {
  return ratingAtLevelOne(b) - ratingAtLevelOne(a) || capOf(b) - capOf(a) || Number(!!b.fullyTrained) - Number(!!a.fullyTrained) || (b.captainRep ?? 0) - (a.captainRep ?? 0) || (a.id < b.id ? -1 : 1)
}

/** The best card there is still a place for, or null. */
export function roomFor(all: Card[], chosen: Card[]): Card | null {
  const inside = new Set(chosen.map((c) => c.id))
  let best: Card | null = null
  for (const c of all) {
    if (!inside.has(c.id) && !broken([...chosen, c]) && (!best || byWorth(c, best) < 0)) best = c
  }
  return best
}

/** What is wrong with taking the chosen cards into a season, or null. The words are the server's. */
export function check(all: Card[], chosen: Card[]): string | null {
  const p = broken(chosen)
  if (p?.kind === 'copy') return `${p.card.name} is in your 14 twice. Keep each cricketer once`
  if (p?.kind === 'role') return `You can keep at most ${p.total} ${p.one}s`
  if (p) return `You can keep at most ${p.total} ${p.upto} cards`
  const short = ROLES.find((r) => count(chosen, r.role) < r.need)
  if (short) return `Keep at least ${short.need} ${short.one}${short.need === 1 ? '' : 's'}, so you can field a team`
  const room = roomFor(all, chosen)
  return room && `You still have room for ${room.name}`
}

/**
 * The places by role and rarity, and the cards in them. A card sits in its own
 * rarity's place while there is one, then in a higher one's.
 */
export function places(chosen: Card[]) {
  const rarities = RARITIES.map((r) => ({ ...r, cards: [] as Card[] }))
  for (const c of chosen.slice().sort((a, b) => rank(a.rarity) - rank(b.rarity) || byWorth(a, b))) {
    for (let i = rank(c.rarity); i >= 0; i--) {
      if (rarities[i].cards.length < rarities[i].total) {
        rarities[i].cards.push(c)
        break
      }
    }
  }
  return { rarities, roles: ROLES.map(({ role, total }) => ({ role, total, filled: count(chosen, role) })) }
}

/** The cards that go if these are kept: Legends first, then Golds, the highest rated first in each. */
export function lost(all: Card[], chosen: Card[]): Card[] {
  const inside = new Set(chosen.map((c) => c.id))
  return all.filter((c) => !inside.has(c.id)).sort((a, b) => rank(a.rarity) - rank(b.rarity) || b.overall - a.overall || byWorth(a, b))
}

/** Card ids: the chosen ones, and those among them that stay trained. */
export interface Picks { cards: string[]; keep: string[] }

/** The picks that still stand after the player's cards have changed. */
export function stillOwned(picks: Picks, all: Card[]): Picks {
  const owned = new Set(all.map((c) => c.id))
  const cards = picks.cards.filter((id) => owned.has(id))
  return { cards, keep: picks.keep.filter((id) => cards.includes(id)) }
}

/** A card taken out of the 14, or put in. Its place to stay trained waits for it, so that a slip costs nothing. */
export function toggled(picks: Picks, id: string): Picks {
  return { ...picks, cards: picks.cards.includes(id) ? picks.cards.filter((x) => x !== id) : [...picks.cards, id] }
}

/** Gives the place to stay trained for these roles to a card, or to no one with ''. */
export function stayTrained(picks: Picks, all: Card[], roles: Role[], id: string): Picks {
  const same = new Set(all.filter((c) => roles.includes(c.role)).map((c) => c.id))
  return { ...picks, keep: [...picks.keep.filter((x) => !same.has(x)), id].filter(Boolean) }
}

/** The places to stay trained. */
export const STAYS: { one: string; roles: Role[] }[] = [
  { one: 'batter or keeper', roles: ['BAT', 'WK'] },
  { one: 'bowler or all-rounder', roles: ['BOWL', 'AR'] },
]

/** The places to stay trained that are empty although one of the 14 could have them. */
export function unfilledStays(chosen: Card[], keep: string[], barred: string[]): string[] {
  return STAYS.filter(({ roles }) => {
    const able = chosen.filter((c) => roles.includes(c.role))
    return !able.some((c) => keep.includes(c.id)) && able.some((c) => !barred.includes(c.id))
  }).map((s) => s.one)
}
