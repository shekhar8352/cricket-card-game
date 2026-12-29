import { byWorth, check, levelWords, lost, places, ratingAtLevelOne, roomFor, stayTrained, stillOwned, toggled, unfilledStays, whyNot, joinBoard } from './season'
import type { Attributes, PlayerCard, Rarity, Role } from '../types/engine'

function eq(actual: unknown, expected: unknown, what: string) {
  if (JSON.stringify(actual) !== JSON.stringify(expected)) throw new Error(`${what}: expected ${JSON.stringify(expected)}, got ${JSON.stringify(actual)}`)
}

const SKILLS = ['technique', 'power', 'timing', 'vs_pace', 'vs_spin', 'temperament', 'running', 'accuracy', 'variation', 'wicket_taking', 'movement',
  'death_bowling', 'catching', 'ground_fielding', 'throwing', 'keeping', 'stumping', 'reflexes'] as const

/** A level 1 card whose every skill, and so its rating, is v. */
function card(player: string, role: Role, rarity: Rarity, v: number, level = 1): PlayerCard {
  return {
    id: `id-${player}`, playerId: player, name: player, country: 'IND', role, batHand: 'right', bowlType: 'pace', rarity, level, xp: 0,
    levelCap: { Bronze: 5, Silver: 7, Gold: 9, Legend: 10 }[rarity], attrs: Object.fromEntries(SKILLS.map((k) => [k, v])) as unknown as Attributes, overall: v, traits: [],
  }
}

const FULL: Role[] = ['BAT', 'BAT', 'BAT', 'BAT', 'BAT', 'WK', 'WK', 'AR', 'AR', 'AR', 'BOWL', 'BOWL', 'BOWL', 'BOWL']

/** 14 cards in those roles with these rarities, best first. */
const squad = (legends: number, golds: number, silvers: number) =>
  FULL.map((role, i) => card(`p${String(i).padStart(2, '0')}`, role,
    i < legends ? 'Legend' : i < legends + golds ? 'Gold' : i < legends + golds + silvers ? 'Silver' : 'Bronze', 80 - i))

// The same cases, cards and answers as the server's TestCheckPlaces.
const good = squad(2, 6, 4)
eq(check(good, good), null, '2 Legend, 6 Gold, 4 Silver, 2 Bronze')
const twice = squad(2, 6, 4)
twice[1] = { ...twice[1], playerId: twice[0].playerId, name: twice[0].name }
for (const [name, cards, want] of [
  ['a third Legend', squad(3, 5, 4), 'You can keep at most 2 Legend cards'],
  ['a ninth above Silver', squad(2, 7, 3), 'You can keep at most 8 Legend and Gold cards'],
  ['a thirteenth above Bronze', squad(2, 6, 5), 'You can keep at most 12 Legend, Gold and Silver cards'],
  ['a sixth batter', [...squad(2, 6, 4).slice(0, 13), card('extra', 'BAT', 'Bronze', 60)], 'You can keep at most 5 batters'],
  ['one cricketer twice', twice, 'p00 is in your 14 twice. Keep each cricketer once'],
  ['no keeper', squad(0, 0, 0).filter((c) => c.role !== 'WK'), 'Keep at least 1 keeper, so you can field a team'],
  ['two batters', squad(0, 0, 0).slice(3), 'Keep at least 3 batters, so you can field a team'],
] as [string, PlayerCard[], string][]) eq(check(cards, cards), want, name)

// TestLowerRarityFillsHigherPlace
const bronzes = squad(0, 0, 0)
eq(check(bronzes, bronzes), null, '14 Bronze cards')

