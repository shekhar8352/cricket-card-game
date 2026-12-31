import { average, averageRating, BATTING_COLUMNS, battingRows, BOWLING_COLUMNS, bowlingRows, clearFilters, filterQuery, MIN_BALLS, MIN_MATCHES, perOver, perWicket, PITCH_COLUMNS, rateTicks, readFilters, readTab, share, sortRows, strikeRate, TEAM_COLUMNS, teamRows, trend, winRate } from './splits'
import type { Recent, SplitCricketer, SplitRecord, Tally } from '../types/engine'

function eq(actual: unknown, expected: unknown, what: string) {
  if (JSON.stringify(actual) !== JSON.stringify(expected)) throw new Error(`${what}: expected ${JSON.stringify(expected)}, got ${JSON.stringify(actual)}`)
}

// 45 runs off 30 balls for 2 wickets, with 12 dots, 3 fours and 1 six.
const t: Tally = { r: 45, b: 30, w: 2, d: 12, 4: 3, 6: 1 }
eq(perOver(t), { value: 9, text: '9.0', from: 30, thin: false }, 'runs an over')
eq(perWicket(t), { value: 15, text: '15.0', from: 30, thin: false }, 'balls a wicket')
eq(average(t), { value: 22.5, text: '22.5', from: 30, thin: false }, 'average')
eq(strikeRate(t), { value: 150, text: '150', from: 30, thin: false }, 'strike rate')
eq(share(t.d ?? 0, 30), { value: 40, text: '40%', from: 30, thin: false }, 'dots')
eq(share(1, 30).text, '3%', 'a share is rounded')

// 29 balls are too few, 30 are enough. The figure stays, marked thin.
eq([MIN_BALLS, MIN_MATCHES], [30, 5], 'how many are enough')
eq(strikeRate({ r: 29, b: 29 }), { value: 100, text: '100', from: 29, thin: true }, '29 balls')
eq([perOver({ r: 1, b: 29 }).thin, average({ r: 1, b: 29, w: 1 }).thin, perWicket({ b: 29, w: 1 }).thin, share(1, 29).thin], [true, true, true, true], 'every rate on 29 balls')

// Nothing to divide by: a dash, never 0 or NaN. The server leaves out zeros.
eq(perOver({}), { value: null, text: '–', from: 0, thin: true }, 'no balls')
eq([strikeRate({}).text, share(0, 0).text, average({}).text, perWicket({}).text], ['–', '–', '–', '–'], 'no balls at all')
eq(average({ r: 80, b: 40 }), { value: null, text: '–', from: 40, thin: false }, 'never out')
eq(perWicket({ r: 80, b: 40 }), { value: null, text: '–', from: 40, thin: false }, 'no wicket')
eq(average({ b: 40, w: 1 }), { value: 0, text: '0.0', from: 40, thin: false }, 'out for nothing is a real 0')

// Win rate counts ties as matches, as the Account page does.
const record = (won: number, lost: number, tied = 0): SplitRecord => ({ matches: won + lost + tied, won, lost, tied, bat: {}, bowl: {} })
eq(winRate(record(3, 1, 1)), { value: 60, text: '60%', from: 5, thin: false }, 'a win rate')
eq(winRate(record(3, 1)).thin, true, '4 matches')
eq(winRate(record(0, 0)), { value: null, text: '–', from: 0, thin: true }, 'no matches')

// An exact half goes up, also where the computer's sum lands just under it.
eq([perOver({ r: 189, b: 120 }).text, perOver({ r: 249, b: 120 }).text, averageRating(116.1, 18, 18).text, winRate(record(23, 17)).text], ['9.5', '12.5', '6.5', '58%'], 'halves')
eq([perOver({ r: 188, b: 120 }).text, average({ r: 944, b: 600, w: 100 }).text, averageRating(116, 18, 18).text], ['9.4', '9.4', '6.4'], 'less than half goes down')

// The trend: total runs over total overs of ten matches, not the average of ten rates.
const match = (i: number, bat: Tally = { r: 40, b: 30 }): Recent => ({ matchId: `m${i}`, at: `2027-01-01T00:00:${String(i).padStart(2, '0')}Z`, outcome: 'W', bat, bowl: { r: 50, b: 30 } })
const matches = (n: number) => Array.from({ length: n }, (_, i) => match(i))
eq([trend([]).length, trend(matches(9)).length, trend(matches(10)).length, trend(matches(59)).length], [0, 0, 1, 50], 'points')
eq(trend(matches(10))[0], { matchId: 'm9', at: '2027-01-01T00:00:09Z', you: 8, them: 10 }, 'a point belongs to the last of its ten matches')
{
  // Nine matches of 60 runs off 30 balls and one all out for 6 off 6: 546 runs off 276 balls.
  const uneven = [match(0, { r: 6, b: 6 }), ...Array.from({ length: 9 }, (_, i) => match(i + 1, { r: 60, b: 30 }))]
  eq(trend(uneven)[0].you.toFixed(3), (546 / 46).toFixed(3), 'a short innings counts for less')
  eq(trend([...uneven, match(10, { r: 60, b: 30 })]).map((p) => p.you.toFixed(2)), ['11.87', '12.00'], 'the oldest match drops out')
}

