import { bestApproachVs, bestFieldVs } from './captaincy'
import { readTab, tabsFor, winRate } from './splits'
import { CAPTAIN_COLUMNS, callGrid, captainRows, everyOver, ownShare, PATH_COLUMNS, pathRows, PLAN_COLUMNS, planRows, readBands, readCaller, USED_COLUMNS, usedRows } from './tacticStats'
import type { Approach, FieldPlan, Led, Meeting, OnPath, Plan, Results, TacticsSplits, Used } from '../types/engine'

function eq(actual: unknown, expected: unknown, what: string) {
  if (JSON.stringify(actual) !== JSON.stringify(expected)) throw new Error(`${what}: expected ${JSON.stringify(expected)}, got ${JSON.stringify(actual)}`)
}

const met = (mine: string, theirs: string, own: boolean, r: number, b: number, w = 0, overs = 1) => ({ mine, theirs, own, overs, tally: { r, b, ...(w && { w }) } }) as Meeting
const all: Meeting[] = [
  met('attack', 'attack', true, 40, 24, 2, 4), met('attack', 'attack', false, 20, 12, 1, 2),
  met('defend', 'balanced', false, 60, 60, 0, 10), met('balanced', 'defend', true, 0, 6, 0, 1),
]

// The grid: your calls down, theirs across, always all nine.
{
  const g = callGrid(all, true, 'all')
  eq(g.map((r) => [r.mine, r.label]), [['defend', 'Play safe'], ['balanced', 'Balanced'], ['attack', 'Go big']], 'your approaches')
  eq(g.map((r) => r.cells.map((c) => c.theirs)), Array(3).fill(['defend', 'balanced', 'attack']), 'their fields')
  const cell = g[2].cells[2]
  eq([cell.runs.text, cell.runs.thin, cell.overs, cell.balls, cell.wickets], ['10.0', false, 6, 36, 3], 'both callers together')
  eq(g[0].cells[1].runs.text, '6.0', 'one caller')
  eq([g[1].cells[0].runs.text, g[1].cells[0].runs.thin, g[1].cells[0].wickets], ['0.0', true, 0], 'an over for nothing is a real 0, on few balls')
  eq([g[0].cells[0].runs.text, g[0].cells[0].overs, g[0].cells[0].balls], ['–', 0, 0], 'a pair that never met')

  const yours = callGrid(all, true, 'you'), captains = callGrid(all, true, 'captain')
  eq([yours[2].cells[2].runs.text, yours[2].cells[2].balls, yours[2].cells[2].runs.thin, yours[0].cells[1].runs.text], ['10.0', 24, true, '–'], 'only yours')
  eq([captains[2].cells[2].balls, captains[0].cells[1].balls, captains[1].cells[0].runs.text], [12, 60, '–'], 'only the captain’s')
  eq(callGrid([], true, 'all').flatMap((r) => r.cells.map((c) => c.runs.text)), Array(9).fill('–'), 'nothing at all')

  // When you bowl, your calls are fields.
  eq(callGrid(all, false, 'all').map((r) => r.label), ['Protect the rope', 'Balanced', 'Attack'], 'your fields')
}

// A good read is the same here as in a match.
eq(
  callGrid([], true, 'all').flatMap((r) => r.cells.filter((c) => c.read).map((c) => [r.mine, c.theirs])),
  (['defend', 'balanced', 'attack'] as Approach[]).flatMap((a) => (['defend', 'balanced', 'attack'] as FieldPlan[]).filter((f) => bestApproachVs(f) === a).map((f) => [a, f])),
  'good reads batting',
)
eq(
  callGrid([], false, 'all').flatMap((r) => r.cells.filter((c) => c.read).map((c) => [r.mine, c.theirs])),
  (['defend', 'balanced', 'attack'] as FieldPlan[]).flatMap((f) => (['defend', 'balanced', 'attack'] as Approach[]).filter((a) => bestFieldVs(a) === f).map((a) => [f, a])),
  'good reads bowling',
)

eq(ownShare(all), { own: 5, overs: 17 }, 'who called')
eq(ownShare([]), { own: 0, overs: 0 }, 'nobody')

// Good reads in a match: 0 to 2, 3 or 4, 5 or more.
{
  const r = (matches: number, won: number, tied = 0): Results => ({ matches, won, lost: matches - won - tied, tied })
  const bands = readBands({ 0: r(1, 0), 2: r(3, 2), 3: r(4, 1, 1), 4: r(4, 4), 5: r(2, 1), 10: r(1, 1) })
  eq(bands.map((b) => [b.label, b.record]), [['0 to 2', r(4, 2)], ['3 or 4', r(8, 5, 1)], ['5 or more', r(3, 2)]], 'bands')
  eq(bands.map((b) => b.record && winRate(b.record).text), ['50%', '63%', '67%'], 'won')
  eq(readBands({ 4: r(1, 1) }).map((b) => b.record?.matches), [undefined, 1, undefined], 'a band without a match has no figures')
  eq(readBands({}).map((b) => b.record), [undefined, undefined, undefined], 'no matches')
}

const won = (matches: number, w: number, tied = 0): Results => ({ matches, won: w, lost: matches - w - tied, tied })
const texts = (rows: { label: string; note?: string; figures: { text: string }[] }[]) => rows.map((r) => [r.label, ...(r.note ? [r.note] : []), ...r.figures.map((f) => f.text)])
const thin = (r: { figures: { thin: boolean }[] }) => r.figures.map((f) => f.thin)
const inWords = (code: string) => ({ dig_in: 'Dig in', all_guns: 'All guns' })[code] ?? code.replaceAll('_', ' ')

