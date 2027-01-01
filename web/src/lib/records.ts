import type { Board, BoardPlace, Records } from '../types/engine'
import { perOver, readFilters, total, type SplitFilters } from './splits'

/** The words on the nine boards. The server ranks the players (server/internal/stats/records.go). */

interface Group {
  title: string
  lede: (needed: number) => string
  boards: Board['key'][]
}

export const BOARD_GROUPS: Group[] = [
  { title: 'In one match', lede: () => 'Each player’s best.', boards: ['total', 'score', 'spell', 'win'] },
  { title: 'Added up', lede: () => 'Every match together, so these go to those who play most.', boards: ['runs', 'wickets', 'sixes'] },
  { title: 'Rates', lede: (needed) => `For players with ${needed} matches or more.`, boards: ['rate', 'economy'] },
]

const count = (n: number, one: string, many = `${one}s`) => `${n.toLocaleString()} ${n === 1 ? one : many}`
const matches = (n: number) => count(n, 'match', 'matches')
const rate = (p: BoardPlace) => ({ figure: perOver({ r: p.runs, b: p.balls }).text, detail: count(p.balls, 'ball') })

/** Each board's name, its figure and what stands under the player's name. */
const BOARDS: Record<Board['key'], { title: string; note?: string; line: (p: BoardPlace) => { figure: string; detail?: string } }> = {
  total: { title: 'Highest total', line: (p) => ({ figure: `${p.runs}/${p.wickets}` }) },
  score: { title: 'Best score', line: (p) => ({ figure: `${p.runs} (${p.balls})`, detail: p.cricketer?.name }) },
  spell: { title: 'Best spell', line: (p) => ({ figure: `${p.wickets}/${p.runs}`, detail: p.cricketer?.name }) },
  win: { title: 'Biggest win', note: 'Batting first', line: (p) => ({ figure: count(p.by ?? 0, 'run') }) },
  runs: { title: 'Most runs', line: (p) => ({ figure: total(p.runs).text, detail: matches(p.matches) }) },
  wickets: { title: 'Most wickets', line: (p) => ({ figure: total(p.wickets).text, detail: matches(p.matches) }) },
  sixes: { title: 'Most sixes', line: (p) => ({ figure: total(p.sixes).text, detail: matches(p.matches) }) },
  rate: { title: 'Runs an over', line: rate },
  economy: { title: 'Runs conceded an over', note: 'Lowest first', line: rate },
}

export interface BoardRow {
  place: number
  id: string
  name: string
  me: boolean
  figure: string
  detail?: string
}

export interface BoardView {
  title: string
  /** How the board is ordered, where its name doesn't say. */
  order?: string
  rows: BoardRow[]
  /** You, when you have a place below the rows. */
  you?: BoardRow
  /** What to say under the rows, or in their place. */
  note?: string
}

/** `filling`: older matches are still being counted, so how many you lack isn't known. */
export function boardView(b: Board, needed: number, filling = false): BoardView {
  const { title, note: order, line } = BOARDS[b.key]
  const row = (p: BoardPlace): BoardRow => ({ place: p.place, id: p.id, name: p.username, me: p.me, ...line(p) })
  const needs = filling ? 0 : b.needs
  const note = b.top.length === 0
    ? needs ? `No one has ${matches(needed)} yet. You need ${needs} more.` : 'No one yet.'
    : needs ? `You need ${needs} more ${needs === 1 ? 'match' : 'matches'}.` : undefined
  return { title, order, rows: b.top.map(row), you: b.you && row(b.you), note }
}

/** Whether anyone is on any board. */
export const hasPlaces = (boards: Board[]) => boards.some((b) => b.top.length > 0)

/** What to say while older matches are being counted. One that can't be counted doesn't keep it up. */
export const countingNote = (r: Pick<Records, 'filling' | 'counted' | 'played'>) =>
  r.filling ? `${r.counted.toLocaleString()} of ${matches(r.played)} are counted so far. Older ones are added a few at a time.` : undefined

export type RecordFilters = Pick<SplitFilters, 'season' | 'vs'>

/** The filters in the page's address. Without a season it shows the one running, so all time is "all". */
export function readRecordFilters(q: URLSearchParams): RecordFilters {
  const { season, vs } = readFilters(q)
  const chosen = q.get('season') === 'all' ? 'all' : season
  return { ...(chosen && { season: chosen }), ...(vs && { vs }) }
}

/** What to ask the server, where no season means all time. */
export function askRecords({ season, vs }: RecordFilters, running: number | null): RecordFilters {
  const asked = season === 'all' ? undefined : season ?? (running ? String(running) : undefined)
  return { ...(asked && { season: asked }), ...(vs && { vs }) }
}
