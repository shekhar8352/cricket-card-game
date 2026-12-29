import { shortName } from './cardStats'
import { pathName } from './paths'
import type { Approach, BowlType, FieldPlan, PitchDef, PlayerCard, Tactics } from '../types/engine'

export const PHASES = [
  { label: 'Powerplay', overs: 'Overs 1–2' },
  { label: 'Middle', overs: 'Overs 3–4' },
  { label: 'Death', overs: 'Over 5' },
] as const

/** Call names as the spec gives them; the keys are the engine's wire values. */
export const APPROACH: Record<Approach, { label: string; short: string; help: string }> = {
  defend: { label: 'Play safe', short: 'SAFE', help: 'Protects wickets. Scores off Protect the rope, stalls against Attack.' },
  balanced: { label: 'Balanced', short: 'BAL', help: 'Works the gaps against Protect the rope. No big weakness.' },
  attack: { label: 'Go big', short: 'BIG', help: 'Hunts boundaries. Cashes in against Attack, holes out against Protect the rope.' },
}

export const FIELD: Record<FieldPlan, { label: string; short: string; help: string }> = {
  defend: { label: 'Protect the rope', short: 'ROPE', help: 'Stops Go big. Gives Play safe and Balanced easy runs.' },
  balanced: { label: 'Balanced', short: 'BAL', help: 'No big strength, no big weakness.' },
  attack: { label: 'Attack', short: 'ATT', help: 'Squeezes Play safe. Gets hit over the top by Go big.' },
}

export const BALANCED_TACTICS: Tactics = {
  batApproach: ['balanced', 'balanced', 'balanced'],
  fieldPlan: ['balanced', 'balanced', 'balanced', 'balanced', 'balanced'],
}

export function phaseOf(over: number) {
  return over <= 1 ? 0 : over <= 3 ? 1 : 2
}

/** Thresholds mirror engine.MatchupWeakBelow / MatchupStrongAtLeast. */
export const MATCHUP_WEAK_BELOW = 60
export const MATCHUP_STRONG_AT_LEAST = 85

export interface ScoutLine {
  card: PlayerCard
  vsPace: number
  vsSpin: number
  notes: { text: string; tone: 'weak' | 'strong' }[]
}

/** Who among the opposition can be targeted (or should be avoided) by bowling type. */
export function scoutBatters(cards: PlayerCard[]): ScoutLine[] {
  return cards
    .filter((c) => c.role !== 'BOWL')
    .map((c) => {
      const a = c.effective ?? c.attrs
      const notes: ScoutLine['notes'] = []
      if (a.vs_pace < MATCHUP_WEAK_BELOW) notes.push({ text: 'Weak vs pace', tone: 'weak' })
      if (a.vs_spin < MATCHUP_WEAK_BELOW) notes.push({ text: 'Weak vs spin', tone: 'weak' })
      if (a.vs_pace >= MATCHUP_STRONG_AT_LEAST) notes.push({ text: 'Strong vs pace', tone: 'strong' })
      if (a.vs_spin >= MATCHUP_STRONG_AT_LEAST) notes.push({ text: 'Strong vs spin', tone: 'strong' })
      return { card: c, vsPace: a.vs_pace, vsSpin: a.vs_spin, notes }
    })
}

/** The opponents on a training path. */
export function scoutPaths(cards: PlayerCard[]) {
  const names = cards.map((c) => c.name)
  return cards.filter((c) => pathName(c.path)).map((c) => ({ who: shortName(c.name, names), path: pathName(c.path) }))
}

export function attackMix(cards: PlayerCard[]) {
  const bowlers = cards.filter((c) => c.role === 'BOWL' || c.role === 'AR')
  return {
    pace: bowlers.filter((c) => c.bowlType === 'pace').length,
    spin: bowlers.filter((c) => c.bowlType === 'spin').length,
  }
}

/** How a pitch treats a bowling type, in bowler-skill points (1st innings, then 2nd). */
export function pitchBonus(p: PitchDef, type: BowlType): { first: number; second: number } {
  if (type === 'pace') return { first: p.paceBonus, second: p.paceBonus }
  return { first: p.spinBonus, second: p.spinBonus + p.spinWearBonus }
}

/**
 * Ranks a card for a team on this pitch: its overall, plus what the surface does
 * for its type of bowling. 200 is one overall point. Mirrors engine.PickValue.
 */
export function pickValue(c: PlayerCard, p: PitchDef | undefined): number {
  const weight = c.role === 'BOWL' ? 70 : c.role === 'AR' ? 40 : 0
  const b = p ? pitchBonus(p, c.bowlType) : { first: 0, second: 0 }
  return 200 * c.overall + weight * (b.first + b.second)
}

export function pitchFit(p: PitchDef | undefined, type: BowlType): 'suits' | 'against' | null {
  if (!p) return null
  const b = pitchBonus(p, type)
  if (b.first >= 4 || b.second >= 4) return 'suits'
  if (b.first <= -3) return 'against'
  return null
}

export function tossHint(p: PitchDef | undefined): string | null {
  if (!p) return null
  if (p.spinWearBonus > 0) return `This pitch wears: spinners get +${p.spinWearBonus} more in the 2nd innings, so batting first avoids the worst of it.`
  if (p.batterBonus > 0) return 'Big totals are likely here. Chasing lets you pace the innings to the target.'
  return null
}
