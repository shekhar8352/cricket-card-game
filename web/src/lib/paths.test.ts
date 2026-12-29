import { pathName, pathOf, pathShort, pathsFor, skillChanges, skillNames, skillsAt, type PathDef } from './paths'
import { scoutPaths } from './strategy'
import type { Progression } from './training'
import type { Attributes, PlayerCard, Rarity, Role } from '../types/engine'

function eq(actual: unknown, expected: unknown, what: string) {
  if (JSON.stringify(actual) !== JSON.stringify(expected)) throw new Error(`${what}: expected ${JSON.stringify(expected)}, got ${JSON.stringify(actual)}`)
}
const CAPS = { Bronze: 5, Silver: 7, Gold: 9, Legend: 10 }
function card(role: Role, rarity: Rarity, level: number, attrs: Partial<Attributes>, path = ''): PlayerCard {
  return {
    id: 'c', playerId: 'c', name: 'c', country: 'IND', role, batHand: 'right', bowlType: 'pace', rarity, level, xp: 0,
    levelCap: CAPS[rarity], attrs: attrs as Attributes, overall: 80, traits: [], path,
  }
}
const def = (role: Role, id: string, skills: (keyof Attributes)[], main: number, other: number): PathDef => ({ role, id, name: id, blurb: '', skills, main, other })
const p = {
  growthShare: 40, levelCaps: CAPS,
  paths: [def('BAT', 'power', ['power', 'timing'], 72, 27), def('BAT', 'spin', ['vs_spin'], 90, 38), def('WK', 'power', ['power', 'timing'], 72, 27), def('BOWL', 'death', ['death_bowling'], 80, 38)],
} as unknown as Progression

const all79 = { technique: 79, power: 79, timing: 79, vs_pace: 79, vs_spin: 79, temperament: 79, running: 79, accuracy: 79 }
const at = (c: PlayerCard, level: number, path: string, key: string) => skillsAt(c, level, path, p).find((s) => s.key === key)?.value

// The same case as the server's TestPathRaisesMainSkills: both sides must agree.
const kohli = card('BAT', 'Legend', 10, all79)
eq([at(kohli, 10, '', 'vs_spin'), at(kohli, 10, '', 'technique')], [87, 87], 'no path')
eq([at(kohli, 10, 'spin', 'vs_spin'), at(kohli, 10, 'spin', 'technique')], [97, 87], 'spin path')
eq(at(kohli, 10, 'spin', 'accuracy'), undefined, 'only the skills this role trains')
eq(skillsAt(kohli, 10, 'spin', p).filter((s) => s.main).map((s) => s.name), ['vs Spin'], 'main skills are marked')

// Another role's path or an unknown one counts as none.
for (const id of ['death', 'nonsense']) eq(skillsAt(kohli, 10, id, p), skillsAt(kohli, 10, '', p), `path ${id}`)
for (const id of ['power', 'spin']) eq(skillsAt(kohli, 1, id, p).map((s) => s.value), skillsAt(kohli, 1, '', p).map((s) => s.value), `level 1 on ${id}`)

eq(pathsFor('BAT', p).map((x) => x.id), ['power', 'spin'], 'a batter’s paths')
eq(pathsFor('BAT', undefined), [], 'before the rules load')
eq(pathOf({ ...kohli, path: 'power' }, p)?.role, 'BAT', 'the batter’s Power hitter, not the keeper’s')
eq([pathOf(kohli, p), pathOf({ ...kohli, path: 'death' }, p)], [undefined, undefined], 'no path')
eq(skillNames(p.paths![0]), 'Power, Timing', 'main skills in words')

// What training to a level changes.
const bowler = card('BOWL', 'Legend', 1, { accuracy: 80, variation: 82, wicket_taking: 99, movement: 79, death_bowling: 80, technique: 20 })
const short = (l: ReturnType<typeof skillChanges>) => l.map((s) => [s.name, s.from, s.to])
eq(short(skillChanges(bowler, 10, p)), [['Accuracy', 80, 88], ['Variation', 82, 89], ['Movement', 79, 87], ['Death bowling', 80, 88]], 'a Legend bowler fully trained')
eq(short(skillChanges({ ...bowler, level: 5 }, 10, p))[0], ['Accuracy', 83, 88], 'from the current level')
const best = { accuracy: 95, variation: 95, wicket_taking: 95, movement: 95, death_bowling: 95 }
eq(skillChanges(card('BOWL', 'Legend', 1, best), 2, p), [], 'a level can change nothing')
eq(short(skillChanges({ ...bowler, path: 'death' }, 10, p)).at(-1), ['Death bowling', 80, 95], 'a card on a path keeps to it')

// Picking a path re-spreads the levels a card has, so skills can drop. That must show.
const trained = card('BAT', 'Legend', 10, all79)
eq(short(skillChanges(trained, 10, p, 'power')), [
  ['Technique', 87, 84], ['Power', 87, 93], ['Timing', 87, 93], ['vs Pace', 87, 84], ['vs Spin', 87, 84], ['Temperament', 87, 84], ['Running', 87, 84],
], 'picking Power hitter on a trained card')
// Short names for small cards. A path this page doesn't know yet shows nothing.
const SHORT = { power: 'PWR', technician: 'TEC', pace: 'PACE', spin: 'SPIN', gloves: 'GLV', batting: 'BAT', bowling: 'BOWL', wicket: 'WKT', control: 'CTL', death: 'DTH' }
for (const [id, short] of Object.entries(SHORT)) eq(pathShort(id), short, `short name of ${id}`)
eq([pathShort(''), pathShort(undefined), pathShort('nonsense')], ['', '', ''], 'no short name')
eq([pathName('death'), pathName('spin'), pathName(''), pathName('nonsense')], ['Death overs', 'Matchup: spin', '', ''], 'full names')

// The scouting report names the cards on a path, and tells shared surnames apart.
const opp = (name: string, path = '') => ({ ...card('BOWL', 'Gold', 5, {}, path), name })
eq(scoutPaths([opp('Jasprit Bumrah', 'death'), opp('Alzarri Joseph', 'control'), opp('Shamar Joseph'), opp('Reece Topley', 'nonsense')]),
  [{ who: 'Bumrah', path: 'Death overs' }, { who: 'A. Joseph', path: 'Control' }], 'opponents on a path')
eq(scoutPaths([opp('Shamar Joseph')]), [], 'no opponent on a path')
console.log('paths ok')