// Cards and masterstrokes: every over first, to compare with, then the most used.
{
  const t = { batting: all, bowling: [met('attack', 'defend', true, 6, 6)], reads: { 1: won(6, 3), 4: won(4, 3, 1) } } as unknown as TacticsSplits
  eq(everyOver(t, true), { own: 5, overs: 17, tally: { r: 120, b: 102, w: 3 }, results: won(10, 6, 1) }, 'every over batting')
  eq(everyOver(t, false), { own: 1, overs: 1, tally: { r: 6, b: 6, w: 0 }, results: won(10, 6, 1) }, 'every over bowling')

  const used = (code: string, bat: boolean, overs: number, own: number, r: number, b: number, w: number, results: Results): Used => ({ code, bat, overs, own, tally: { r, b, ...(w && { w }) }, results })
  const cards = [used('dig_in', true, 2, 2, 9, 12, 0, won(2, 1)), used('trap_set', false, 9, 1, 40, 54, 3, won(8, 5)), used('all_guns', true, 6, 0, 72, 36, 4, won(5, 4)), used('old_card', true, 2, 1, 0, 12, 1, won(2, 0))]
  eq(USED_COLUMNS, ['Overs', 'You chose', 'Runs an over', 'Balls a wicket', 'Matches', 'Won'], 'used columns')
  const rows = usedRows(cards, true, everyOver(t, true), inWords)
  eq(texts(rows), [
    ['Every over', '17', '5', '7.1', '34.0', '10', '60%'], ['All guns', '6', '0', '12.0', '9.0', '5', '80%'],
    ['Dig in', '2', '2', '4.5', '–', '2', '50%'], ['old card', '2', '1', '0.0', '12.0', '2', '0%'],
  ], 'batting cards, a tie as given, an unknown one in words')
  eq(thin(rows[1]), [false, false, false, false, false, false], '36 balls and 5 matches are enough')
  eq(thin(rows[2]), [false, false, true, true, false, true], 'the counts are facts, the rates are thin')
  eq(texts(usedRows(cards, false, everyOver(t, false), inWords)).map((r) => r[0]), ['Every over', 'trap set'], 'bowling cards')
  eq(usedRows([used('dig_in', true, 1051, 0, 1, 6, 0, won(1, 1))], true, everyOver(t, true), inWords)[1].figures[0].text, (1051).toLocaleString(), 'thousands are written as in the grid')
  eq(usedRows(cards.slice(0, 1), false, everyOver(t, false), inWords), [], 'none used: no row to compare with either')
}

// Captains, the most matches first.
{
  const led = (name: string, ratingSum: number, results: Results): Led => ({ playerId: name || 'x', name, ratingSum, results })
  eq(CAPTAIN_COLUMNS, ['Matches', 'Won', 'Average rating'], 'captain columns')
  const rows = captainRows([led('Few', 27.2, won(4, 4)), led('', 6.1, won(1, 0)), led('Many', 65.4, won(9, 3))])
  eq(texts(rows), [['Many', '9', '33%', '7.3'], ['Few', '4', '100%', '6.8'], ['Retired cricketer', '1', '0%', '6.1']], 'captains')
  eq([thin(rows[0]), thin(rows[1])], [[false, false, false], [false, true, true]], 'a captain of 4 matches is thin')
  eq(captainRows([]), [], 'no captain')
}

// Paths: the same one in two roles is two rows. A rating is for each card, thin by matches.
{
  const on = (role: OnPath['role'], path: string, cards: number, ratingSum: number, results: Results): OnPath => ({ role, path, cards, ratingSum, results })
  eq(PATH_COLUMNS, ['Cards fielded', 'Matches', 'Won', 'Average rating'], 'path columns')
  const rows = pathRows([on('WK', 'power', 3, 19.5, won(3, 1)), on('BAT', 'power', 8, 56, won(4, 2)), on('BOWL', 'old_path', 5, 30, won(5, 5))])
  eq(texts(rows), [['Power hitter', 'Batter', '8', '4', '50%', '7.0'], ['old path', 'Bowler', '5', '5', '100%', '6.0'], ['Power hitter', 'Keeper', '3', '3', '33%', '6.5']], 'paths')
  eq([thin(rows[0]), thin(rows[1])], [[false, false, true, true], [false, false, false, false]], '8 cards in 4 matches are still thin')
}

// Game plans.
{
  const plan = (code: string, bat: boolean, results: Results): Plan => ({ code, bat, results })
  eq(PLAN_COLUMNS, ['Used', 'Won'], 'plan columns')
  eq(texts(planRows([plan('dig_in', true, won(1, 1)), plan('no_such', false, won(6, 3))], inWords)), [['no such', 'Bowling', '6', '50%'], ['Dig in', 'Batting', '1', '100%']], 'plans')
}

// Tactics are only on your own page.
const at = (q: string, own: boolean) => readTab(new URLSearchParams(q), own)
eq([at('tab=tactics', true), at('tab=tactics', false), at('tab=batting', false), at('', true)], ['tactics', 'overview', 'batting', 'overview'], 'the tab')
eq([tabsFor(true).map((t) => t.key), tabsFor(false).map((t) => t.key)], [['overview', 'batting', 'bowling', 'tactics'], ['overview', 'batting', 'bowling']], 'the tabs')

const caller = (q: string) => readCaller(new URLSearchParams(q))
eq([caller(''), caller('calls=you'), caller('calls=captain'), caller('calls=all'), caller('calls=bot')], ['all', 'you', 'captain', 'all', 'all'], 'whose calls')

console.log('tacticStats ok')
