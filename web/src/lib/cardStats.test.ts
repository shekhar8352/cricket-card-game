import { styleLines } from './cardStats'

function eq(actual: unknown, expected: unknown, what: string) {
  if (JSON.stringify(actual) !== JSON.stringify(expected)) throw new Error(`${what}: expected ${JSON.stringify(expected)}, got ${JSON.stringify(actual)}`)
}

// Only bowlers and all-rounders can be given an over, so only their cards say how they bowl.
eq(styleLines({ role: 'BOWL', batHand: 'right', bowlType: 'spin' }), ['RHB', 'SPIN'], 'bowler')
eq(styleLines({ role: 'AR', batHand: 'left', bowlType: 'pace' }), ['LHB', 'PACE'], 'all-rounder')
eq(styleLines({ role: 'BAT', batHand: 'left', bowlType: 'pace' }), ['LHB'], 'batter')
eq(styleLines({ role: 'WK', batHand: 'right', bowlType: 'spin' }), ['RHB'], 'keeper')

console.log('cardStats ok')