// TestRoomForACard
const owned = squad(2, 6, 4)
owned[4] = { ...owned[4], name: 'Rohit Sharma' }
const chosen = owned.filter((_, i) => i !== 4)
eq(roomFor(owned, chosen)?.name, 'Rohit Sharma', '13 chosen and one that fits')
eq(check(owned, chosen), 'You still have room for Rohit Sharma', 'the same, in words')
owned[4] = { ...owned[0], id: 'id-copy' }
eq(check(owned, chosen), null, '13 chosen and a second copy')
owned[4] = card('another', 'BAT', 'Gold', 90)
eq(check(owned, chosen), 'You still have room for another', '7 Legend and Gold cards, and an eighth')
const full = [...squad(2, 6, 3).slice(0, 13), card('spare', 'BOWL', 'Gold', 90)]
eq(check(full, full.slice(0, 13)), null, 'a ninth Legend or Gold card cannot fit')

// The best of several cards there is room for is the one asked for.
const three = [card('low', 'BAT', 'Bronze', 60), card('copy', 'BAT', 'Bronze', 70), card('high', 'BAT', 'Silver', 70)]
eq(roomFor(three, [])?.name, 'high', 'the higher rarity of two that rate the same')

// The same ratings as the server's TestRatingAtLevelOne, whatever level the card is at.
const mixed = Object.fromEntries(SKILLS.map((k, i) => [k, [50, 57, 64, 71, 78, 85, 92, 54, 61, 68, 75, 82, 89, 51, 58, 65, 72, 79][i]])) as unknown as Attributes
eq((['BAT', 'WK', 'AR', 'BOWL'] as Role[]).map((r) => ratingAtLevelOne({ ...card('m', r, 'Gold', 0, 9), attrs: mixed, overall: 99 })), [66, 66, 61, 66], 'ratings at level 1')

// Best first means best after the reset, so a trained card doesn't go ahead of a better one.
eq([{ ...card('trained', 'BAT', 'Gold', 80, 9), overall: 95 }, card('better', 'BAT', 'Gold', 85)].sort(byWorth).map((c) => c.name), ['better', 'trained'], 'best first')

// Between copies alike in rarity: the Fully Trained badge first, then a captain's reputation, as on the server.
const copyOf = { ...card('same', 'BAT', 'Gold', 85), captainRep: 0 }
eq([{ ...copyOf, id: 'a' }, { ...copyOf, id: 'b', captainRep: 40 }, { ...copyOf, id: 'c', fullyTrained: true }].sort(byWorth).map((c) => c.id), ['c', 'b', 'a'], 'the copy with the badge is worth most')

// Why a card can't be added.
eq(whyNot(card('new', 'BAT', 'Bronze', 60), []), null, 'an empty 14 takes anyone')
eq(whyNot({ ...good[0], id: 'copy' }, good), 'Another copy is in your 14', 'a second copy')
eq(whyNot(card('new', 'BAT', 'Bronze', 60), good), 'Batter places are full', 'a sixth batter')
eq(whyNot(card('new', 'BOWL', 'Legend', 60), good.slice(0, 13)), 'Legend places are full', 'a third Legend')
eq(whyNot(card('new', 'BOWL', 'Gold', 60), good.slice(0, 13)), 'Legend and Gold places are full', 'a ninth Legend or Gold')
eq(whyNot(card('new', 'BOWL', 'Silver', 60), good.slice(0, 13)), 'Legend, Gold and Silver places are full', 'a thirteenth above Bronze')
eq(whyNot(card('new', 'BOWL', 'Bronze', 60), good.slice(0, 13)), null, 'the last Bronze place')

