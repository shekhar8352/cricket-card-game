import { applyXP, grown, isHeld, nextLevelXP, sliderSteps, stepXP, withCard, xpToCap, teamCards, sparePool, isPrecious } from './training'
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

// A season holds levels down in its first weeks. The same cases as the server's TestXPPastTheWeekIsSaved.
for (const [what, rarity, level, xp, gain, levelLimit, want] of [
  ['held at 4', 'Gold', 3, 0, 1000, 4, [4, 760, 0]],
  ['the next week, with nothing gained', 'Gold', 4, 760, 0, 6, [6, 40, 0]],
  ['more than it can ever use', 'Bronze', 1, 0, 900, 4, [4, 320, 100]],
  ['already full', 'Bronze', 4, 320, 50, 4, [4, 320, 50]],
  ['its own maximum is lower than the limit', 'Bronze', 4, 320, 0, 8, [5, 0, 0]],
] as [string, Rarity, number, number, number, number, number[]][]) {
  const r = applyXP({ ...card(rarity, level, xp), levelLimit }, gain)
  eq([r.level, r.xp, r.wasted], want, what)
}
const held4 = { ...card('Gold', 3, 0), levelLimit: 4 }
eq(nextLevelXP(held4, 0, 0), 240, 'level 4 is still open')
eq(nextLevelXP(held4, 0, 240), null, "nothing above this week's limit")
eq(xpToCap(held4), 2640, 'XP can still be saved up to its own maximum')
eq([isHeld(held4), isHeld({ ...held4, level: 4 }), isHeld(card('Gold', 4, 0)), isHeld({ ...card('Bronze', 5, 0), levelLimit: 5 })], [false, true, false, false], 'held only by a week, not by its own maximum')

// Without a saved team, quick picks leave the best seven different cricketers alone.
const own = (id: string, role: Role, overall: number, playerId = id) => ({ ...card('Bronze', 1, 0, {}, role), id, playerId, overall })
const club = [own('b1', 'BAT', 80), own('b1-copy', 'BAT', 78, 'b1'), own('b2', 'BAT', 70), own('b3', 'BAT', 60), own('b4', 'BAT', 55),
  own('wk', 'WK', 60), own('ar', 'AR', 60), own('p1', 'BOWL', 60), own('p2', 'BOWL', 59), own('p3', 'BOWL', 58)]
eq([...teamCards(club, new Set())].sort(), ['ar', 'b1', 'b2', 'b3', 'p1', 'p2', 'wk'], 'no team saved')
eq([...teamCards(club, new Set(['b4']))], ['b4'], 'a saved team is what is kept')

// Quick picks never use up a card from the 14 a player is choosing.
eq(sparePool(club, club[0], new Set()).length, club.length - 1, 'no season: every other plain card is spare')
eq(sparePool(club, club[0], new Set(), new Set(['b4', 'p1'])).some((c) => c.id === 'b4' || c.id === 'p1'), false, 'cards in the 14 are left alone')
eq([isPrecious(club[1]), isPrecious(club[1], new Set([club[1].id]))], [false, true], 'a card in the 14 is valuable')
console.log('training ok')

// A saved card replaces the old one in place. Replies about one card leave out its match form, which stays.
const form = { avg: 7.1, last: 7.1, best: 7.1, matches: 1, recent: [7.1] } as unknown as PlayerCard['form']
const held = [{ ...gold, id: 'a' }, { ...gold, id: 'b', form, path: 'power' }]
const swapped = withCard(held, { ...gold, id: 'b', path: 'spin', pathChanged: true })
eq(swapped?.map((c) => [c.id, c.path, c.pathChanged]), [['a', undefined, undefined], ['b', 'spin', true]], 'only the saved card changes')
eq(swapped?.[1].form, form, 'its form stays')
eq(held[1].path, 'power', 'the old list is left alone')
eq(withCard(undefined, gold), undefined, 'cards not loaded yet')
