import { bestTeam, emptyPlan, placeInSlots, planErrors, planFromDefault, suggestedPlan, swapIn, swapNote, withTeam } from './plan'
import { pickValue } from './strategy'
import type { BowlType, PitchDef, PlayerCard, Role } from '../types/engine'

function eq(got: unknown, want: unknown, what: string) {
  if (JSON.stringify(got) !== JSON.stringify(want)) throw new Error(`${what}: got ${JSON.stringify(got)}, want ${JSON.stringify(want)}`)
}

function card(id: string, role: Role, overall: number, playerId = id, bowlType: BowlType = 'pace'): PlayerCard {
  return {
    id, playerId, name: `Mr ${playerId}`, country: 'IND', role, batHand: 'right', bowlType,
    rarity: 'Gold', level: 1, xp: 0, attrs: {} as PlayerCard['attrs'], overall, traits: [],
  }
}

const pitch = (code: string, paceBonus: number, spinBonus: number, spinWearBonus: number) =>
  ({ code, name: code, description: '', tip: '', paceBonus, spinBonus, spinWearBonus, batterBonus: 0, extraSeamEdges: 0, par: 45 }) as PitchDef
const balanced = pitch('balanced', 0, 0, 0), green = pitch('green', 10, -6, 0), dusty = pitch('dusty', -4, 9, 5), flat = pitch('flat', -1, -1, 0)

// The same table as the server's TestPickValue: both sides must agree.
for (const [p, role, bowl, want] of [
  [green, 'BOWL', 'pace', 17400], [green, 'BOWL', 'spin', 15160], [dusty, 'BOWL', 'pace', 15440], [dusty, 'BOWL', 'spin', 17610],
  [green, 'AR', 'pace', 16800], [green, 'AR', 'spin', 15520], [dusty, 'AR', 'pace', 15680], [dusty, 'AR', 'spin', 16920],
  [balanced, 'BOWL', 'pace', 16000], [balanced, 'BOWL', 'spin', 16000], [green, 'BAT', 'pace', 16000], [dusty, 'BAT', 'spin', 16000],
  [flat, 'BAT', 'pace', 16000], [dusty, 'WK', 'pace', 16000],
] as [PitchDef, Role, BowlType, number][]) eq(pickValue(card('c', role, 80, 'c', bowl), p), want, `${bowl} ${role} on ${p.code}`)
eq(pickValue(card('c', 'BOWL', 80), undefined), 16000, 'no pitch known yet')

const all = [
  card('star-old', 'BAT', 88, 'star'), card('star-new', 'BAT', 90, 'star'), card('b2', 'BAT', 80), card('b3', 'BAT', 70),
  card('wk', 'WK', 75), card('ar', 'AR', 75), card('top', 'BOWL', 95), card('spin', 'BOWL', 88, 'spin', 'spin'), card('pace', 'BOWL', 84),
]
const byId = Object.fromEntries(all.map((c) => [c.id, c]))
const forPitch = (p: PitchDef) => bestTeam(all, (a, b) => pickValue(b, p) - pickValue(a, p)).map((c) => c.id)
eq(forPitch(balanced), ['star-new', 'b2', 'b3', 'wk', 'ar', 'top', 'spin'], 'best team, balanced')
eq(forPitch(green), ['star-new', 'b2', 'b3', 'wk', 'ar', 'top', 'pace'], 'best team, green')

// Without a saved team a line-up starts from the best seven for the pitch, ready to lock in.
const start = suggestedPlan(all, byId, green)
eq(start.picked, ['star-new', 'b2', 'b3', 'wk', 'ar', 'top', 'pace'], 'suggested team, green')
eq(planErrors(start, byId).ok, true, 'a suggested team can be locked in')
eq(start.picked.includes(start.captainId), true, 'it has a captain')
const noKeeper = all.filter((c) => c.role !== 'WK')
eq(planErrors(suggestedPlan(noKeeper, byId, green), byId).squadErr, 'Add 1 more player', 'a gap stays open when nobody fits it')
eq(suggestedPlan([], {}, undefined), emptyPlan(), 'no cards')

// Swapping in another copy keeps the place, the orders and the armband.
const seven = { ...withTeam(emptyPlan(), ['star-new', 'b2', 'b3', 'wk', 'ar', 'top', 'spin'], byId), captainId: 'star-new' }
const own = { ...seven, order: ['b2', 'star-new', 'b3', 'wk', 'ar', 'top', 'spin'] }
const swapped = swapIn(own, byId['star-old'], byId)
eq(swapped, { ...own, picked: ['star-old', 'b2', 'b3', 'wk', 'ar', 'top', 'spin'], order: ['b2', 'star-old', 'b3', 'wk', 'ar', 'top', 'spin'], captainId: 'star-old' }, 'swap')
eq(own.picked[0], 'star-new', 'the plan before the swap is left alone')
eq(swapIn(own, byId.pace, byId), null, 'no copy in the team')
eq(swapIn(own, byId['star-new'], byId), null, 'already in the team')

// A stored team with a repeat can't be locked.
const repeat = withTeam(emptyPlan(), placeInSlots([all[0], all[1], all[2], all[4], all[5], all[6], all[7]]), byId)
eq(planErrors(repeat, byId).squadErr, 'Mr star is in your team twice. Pick each cricketer once.', 'repeat')
eq(planFromDefault({ cardIds: own.picked, battingOrder: own.order, bowlingPlan: own.bowling, captainId: 'star-new', swaps: [] }, byId)?.order, own.order, 'a repaired team loads as it is')

eq(swapNote([], byId), null, 'nothing swapped')
eq(swapNote(undefined, byId), null, 'an older server')
eq(swapNote([{ out: 'star-old', in: 'b3' }], byId), 'A team can have each cricketer once, so we swapped in Mr b3 for your second Mr star.', 'one swap')
eq(swapNote([{ out: '', in: 'b3' }], byId), 'We swapped in Mr b3 for a card you no longer have.', 'a lost card')
eq(swapNote([{ out: 'star-old', in: 'b3' }, { out: '', in: 'pace' }], byId),
  'A team can have each cricketer once, so we swapped in Mr b3 for your second Mr star and Mr pace for a card you no longer have.', 'two swaps')
eq(swapNote([{ out: 'star-old', in: 'b3' }, { out: 'star-old', in: 'b2' }, { out: '', in: 'pace' }], byId),
  'A team can have each cricketer once, so we swapped in Mr b3 for your second Mr star, Mr b2 for your second Mr star, and Mr pace for a card you no longer have.', 'three swaps')
console.log('plan ok')
