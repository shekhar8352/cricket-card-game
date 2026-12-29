import { capOf, grown, type Progression } from './training'
import type { Attributes, PathDef, PlayerCard as Card, Role } from '../types/engine'

export type { PathDef }

/** Client-side mirror of how levels and training paths raise skills (engine.applyLevel). */

const SKILL_NAME: Partial<Record<keyof Attributes, string>> = {
  technique: 'Technique', power: 'Power', timing: 'Timing', vs_pace: 'vs Pace', vs_spin: 'vs Spin', temperament: 'Temperament', running: 'Running',
  keeping: 'Keeping', stumping: 'Stumping', reflexes: 'Reflexes',
  accuracy: 'Accuracy', variation: 'Variation', wicket_taking: 'Wicket-taking', movement: 'Movement', death_bowling: 'Death bowling',
}

/** Skills that rise with a card's level, per role. */
const LEVEL_SKILLS: Record<Role, (keyof Attributes)[]> = {
  BAT: ['technique', 'power', 'timing', 'vs_pace', 'vs_spin', 'temperament', 'running'],
  WK: ['technique', 'power', 'timing', 'temperament', 'keeping', 'stumping', 'reflexes'],
  AR: ['technique', 'power', 'accuracy', 'variation', 'wicket_taking'],
  BOWL: ['accuracy', 'variation', 'wicket_taking', 'movement', 'death_bowling'],
}

/**
 * Each path's name and its short name for small cards, by PathDef.id. Fixed here
 * so a card can say its path before the rules load; the ids mean the same in every role.
 */
const NAMES: Record<string, [name: string, short: string]> = {
  power: ['Power hitter', 'PWR'], technician: ['Technician', 'TEC'], pace: ['Matchup: pace', 'PACE'], spin: ['Matchup: spin', 'SPIN'],
  gloves: ['Gloves', 'GLV'],
  batting: ['Batting', 'BAT'], bowling: ['Bowling', 'BOWL'],
  wicket: ['Wicket-taker', 'WKT'], control: ['Control', 'CTL'], death: ['Death overs', 'DTH'],
}
export const pathName = (id?: string) => NAMES[id ?? '']?.[0] ?? ''
export const pathShort = (id?: string) => NAMES[id ?? '']?.[1] ?? ''

/** The training paths a role can take. Empty until the rules load. */
export const pathsFor = (role: Role, p?: Progression) => (p?.paths ?? []).filter((x) => x.role === role)

const find = (role: Role, id: string | undefined, p?: Progression) => pathsFor(role, p).find((x) => x.id === id)

/** The path a card is on, if it has picked one. */
export const pathOf = (c: Card, p?: Progression) => find(c.role, c.path, p)

/** A path's main skills in words. */
export const skillNames = (path: PathDef) => path.skills.map((k) => SKILL_NAME[k] ?? k).join(', ')

/** Every skill that training raises, as it would be at `level` on a path. No path, or one of another role, grows evenly. */
export function skillsAt(c: Card, level: number, pathId?: string, p?: Progression) {
  const path = find(c.role, pathId, p)
  const cap = capOf(c, p)
  return LEVEL_SKILLS[c.role].map((key) => {
    const main = !!path?.skills.includes(key)
    const share = path ? (main ? path.main : path.other) : p?.growthShare
    return { key, name: SKILL_NAME[key] ?? key, value: grown(c.attrs[key], level, cap, share), main }
  })
}

/**
 * The skills that differ between a card now and at level `to` on a path. Picking
 * a first path re-spreads the levels a card already has, so some can drop.
 */
export function skillChanges(c: Card, to: number, p?: Progression, pathId = c.path) {
  const now = skillsAt(c, c.level, c.path, p)
  return skillsAt(c, to, pathId, p)
    .map((s, i) => ({ name: s.name, from: now[i].value, to: s.value, main: s.main }))
    .filter((s) => s.to !== s.from)
}
