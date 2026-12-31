import type { Approach, FieldPlan, Led, Meeting, OnPath, Plan, Results, TacticsSplits, Used } from '../types/engine'
import { bestApproachVs, bestFieldVs } from './captaincy'
import { ROLE_LABEL } from './labels'
import { pathName } from './paths'
import { averageRating, perOver, perWicket, total, winRate, type Figure, type TeamRow } from './splits'
import { APPROACH, FIELD } from './strategy'

/**
 * The sums behind the Tactics tab. The server sends counts
 * (server/internal/stats/tactics.go) and the rates are worked out here.
 */

/** Whose calls to look at: everyone's, the player's own, or their captain's. */
export type Caller = 'all' | 'you' | 'captain'

export const CALLERS: { key: Caller; label: string }[] = [
  { key: 'all', label: 'Every over' },
  { key: 'you', label: 'Yours' },
  { key: 'captain', label: 'Captain’s' },
]

/** The choice in the page's address. */
export const readCaller = (q: URLSearchParams): Caller => CALLERS.find((c) => c.key === q.get('calls'))?.key ?? 'all'

/** The overs in which one call met another. */
export interface GridCell {
  theirs: string
  label: string
  runs: Figure
  wickets: number
  balls: number
  overs: number
  /** Your call is the best reply to theirs. */
  read: boolean
}

export interface GridRow {
  mine: string
  label: string
  cells: GridCell[]
}

const STEPS = ['defend', 'balanced', 'attack'] as const

const isRead = (mine: Approach | FieldPlan, theirs: Approach | FieldPlan, batting: boolean) => (batting ? bestApproachVs(theirs) : bestFieldVs(theirs)) === mine

/** Each of your calls against each of theirs, also those that never met. */
export function callGrid(all: Meeting[], batting: boolean, caller: Caller): GridRow[] {
  const [ours, others] = batting ? [APPROACH, FIELD] : [FIELD, APPROACH]
  return STEPS.map((mine) => ({
    mine,
    label: ours[mine].label,
    cells: STEPS.map((theirs) => {
      const sum = { r: 0, b: 0, w: 0 }
      let overs = 0
      for (const m of all) {
        if (m.mine !== mine || m.theirs !== theirs || (caller !== 'all' && m.own !== (caller === 'you'))) continue
        overs += m.overs
        for (const k of ['r', 'b', 'w'] as const) sum[k] += m.tally[k] ?? 0
      }
      return { theirs, label: others[theirs].label, runs: perOver(sum), wickets: sum.w, balls: sum.b, overs, read: isRead(mine, theirs, batting) }
    }),
  }))
}

/** How many of the overs the player called, and not their captain. */
export function ownShare(all: Meeting[]): { own: number; overs: number } {
  return all.reduce((n, m) => ({ own: n.own + (m.own ? m.overs : 0), overs: n.overs + m.overs }), { own: 0, overs: 0 })
}

const BANDS = [
  { label: '0 to 2', from: 0, to: 2 },
  { label: '3 or 4', from: 3, to: 4 },
  { label: '5 or more', from: 5, to: Infinity },
]

const addUp = (all: Results[]) => {
  const sum = { matches: 0, won: 0, lost: 0, tied: 0 }
  for (const r of all) for (const k of ['matches', 'won', 'lost', 'tied'] as const) sum[k] += r[k]
  return sum
}

/** How matches went by the number of good reads in them. A band without a match has no record. */
export function readBands(reads: Record<string, Results>): { label: string; record?: Results }[] {
  return BANDS.map(({ label, from, to }) => {
    const sum = addUp(Object.entries(reads).filter(([n]) => Number(n) >= from && Number(n) <= to).map(([, r]) => r))
    return sum.matches ? { label, record: sum } : { label }
  })
}

/** What a card or masterstroke is compared with: every over batting, or bowling. */
export function everyOver(t: Pick<TacticsSplits, 'batting' | 'bowling' | 'reads'>, bat: boolean): Omit<Used, 'code' | 'bat'> {
  const met = bat ? t.batting : t.bowling
  const tally = { r: 0, b: 0, w: 0 }
  for (const m of met) for (const k of ['r', 'b', 'w'] as const) tally[k] += m.tally[k] ?? 0
  return { ...ownShare(met), tally, results: addUp(Object.values(t.reads)) }
}

/** The biggest first. Those that are equal stay as they came. */
const most = <T>(all: T[], by: (x: T) => number) => all.toSorted((a, b) => by(b) - by(a))

export const USED_COLUMNS = ['Overs', 'You chose', 'Runs an over', 'Balls a wicket', 'Matches', 'Won']

/** The cards or masterstrokes played when batting, or when bowling, after every over there. Empty when there were none. */
export function usedRows(all: Used[], bat: boolean, every: Omit<Used, 'code' | 'bat'>, name: (code: string) => string): TeamRow[] {
  const row = (label: string, u: Omit<Used, 'code' | 'bat'>): TeamRow => ({
    label, figures: [total(u.overs), total(u.own), perOver(u.tally), perWicket(u.tally), total(u.results.matches), winRate(u.results)],
  })
  const here = all.filter((u) => u.bat === bat)
  return here.length ? [row('Every over', every), ...most(here, (u) => u.overs).map((u) => row(name(u.code), u))] : []
}

export const CAPTAIN_COLUMNS = ['Matches', 'Won', 'Average rating']

export const captainRows = (all: Led[]): TeamRow[] =>
  most(all, (c) => c.results.matches).map(({ name, ratingSum, results: r }) => ({
    label: name || 'Retired cricketer', figures: [total(r.matches), winRate(r), averageRating(ratingSum, r.matches, r.matches)],
  }))

export const PATH_COLUMNS = ['Cards fielded', 'Matches', 'Won', 'Average rating']

/** Roles share the names of some paths, so each row says its role. */
export const pathRows = (all: OnPath[]): TeamRow[] =>
  most(all, (p) => p.cards).map(({ role, path, cards, ratingSum, results: r }) => ({
    label: pathName(path) || path.replaceAll('_', ' '), note: ROLE_LABEL[role], figures: [total(cards), total(r.matches), winRate(r), averageRating(ratingSum, cards, r.matches)],
  }))

export const PLAN_COLUMNS = ['Used', 'Won']

export const planRows = (all: Plan[], name: (code: string) => string): TeamRow[] =>
  most(all, (p) => p.results.matches).map(({ code, bat, results: r }) => ({ label: name(code), note: bat ? 'Batting' : 'Bowling', figures: [total(r.matches), winRate(r)] }))
