import { cardLabel, copyKey, nameSize, shortName, styleLines } from './cardStats'
import type { Attributes, PlayerCard } from '../types/engine'

function eq(actual: unknown, expected: unknown, what: string) {
  if (JSON.stringify(actual) !== JSON.stringify(expected)) throw new Error(`${what}: expected ${JSON.stringify(expected)}, got ${JSON.stringify(actual)}`)
}

// Only bowlers and all-rounders can be given an over, so only their cards say how they bowl.
eq(styleLines({ role: 'BOWL', batHand: 'right', bowlType: 'spin' }), ['RHB', 'SPIN'], 'bowler')
eq(styleLines({ role: 'AR', batHand: 'left', bowlType: 'pace' }), ['LHB', 'PACE'], 'all-rounder')
eq(styleLines({ role: 'BAT', batHand: 'left', bowlType: 'pace' }), ['LHB'], 'batter')
eq(styleLines({ role: 'WK', batHand: 'right', bowlType: 'spin' }), ['RHB'], 'keeper')

// What a screen reader says for a card. The Fully Trained star is drawn only, so it has to be said too.
const batter: PlayerCard = {
  id: 'b', playerId: 'b', name: 'Test Batter', country: 'IND', role: 'BAT', batHand: 'right', bowlType: 'pace', rarity: 'Gold', level: 9, xp: 0, overall: 90, traits: [],
  attrs: { technique: 91, power: 92, timing: 93, vs_pace: 94, vs_spin: 95, running: 96 } as Attributes,
}
const said = 'Technique 91, Power 92, Timing 93, vs Pace 94, vs Spin 95, Running 96'
eq(cardLabel(batter), `Test Batter, India, Batter, overall 90, Gold, level 9. ${said}`, 'card')
eq(cardLabel({ ...batter, fullyTrained: true }), `Test Batter, India, Batter, overall 90, Gold, level 9, Fully Trained. ${said}`, 'card with the badge')

eq(cardLabel({ ...batter, path: 'spin' }), `Test Batter, India, Batter, overall 90, Gold, level 9, Matchup: spin path. ${said}`, 'card on a path')
eq(cardLabel({ ...batter, role: 'BOWL', path: 'death' }).includes('level 9, Death overs path.'), true, 'bowler on a path')
eq(cardLabel({ ...batter, path: '' }), cardLabel(batter), 'no path is not mentioned')
eq(cardLabel({ ...batter, rarity: 'Legend', retired: true }), `Test Batter, India, Batter, overall 90, Retired legend, level 9. ${said}`, 'retired legend')
eq(cardLabel({ ...batter, retired: false }), cardLabel(batter), 'any other card')

// The collection shows copies that look the same once. A different path is a different card.
eq(copyKey(batter), copyKey({ ...batter, id: 'other', path: '' }), 'two copies')
eq(copyKey(batter) === copyKey({ ...batter, path: 'spin' }), false, 'copies on different paths')
eq(copyKey(batter) === copyKey({ ...batter, level: 8 }), false, 'copies at different levels')
eq(copyKey(batter) === copyKey({ ...batter, keptSeason: 1 }), false, 'a copy that stayed trained in a season')

// Long names are set smaller so they fit the card, instead of being cut short.
eq(nameSize('Virat Kohli', 1.75), 1.75, 'a name that fits keeps its size')
eq(nameSize('Kohli', 2.5), 2.5, 'a surname that fits keeps its size')
// Name, usual size, and how wide it is at font size 1, measured in the browser with the card's font.
const WIDTHS: [string, number, number][] = [
  ['Vaibhav Sooryavanshi', 1.75, 8.376], ['Sadeera Samarawickrama', 1.75, 10.133], ['Najmul Hossain Shanto', 1.75, 9.211],
  ['Angkrish Raghuvanshi', 1.75, 8.707], ['Lhuan-dre Pretorius', 1.75, 8.203], ["William O'Rourke", 1.75, 6.697],
  ['Samarawickrama', 2.5, 6.7], ['Naveen-ul-Haq', 2.5, 5.769], ['Sooryavanshi', 2.5, 5.207],
]
for (const [name, size, wide] of WIDTHS) {
  const at = nameSize(name, size)
  if (at * wide > 14.4) throw new Error(`${name} is ${(at * wide).toFixed(2)} wide, and the card has room for 14.4`)
  // Pairs like AV sit closer than their letters' own widths add up to, so a little room is left over.
  if (at < size && at * wide < 13.4) throw new Error(`${name} is smaller than it has to be: ${at}`)
}

// Where only a surname fits, cricketers who share one must still be told apart.
const attack = ['Alzarri Joseph', 'Shamar Joseph', 'Mustafizur Rahman', 'Mujeeb Ur Rahman', 'Jasprit Bumrah']
eq(shortName('Jasprit Bumrah', attack), 'Bumrah', 'the only one with the surname')
eq(shortName('Alzarri Joseph', attack), 'A. Joseph', 'a shared surname')
eq(shortName('Shamar Joseph', attack), 'S. Joseph', 'the other one')
eq(shortName('Mustafizur Rahman', attack), 'Mustafizur Rahman', 'a shared surname and initial')
eq(shortName('Shamar Joseph', ['Shamar Joseph', 'Shamar Joseph']), 'Joseph', 'two copies of one cricketer')

console.log('cardStats ok')
