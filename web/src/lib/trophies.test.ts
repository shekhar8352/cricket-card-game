import { nextWin, placedText, placementText, placementProgress, resetText, stakesText } from './trophies'

function eq(actual: unknown, expected: unknown, what: string) {
  if (JSON.stringify(actual) !== JSON.stringify(expected)) throw new Error(`${what}: expected ${JSON.stringify(expected)}, got ${JSON.stringify(actual)}`)
}

// What a match is worth.
eq(stakesText({ win: 30, loss: -30, streak: 0, placement: 0 }), 'Win +30, lose -30', 'an ordinary match')
eq(stakesText({ win: 34, loss: -30, streak: 4, placement: 0 }), 'Win +34 (4 for your streak), lose -30', 'on a streak')
eq(stakesText({ win: 300, loss: -300, streak: 0, placement: 2 }), 'Placement 2 of 5: win +300, lose -300', 'a placement')
eq(stakesText({ win: 120, loss: 0, streak: 0, placement: 5 }), 'Placement 5 of 5: win +120, lose 0', 'a placement that can cost nothing')
eq(stakesText({ win: 0, loss: 0, streak: 0, placement: 0 }), 'No trophies at stake: this match began before you started the season', 'from before the reset')

// Placement matches.
const at = (played: number) => ({ played, of: 5, step: 400 })
eq(placementText(at(1)), 'Placement match 2 of 5', 'the next one')
eq([0, 1, 4].map((n) => placementProgress(at(n))), ['Play 5 placement matches to find your level.', 'You have 4 placement matches left.', 'You have 1 placement match left.'], 'how many are left')
eq(placedText({ label: 'Legend III', trophies: 3280 }), "You're placed in Legend III with 3,280 trophies.", 'after the fifth')

// What a season does to a player's trophies.
eq(resetText({ before: 5400, after: 3100 }, 1), 'Your trophies: 5,400 now, 3,100 at the start of Season 1.', 'a veteran')
eq(resetText({ before: 900, after: 900 }, 2), 'You keep all your 900 trophies at the start of Season 2.', 'nothing above 1,200')
eq(resetText({ before: 0, after: 0 }, 1), null, 'nothing to say about no trophies')

// What the next win in a row adds.
const streak = (nextWinBonus: number, nextWinBoosted: boolean) => nextWin({ current: 2, nextWinBonus, nextWinBoosted, boostAt: 3 })
eq([streak(2, false), streak(4, true)], [['+2 bonus trophies', ''], ['+4 bonus trophies', ' and a boosted reward card']], 'with streak trophies')
eq([streak(0, true), streak(0, false)], [['a boosted reward card', ''], null], 'without')
console.log('trophies ok')
