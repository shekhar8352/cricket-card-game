import { cardLabel, styleLines } from './cardStats'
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

console.log('cardStats ok')
