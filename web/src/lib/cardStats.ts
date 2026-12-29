import type { Attributes, PlayerCard } from '../types/engine'
import { countryName } from './countries'
import { ROLE_LABEL } from './labels'
import { pathName } from './paths'
import { formText } from './ratings'

export interface CardStat {
  key: string // 3-letter label shown on the card
  label: string // full name for tooltips and screen readers
  value: number
}

type Def = [string, string, (a: Attributes) => number]

const avg = (...n: number[]) => Math.round(n.reduce((a, b) => a + b, 0) / n.length)

/** Six headline stats per role, FIFA-style. Values are effective (level-adjusted). */
const DEFS: Record<PlayerCard['role'], Def[]> = {
  BAT: [
    ['TEC', 'Technique', (a) => a.technique],
    ['POW', 'Power', (a) => a.power],
    ['TIM', 'Timing', (a) => a.timing],
    ['VPA', 'vs Pace', (a) => a.vs_pace],
    ['VSP', 'vs Spin', (a) => a.vs_spin],
    ['RUN', 'Running', (a) => a.running],
  ],
  WK: [
    ['KEE', 'Keeping', (a) => a.keeping],
    ['STU', 'Stumping', (a) => a.stumping],
    ['REF', 'Reflexes', (a) => a.reflexes],
    ['TEC', 'Technique', (a) => a.technique],
    ['POW', 'Power', (a) => a.power],
    ['TIM', 'Timing', (a) => a.timing],
  ],
  AR: [
    ['BAT', 'Batting (technique, power, timing)', (a) => avg(a.technique, a.power, a.timing)],
    ['POW', 'Power', (a) => a.power],
    ['ACC', 'Accuracy', (a) => a.accuracy],
    ['VAR', 'Variation', (a) => a.variation],
    ['WKT', 'Wicket-taking', (a) => a.wicket_taking],
    ['FLD', 'Fielding (catching, ground, throwing)', (a) => avg(a.catching, a.ground_fielding, a.throwing)],
  ],
  BOWL: [
    ['ACC', 'Accuracy', (a) => a.accuracy],
    ['VAR', 'Variation', (a) => a.variation],
    ['WKT', 'Wicket-taking', (a) => a.wicket_taking],
    ['MOV', 'Movement', (a) => a.movement],
    ['DTH', 'Death bowling', (a) => a.death_bowling],
    ['FLD', 'Fielding (catching, ground, throwing)', (a) => avg(a.catching, a.ground_fielding, a.throwing)],
  ],
}

export function cardStats(card: PlayerCard): CardStat[] {
  const a = card.effective ?? card.attrs
  return DEFS[card.role].map(([key, label, fn]) => ({ key, label, value: fn(a) }))
}

/** The card's rarity in words. A retired legend can only be earned, so it says so. */
export const rarityName = (card: Pick<PlayerCard, 'rarity' | 'retired'>) => (card.retired ? 'Retired legend' : card.rarity)

/** The whole card in words, for screen readers. */
export function cardLabel(card: PlayerCard) {
  return `${card.name}, ${countryName(card.country)}, ${ROLE_LABEL[card.role]}, overall ${card.overall}, ${rarityName(card)}, level ${card.level}${pathName(card.path) && `, ${pathName(card.path)} path`}${card.fullyTrained ? ', Fully Trained' : ''}. ` +
    (card.form ? `${formText(card.form)}. ` : '') +
    cardStats(card).map((st) => `${st.label} ${st.value}`).join(', ')
}

/** Cards with the same key look the same, so the collection shows them once. One that has played has its own rating. */
export const copyKey = (c: PlayerCard) => (c.form ? c.id : [c.playerId, c.rarity, c.level, c.path ?? '', c.keptSeason ?? 0].join('-'))

export const ROLE_SHORT: Record<PlayerCard['role'], string> = { BAT: 'BAT', WK: 'WK', AR: 'AR', BOWL: 'BWL' }

/** The hand they bat with, and how they bowl if they ever do: batters and keepers are never given an over. */
export function styleLines(card: Pick<PlayerCard, 'role' | 'batHand' | 'bowlType'>): string[] {
  const hand = card.batHand === 'left' ? 'LHB' : 'RHB'
  return card.role === 'BOWL' || card.role === 'AR' ? [hand, card.bowlType.toUpperCase()] : [hand]
}

/** Each letter's width at font size 1, in the bold capitals names are printed in. */
const LETTERS: Record<string, number> = {
  A: 0.493, B: 0.468, C: 0.464, D: 0.474, E: 0.438, F: 0.421, G: 0.467, H: 0.48, I: 0.23, J: 0.452, K: 0.491, L: 0.426, M: 0.548,
  N: 0.514, O: 0.473, P: 0.465, Q: 0.461, R: 0.471, S: 0.444, T: 0.468, U: 0.479, V: 0.488, W: 0.689, X: 0.475, Y: 0.474, Z: 0.412,
  ' ': 0.19, "'": 0.17, '-': 0.297,
}
/** The card is 16em wide, with 0.8em kept clear on each side of the name. */
const NAME_ROOM = 14.4

/** The font size for a name, in the card's em: its usual size, or smaller if it would not fit. */
export function nameSize(name: string, usual: number) {
  const wide = [...name.toUpperCase()].reduce((sum, c) => sum + (LETTERS[c] ?? 0.5), 0)
  return Math.min(usual, Math.floor((NAME_ROOM / wide) * 100) / 100)
}

/** A name for a small space: the surname, with the initial when someone else in `among` shares it, or in full if they share that too. */
export function shortName(name: string, among: string[]) {
  const surname = (n: string) => n.split(' ').at(-1)!
  const same = among.filter((n) => n !== name && surname(n) === surname(name))
  if (!same.length) return surname(name)
  return same.some((n) => n[0] === name[0]) ? name : `${name[0]}. ${surname(name)}`
}