// The chart's scale: even steps around the lines, never below 0.
const point = (you: number, them: number) => ({ matchId: '', at: '', you, them })
eq(rateTicks([point(8.8, 13.9), point(12, 10)]), [8, 10, 12, 14], 'steps of two')
eq(rateTicks([point(9.2, 9.9)]), [9, 10], 'steps of one')
eq(rateTicks([point(9, 9)]), [8, 9, 10], 'both the same')
eq(rateTicks([point(0, 1.5)]), [0, 1, 2], 'not below 0')
eq(rateTicks([point(2, 31)]), [0, 10, 20, 30, 40], 'far apart')

// Sorting: enough balls first, then too few, then nothing, whichever way it goes.
{
  const rows = [
    { id: 'none', t: {} }, { id: 'thin high', t: { r: 60, b: 20 } }, { id: 'low', t: { r: 30, b: 30 } },
    { id: 'high', t: { r: 60, b: 30 } }, { id: 'thin low', t: { r: 2, b: 20 } }, { id: 'also high', t: { r: 120, b: 60 } },
  ]
  const ids = (dir: 'asc' | 'desc') => sortRows(rows, (r) => strikeRate(r.t), dir).map((r) => r.id)
  eq(ids('desc'), ['high', 'also high', 'low', 'thin high', 'thin low', 'none'], 'highest first')
  eq(ids('asc'), ['low', 'high', 'also high', 'thin low', 'thin high', 'none'], 'lowest first')
  eq(rows[0].id, 'none', 'the rows it was given stay put')
  const outs = [{ id: 'never out', t: { r: 90, b: 60 } }, { id: 'thin', t: { r: 9, b: 9, w: 1 } }, { id: 'out', t: { r: 90, b: 60, w: 3 } }]
  eq(sortRows(outs, (r) => average(r.t), 'desc').map((r) => r.id), ['out', 'thin', 'never out'], 'a dash comes last even on enough balls')
}

// The address holds the filters. What it can't know is left out, not sent.
const read = (q: string) => readFilters(new URLSearchParams(q))
eq(read(''), {}, 'no filters')
eq(read('season=2&vs=bots&pitch=dusty&bat=second&tab=batting'), { season: '2', vs: 'bots', pitch: 'dusty', bat: 'second' }, 'all of them')
eq(read('season=before&vs=players&bat=first'), { season: 'before', vs: 'players', bat: 'first' }, 'the other values')
for (const q of ['season=0', 'season=-1', 'season=1.5', 'season=x', 'season=', 'season=01', 'vs=bot', 'vs=', 'pitch=mud', 'pitch=Green', 'pitch=toString', 'bat=1', 'bat=FIRST']) eq(read(q), {}, q)
eq(filterQuery({}), '', 'nothing to ask for')
eq(filterQuery({ season: 'before', pitch: 'green' }), '?season=before&pitch=green', 'a question for the server')
eq(clearFilters(new URLSearchParams('season=2&tab=batting&vs=bots&pitch=flat&bat=first')).toString(), 'tab=batting', 'clearing keeps the tab')

// The tab is in the address too. Anything unknown is the first one.
const tab = (q: string) => readTab(new URLSearchParams(q), true)
eq([tab(''), tab('tab=batting&vs=bots'), tab('tab=bowling'), tab('tab=fielding')], ['overview', 'batting', 'bowling', 'overview'], 'tabs')