// Places: each card sits in its own rarity's place, and moves up when those are full.
const seats = (cards: PlayerCard[]) => places(cards).rarities.map((p) => `${p.rarity} ${p.cards.map((c) => c.rarity[0]).join('')}/${p.total}`)
eq(seats(good), ['Legend LL/2', 'Gold GGGGGG/6', 'Silver SSSS/4', 'Bronze BB/2'], 'a full 14')
eq(seats([]), ['Legend /2', 'Gold /6', 'Silver /4', 'Bronze /2'], 'an empty 14')
eq(seats(bronzes), ['Legend BB/2', 'Gold BBBBBB/6', 'Silver BBBB/4', 'Bronze BB/2'], '14 Bronze cards fill every place')
eq(seats(squad(0, 7, 5).slice(0, 12)), ['Legend GS/2', 'Gold GGGGGG/6', 'Silver SSSS/4', 'Bronze /2'], 'seven Golds and five Silvers')
eq(places(good).roles.map((r) => [r.role, r.filled, r.total]), [['BAT', 5, 5], ['WK', 2, 2], ['AR', 3, 3], ['BOWL', 4, 4]], 'roles')
eq(places(good.slice(0, 6)).roles.map((r) => r.filled), [5, 1, 0, 0], 'roles, part filled')

// Lost cards: Legends first, then Golds, and the highest rated first within each.
const extras = [card('s', 'BAT', 'Silver', 90), card('g1', 'BAT', 'Gold', 70), card('l', 'BAT', 'Legend', 60), card('g2', 'BAT', 'Gold', 75), card('b', 'BAT', 'Bronze', 99)]
eq(lost([...good, ...extras], good).map((c) => c.name), ['l', 'g2', 'g1', 's', 'b'], 'lost cards in order')

// Picks outlive a change to the cards: what is gone is dropped, the rest stays.
eq(stillOwned({ cards: ['id-p00', 'gone', 'id-p10'], keep: ['id-p10', 'gone'] }, good), { cards: ['id-p00', 'id-p10'], keep: ['id-p10'] }, 'a chosen card was used up')
eq(stillOwned({ cards: ['id-p00'], keep: ['id-p00', 'id-p10'] }, good), { cards: ['id-p00'], keep: ['id-p00'] }, 'only one of the 14 can stay trained')

// A card taken out and put back stays trained again, unless its place went to another.
const both = { cards: good.map((c) => c.id), keep: ['id-p00', 'id-p10'] }
const out = toggled(both, 'id-p00')
eq(stillOwned(out, good), { cards: both.cards.slice(1), keep: ['id-p10'] }, 'taken out')
eq(stillOwned(toggled(out, 'id-p00'), good).keep, ['id-p00', 'id-p10'], 'put back')
eq(stillOwned(toggled(stayTrained(out, good, ['BAT', 'WK'], 'id-p01'), 'id-p00'), good).keep, ['id-p10', 'id-p01'], 'its place was given away')
eq(stillOwned(toggled(stayTrained(out, good, ['BAT', 'WK'], ''), 'id-p00'), good).keep, ['id-p10'], 'the player chose no one')

// An empty place to stay trained is pointed out while one of the 14 could fill it.
eq(unfilledStays(good, both.keep, []), [], 'both places filled')
eq(unfilledStays(good, ['id-p10'], []), ['batter or keeper'], 'no batter or keeper')
eq(unfilledStays(good, [], []), ['batter or keeper', 'bowler or all-rounder'], 'no one')
eq(unfilledStays(good, ['id-p10'], good.map((c) => c.id)), [], 'everyone else stayed trained last season')

// The limit after the last weekly one is no limit: each card's own maximum counts.
eq([6, 8, 10].map(levelWords), ['level 6', 'level 8', 'their own maximum'], 'a weekly limit in words')

// How to get on the season's leaderboard.
const board = (over: object) => joinBoard({ now: { number: 1 }, next: null, owes: false, placement: null, ...over } as Parameters<typeof joinBoard>[0])
const played = (n: number) => board({ placement: { played: n, of: 5, step: 400 } })
eq([board({}), board({ now: null })], [null, null], 'on the board, or no season')
eq(board({ owes: true }), 'Choose your 14 and play 5 placement matches to join.', 'has yet to choose')
eq([0, 2, 4].map(played), ['Play your 5 placement matches to join.', 'Play 3 more placement matches to join.', 'Play 1 more placement match to join.'], 'placements to play')
console.log('season ok')
