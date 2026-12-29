import { goalsLine, goalStep, goalText } from './goals'

function eq(actual: unknown, expected: unknown, what: string) {
  if (JSON.stringify(actual) !== JSON.stringify(expected)) throw new Error(`${what}: expected ${JSON.stringify(expected)}, got ${JSON.stringify(actual)}`)
}

// Every goal on the server (internal/season/goals.go), with how often it has to be done.
for (const [text, of, want] of [
  ['Win', 10, 'Win 10 matches'],
  ['Win after batting first', 3, 'Win 3 matches after batting first'],
  ['Win after batting second', 3, 'Win 3 matches after batting second'],
  ['Win with a player scoring 25 or more', 4, 'Win 4 matches with a player scoring 25 or more'],
  ['Win with different captains', 4, 'Win with 4 different captains'],
  ['Win with 4 or more sixes', 3, 'Win 3 matches with 4 or more sixes'],
  ['Win taking 4 or more wickets', 3, 'Win 3 matches taking 4 or more wickets'],
  ['Win on a green seamer', 2, 'Win 2 matches on a green seamer'],
  ['Win on a dusty turner', 2, 'Win 2 matches on a dusty turner'],
  ['Win with wickets for 3 different bowlers', 2, 'Win 2 matches with wickets for 3 different bowlers'],
  ['Win with no Legend card in your team', 3, 'Win 3 matches with no Legend card in your team'],
  ['Win with 5 or more good reads', 4, 'Win 4 matches with 5 or more good reads'],
  ['Win on a flat road', 2, 'Win 2 matches on a flat road'],
  ['Win a chase with an over to spare', 2, 'Win 2 chases with an over to spare'],
  ['Win with a run-out or a stumping', 3, 'Win 3 matches with a run-out or a stumping'],
  ['Win with 3 or more Silver or Bronze cards in your team', 3, 'Win 3 matches with 3 or more Silver or Bronze cards in your team'],
  ['Win with a bowler taking 3 or more wickets', 2, 'Win 2 matches with a bowler taking 3 or more wickets'],
  ['Win by 10 or more runs', 2, 'Win 2 matches by 10 or more runs'],
  ['Win losing no more than 1 wicket', 3, 'Win 3 matches losing no more than 1 wicket'],
  ['Win with players from 5 or more countries in your team', 2, 'Win 2 matches with players from 5 or more countries in your team'],
  ['Win scoring 50 or more', 3, 'Win 3 matches scoring 50 or more'],
  ['Win keeping the opponent to 40 or fewer', 1, 'Win once keeping the opponent to 40 or fewer'],
  ['Win with a bowler as captain', 2, 'Win 2 matches with a bowler as captain'],
  ['Win taking a wicket in the first over', 2, 'Win 2 matches taking a wicket in the first over'],
] as const) eq(goalText({ text, of }), want, text)
eq(goalText({ text: 'Win', of: 1 }), 'Win once', 'one win')
eq(goalText({ text: 'Win a chase with an over to spare', of: 1 }), 'Win a chase with an over to spare', 'one chase')

// What one match did.
eq(goalStep({ text: 'Win on a green seamer', now: 1, of: 2 }), 'Win on a green seamer: 1 of 2', 'a goal moved')

const line = (done: number) => goalsLine({ done, need: 16, total: 24 })
eq(line(0), '0 of 16 goals', 'none yet')
eq(line(11), '11 of 16 goals', 'on the way')
eq(line(15), '15 of 16 goals', 'one short')
eq(line(16), "You've earned a retired legend", 'enough')
eq(line(23), "You've earned a retired legend", 'more than enough')
eq(line(24), 'All 24 goals done', 'every one')