// The team's rows: each phase, then pace and spin.
{
  const side = { phases: [{ r: 60, b: 60, w: 2, d: 30, 4: 5, 6: 1 }, { r: 20, b: 12 }, {}] as [Tally, Tally, Tally], pace: { r: 50, b: 40, w: 1 }, spin: { r: 30, b: 32, w: 1 } }
  const rows = teamRows(side, 'Against pace', 'Against spin')
  eq(TEAM_COLUMNS, ['Runs an over', 'Balls a wicket', 'Dots', 'Boundaries', 'Balls'], 'team columns')
  eq(rows.map((r) => [r.label, r.note]), [['Powerplay', 'Overs 1–2'], ['Middle', 'Overs 3–4'], ['Death', 'Over 5'], ['Against pace', undefined], ['Against spin', undefined]], 'team rows')
  eq(rows[0].figures.map((f) => f.text), ['6.0', '30.0', '50%', '10%', '60'], 'the powerplay')
  eq(rows[1].figures.map((f) => [f.text, f.thin]), [['10.0', true], ['–', true], ['0%', true], ['0%', true], ['12', false]], 'a few balls: the rates are thin, the balls are a fact')
  eq(rows[2].figures.map((f) => f.text), ['–', '–', '–', '–', '0'], 'never got there')
}

// The cricketers' rows.
{
  const who = (playerId: string, rest: Partial<SplitCricketer>): SplitCricketer => ({ playerId, name: playerId.toUpperCase(), country: 'IN', role: 'AR', ...rest })
  const all: SplitCricketer[] = [
    who('both', {
      bat: { innings: 3, all: { r: 60, b: 40, w: 2, d: 10, 4: 6, 6: 2 }, pace: { r: 45, b: 30, w: 1 }, spin: { r: 15, b: 10, w: 1 }, pitches: { flat: { r: 40, b: 24, w: 1 }, green: { r: 20, b: 16, w: 1, d: 8 } } },
      bowl: { innings: 2, all: { r: 24, b: 24, w: 0 }, pitches: {} },
    }),
    who('bowler', { bowl: { innings: 4, all: { r: 60, b: 48, w: 4, d: 24, 4: 3, 6: 3 }, pitches: { dusty: { r: 60, b: 48, w: 4 } } } }),
    who('run out', { bat: { innings: 1, all: { w: 1 }, pitches: {} } }),
    who('one wide', { bowl: { innings: 0, all: { r: 1 }, pitches: {} } }),
  ]
  const bat = battingRows(all), bowl = bowlingRows(all)
  eq(BATTING_COLUMNS, ['Runs', 'Average', 'Strike rate', 'Dots', 'Boundaries', 'v pace', 'v spin', 'Balls'], 'batting columns')
  eq(bat.map((r) => r.id), ['both', 'run out'], 'who only bowled is not a batter')
  eq(bat[0].figures.map((f) => f.text), ['60', '30.0', '150', '25%', '20%', '150', '150', '40'], 'a batter')
  eq(bat[0].figures.map((f) => f.thin), [false, false, false, false, false, false, true, false], 'each on its own balls: 10 of spin are too few')
  eq(bat.map((r) => r.note), ['Faced 30 balls of pace and 10 of spin.', 'Faced 0 balls of pace and 0 of spin.'], 'what v pace and v spin rest on')
  eq(bat[1].figures.map((f) => f.text), ['0', '0.0', '–', '–', '–', '–', '–', '0'], 'run out without facing')

  eq(BOWLING_COLUMNS, ['Wickets', 'Economy', 'Balls a wicket', 'Dots', 'Boundaries', 'Balls'], 'bowling columns')
  eq(bowl.map((r) => r.id), ['both', 'bowler'], 'one wide is not a bowler yet, as on the Account page')
  eq(bowl[1].figures.map((f) => f.text), ['4', '7.5', '12.0', '50%', '13%', '48'], 'a bowler')

  // On each pitch, in the order of the filter, only those played on.
  eq([PITCH_COLUMNS.batting, PITCH_COLUMNS.bowling], [['Runs', 'Average', 'Strike rate', 'Dots', 'Boundaries', 'Balls'], BOWLING_COLUMNS], 'pitch columns')
  eq(bat[0].pitches.map((p) => p.label), ['Green seamer', 'Flat road'], 'pitches')
  eq(bat[0].pitches[0].figures.map((f) => f.text), ['20', '20.0', '125', '50%', '0%', '16'], 'on green')
  eq(bowl[1].pitches.map((p) => [p.label, ...p.figures.map((f) => f.text)]), [['Dusty turner', '4', '7.5', '12.0', '0%', '0%', '48']], 'a bowler on dusty')
  eq([BATTING_COLUMNS.length, BOWLING_COLUMNS.length, TEAM_COLUMNS.length], [bat[0].figures.length, bowl[0].figures.length, 5], 'a figure for each heading')

  // Totals sort as they are, however few the balls.
  eq(sortRows(bat, (r) => r.figures[0], 'asc').map((r) => r.id), ['run out', 'both'], 'by runs')
}

console.log('splits ok')
