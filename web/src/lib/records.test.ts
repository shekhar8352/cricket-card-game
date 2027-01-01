import { askRecords, BOARD_GROUPS, boardView, countingNote, readRecordFilters, hasPlaces } from './records'
import type { Board, BoardPlace } from '../types/engine'

function eq(actual: unknown, expected: unknown, what: string) {
  if (JSON.stringify(actual) !== JSON.stringify(expected)) throw new Error(`${what}: expected ${JSON.stringify(expected)}, got ${JSON.stringify(actual)}`)
}

const row = (r: Partial<BoardPlace> = {}): BoardPlace => ({ place: 1, id: 'a', username: 'asha', me: false, matches: 12, runs: 0, balls: 0, wickets: 0, ...r })
const board = (key: Board['key'], r: Partial<BoardPlace> = {}, rest: Partial<Board> = {}, filling = false) => boardView({ key, top: [row(r)], ...rest }, 10, filling)
const line = (key: Board['key'], r: Partial<BoardPlace>) => {
  const { figure, detail } = board(key, r).rows[0]
  return [figure, detail]
}

// Each board in cricket's own way of writing it, with what it rests on.
eq(line('total', { runs: 88, wickets: 0 }), ['88/0', undefined], 'a total')
eq(line('score', { runs: 68, balls: 19, cricketer: { name: 'Jason Roy' } }), ['68 (19)', 'Jason Roy'], 'a score')
eq(line('spell', { wickets: 5, runs: 4, cricketer: { name: 'Lockie Ferguson' } }), ['5/4', 'Lockie Ferguson'], 'a spell')
eq(line('win', { by: 47 }), ['47 runs', undefined], 'a win')
eq(line('win', { by: 1 }), ['1 run', undefined], 'the smallest win')
eq(line('runs', { runs: 12345, matches: 210 }), ['12,345', '210 matches'], 'most runs')
eq(line('wickets', { wickets: 20, matches: 1 }), ['20', '1 match'], 'most wickets')
eq(line('sixes', { sixes: 40 }), ['40', '12 matches'], 'most sixes')
eq(line('rate', { runs: 580, balls: 300 }), ['11.6', '300 balls'], 'runs an over')
eq(line('economy', { runs: 189, balls: 120 }), ['9.5', '120 balls'], 'runs conceded an over, a half going up')
eq(line('score', { runs: 30, balls: 9 }), ['30 (9)', undefined], 'a cricketer without a name')

// What you still need, or that nobody is there yet.
eq(board('rate', {}, { needs: 6 }).note, 'You need 6 more matches.', 'matches you lack')
eq(board('rate', {}, { needs: 1 }).note, 'You need 1 more match.', 'one match')
eq(board('rate').note, undefined, 'nothing lacking')
eq(boardView({ key: 'rate', top: [], needs: 10 }, 10).note, 'No one has 10 matches yet. You need 10 more.', 'an empty rate board')
eq(boardView({ key: 'rate', top: [], needs: 10 }, 10).rows, [], 'no rows')
eq(boardView({ key: 'win', top: [] }, 10).note, 'No one yet.', 'an empty board')

// While older matches are being counted, what you lack isn't known.
eq([board('rate', {}, { needs: 6 }, true).note, boardView({ key: 'rate', top: [], needs: 10 }, 10, true).note], [undefined, 'No one yet.'], 'still counting')

// Your own row: marked in the list, or below it when you're outside the ten.
eq(board('runs', { me: true }).rows[0].me, true, 'you in the list')
eq(board('runs').you, undefined, 'you have no place')
{
  const you = board('runs', {}, { you: row({ place: 14, id: 'b', username: 'me', me: true, runs: 7 }) }).you
  eq([you?.place, you?.name, you?.figure, you?.me], [14, 'me', '7', true], 'you below the list')
}

// Every board the server sends is in a group, once.
eq(BOARD_GROUPS.flatMap((g) => g.boards), ['total', 'score', 'spell', 'win', 'runs', 'wickets', 'sixes', 'rate', 'economy'], 'the boards in order')

// This season first. All time has to be asked for, and lasts through a reload.
const read = (q: string) => readRecordFilters(new URLSearchParams(q))
eq([read(''), read('season=all'), read('season=2&vs=bots'), read('season=before')], [{}, { season: 'all' }, { season: '2', vs: 'bots' }, { season: 'before' }], 'the address')
eq([read('season=0'), read('season=x&vs=robots'), read('pitch=flat&bat=first')], [{}, {}, {}], 'values it does not know')
eq(askRecords({}, 3), { season: '3' }, 'nothing chosen: the season running')
eq(askRecords({}, null), {}, 'nothing chosen and no season: all time')
eq(askRecords({ season: 'all', vs: 'players' }, 3), { vs: 'players' }, 'all time')
eq(askRecords({ season: '1' }, 3), { season: '1' }, 'an earlier season')

// Old matches still being added. One that can't be counted doesn't keep the note up.
eq(countingNote({ filling: true, counted: 1200, played: 4300 }), '1,200 of 4,300 matches are counted so far. Older ones are added a few at a time.', 'while they are added')
eq(countingNote({ filling: false, counted: 4299, played: 4300 }), undefined, 'when the job is done')

// Nothing at all on any board: one message for the page and not nine.
eq(hasPlaces([]), false, 'no boards')
eq(hasPlaces([{ key: 'total', top: [] }, { key: 'rate', top: [], needs: 10 }]), false, 'nobody anywhere')
eq(hasPlaces([{ key: 'total', top: [] }, { key: 'economy', top: [row()] }]), true, 'somebody somewhere')
