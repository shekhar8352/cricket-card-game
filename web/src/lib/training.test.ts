import { grown, nextLevelXP, skillRises, sliderSteps, stepXP, xpToCap } from './training'
import type { Attributes, PlayerCard, Rarity, Role } from '../types/engine'

function eq(actual: unknown, expected: unknown, what: string) {
  if (JSON.stringify(actual) !== JSON.stringify(expected)) throw new Error(`${what}: expected ${JSON.stringify(expected)}, got ${JSON.stringify(actual)}`)
}
function card(rarity: Rarity, level: number, xp: number, attrs: Partial<Attributes> = {}, role: Role = 'BOWL'): PlayerCard {
  return {
    id: 'c', playerId: 'c', name: 'c', country: 'IND', role, batHand: 'right', bowlType: 'pace', rarity, level, xp,
    levelCap: { Bronze: 5, Silver: 7, Gold: 9, Legend: 10 }[rarity], attrs: attrs as Attributes, overall: 80, traits: [],
  }
}

// The same cases as the server's TestGrown: both sides must agree.
for (const [v, level, cap, want] of [
  [80, 1, 10, 80], [80, 5, 10, 83], [80, 10, 10, 88], [91, 10, 10, 94], [70, 5, 5, 82], [70, 9, 5, 82], [99, 10, 10, 99], [80, 0, 10, 80],
]) eq(grown(v, level, cap), want, `grown(${v}, ${level}, ${cap})`)

eq(xpToCap(card('Gold', 1, 0)), 2880, 'a new Gold card')
eq(xpToCap(card('Bronze', 4, 300)), 20, 'a nearly full Bronze card')
eq(xpToCap(card('Bronze', 5, 0)), 0, 'a full Bronze card')

// The slider moves in tens, and its last step reaches the exact limit.
eq([sliderSteps(150), sliderSteps(137), sliderSteps(7), sliderSteps(0)], [15, 14, 1, 0], 'slider steps')
eq([stepXP(0, 137), stepXP(13, 137), stepXP(14, 137), stepXP(99, 137)], [0, 130, 137, 137], 'XP at a step')

// XP to add for one more level, on top of what is already chosen.
const gold = card('Gold', 1, 30)
eq(nextLevelXP(gold, 0, 0), 50, 'level 2 from 30/80')
eq(nextLevelXP(gold, 20, 0), 30, 'chosen cards count first')
eq(nextLevelXP(gold, 0, 50), 210, 'tapping again goes for level 3')
eq(nextLevelXP(card('Bronze', 4, 300), 0, 20), null, 'nothing above the limit')

// Only skills that rise are listed, with the card's own numbers.
const bowler = card('Legend', 1, 0, { accuracy: 80, variation: 82, wicket_taking: 99, movement: 79, death_bowling: 80, technique: 20 })
eq(skillRises(bowler, 10), [
  { name: 'Accuracy', from: 80, to: 88 }, { name: 'Variation', from: 82, to: 89 }, { name: 'Movement', from: 79, to: 87 }, { name: 'Death bowling', from: 80, to: 88 },
], 'a Legend bowler fully trained')
eq(skillRises({ ...bowler, level: 5 }, 10)[0], { name: 'Accuracy', from: 83, to: 88 }, 'from the current level')
const best = { accuracy: 95, variation: 95, wicket_taking: 95, movement: 95, death_bowling: 95 }
eq(skillRises(card('Legend', 1, 0, best), 2), [], 'a level can raise nothing')
console.log('training ok')
