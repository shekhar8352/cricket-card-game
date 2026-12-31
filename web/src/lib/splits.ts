import type { Pitch, Recent, Results, SplitCricketer, SplitSide, SplitSkill, Tally } from '../types/engine'
import { PHASES } from './strategy'

/**
 * The sums behind the Stats page. The server sends counts
 * (server/internal/stats/splits.go) and the rates are worked out here.
 */

/** Below these a figure says little: it is greyed and sorts after the rest. */
export const MIN_BALLS = 30
export const MIN_MATCHES = 5

export interface Figure {
  /** Null when there is nothing to divide by, shown as a dash. */
  value: number | null
  text: string
  /** The balls or matches it rests on. */
  from: number
  thin: boolean
}

function figure(value: number, from: number, enough: number, write: (n: number) => string): Figure {
  const ok = Number.isFinite(value)
  return { value: ok ? value : null, text: ok ? write(value) : '–', from, thin: from < enough }
}

/** Halves go up. The nudge is for those that come out a hair too small, such as 189 / 120 * 6. */
const round = (n: number) => Math.round(n + 1e-9)
const oneDecimal = (n: number) => (round(n * 10) / 10).toFixed(1)
const whole = (n: number) => String(round(n))
const percent = (n: number) => `${round(n)}%`
/** 0 of 0 and 5 of 0 are both nothing to go by. */
const ratio = (n = 0, of = 0) => (of ? n / of : NaN)

export const perOver = (t: Tally) => figure(ratio(t.r, t.b) * 6, t.b ?? 0, MIN_BALLS, oneDecimal)
/** Balls for each wicket. */
export const perWicket = (t: Tally) => figure(ratio(t.b, t.w), t.b ?? 0, MIN_BALLS, oneDecimal)
export const average = (t: Tally) => figure(ratio(t.r, t.w), t.b ?? 0, MIN_BALLS, oneDecimal)
export const strikeRate = (t: Tally) => figure(ratio(t.r, t.b) * 100, t.b ?? 0, MIN_BALLS, whole)
/** Dots or boundaries among the balls. */
export const share = (n: number, balls: number) => figure(ratio(n, balls) * 100, balls, MIN_BALLS, percent)
export const winRate = (r: Results) => figure(ratio(r.won, r.matches) * 100, r.matches, MIN_MATCHES, percent)
/** The match ratings of some cards. It rests on the matches they were in. */
export const averageRating = (sum: number, cards: number, matches: number) => figure(ratio(sum, cards), matches, MIN_MATCHES, oneDecimal)
/** A plain total: a fact, however few the balls. */
export const total = (n = 0): Figure => ({ value: n, text: n.toLocaleString(), from: n, thin: false })

/** Matches in each point of the trend. */
export const TREND_MATCHES = 10

export interface TrendPoint {
  /** The last of the matches it averages. */
  matchId: string
  at: string
  you: number
  them: number
}

/** Runs an over in each run of ten matches: all their runs over all their overs. */
export function trend(recent: Recent[]): TrendPoint[] {
  return recent.slice(TREND_MATCHES - 1).map((last, i) => {
    const rate = (side: 'bat' | 'bowl') => {
      const sum = { r: 0, b: 0 }
      for (const m of recent.slice(i, i + TREND_MATCHES)) {
        sum.r += m[side].r ?? 0
        sum.b += m[side].b ?? 0
      }
      return perOver(sum).value ?? 0
    }
    return { matchId: last.matchId, at: last.at, you: rate('bat'), them: rate('bowl') }
  })
}

/** Even steps, five at most, that take in every point of the trend. */
export function rateTicks(points: TrendPoint[]): number[] {
  const all = points.flatMap((p) => [p.you, p.them])
  let low = Math.min(...all), high = Math.max(...all)
  if (low === high) [low, high] = [Math.max(0, low - 1), high + 1]
  const steps = (size: number) => [Math.floor(low / size), Math.ceil(high / size)]
  const size = [1, 2, 5, 10].find((n) => steps(n)[1] - steps(n)[0] <= 4) ?? 20
  const [from, to] = steps(size)
  return Array.from({ length: to - from + 1 }, (_, i) => (from + i) * size)
}

export const PITCHES: { code: Pitch; label: string }[] = [
  { code: 'balanced', label: 'Balanced' },
  { code: 'green', label: 'Green seamer' },
  { code: 'dusty', label: 'Dusty turner' },
  { code: 'flat', label: 'Flat road' },
]

const dots = (t: Tally) => share(t.d ?? 0, t.b ?? 0)
const boundaries = (t: Tally) => share((t[4] ?? 0) + (t[6] ?? 0), t.b ?? 0)

export interface TeamRow {
  label: string
  note?: string
  /** One for each heading. */
  figures: Figure[]
}

export const TEAM_COLUMNS = ['Runs an over', 'Balls a wicket', 'Dots', 'Boundaries', 'Balls']

/** The team in each phase, then against each kind of bowling or with it. */
export function teamRows(side: SplitSide, pace: string, spin: string): TeamRow[] {
  const figures = (t: Tally) => [perOver(t), perWicket(t), dots(t), boundaries(t), total(t.b)]
  return [
    ...PHASES.map((p, i) => ({ label: p.label, note: p.overs, figures: figures(side.phases[i]) })),
    { label: pace, figures: figures(side.pace) },
    { label: spin, figures: figures(side.spin) },
  ]
}

export interface CricketerRow {
  id: string
  name: string
  figures: Figure[]
  /** The same on each pitch they have played on. */
  pitches: TeamRow[]
  /** The balls that v pace and v spin rest on, which have no column. */
  note?: string
}

export const BATTING_COLUMNS = ['Runs', 'Average', 'Strike rate', 'Dots', 'Boundaries', 'v pace', 'v spin', 'Balls']
export const BOWLING_COLUMNS = ['Wickets', 'Economy', 'Balls a wicket', 'Dots', 'Boundaries', 'Balls']
/** Pace and spin aren't counted pitch by pitch. */
export const PITCH_COLUMNS = { batting: BATTING_COLUMNS.filter((c) => !c.startsWith('v ')), bowling: BOWLING_COLUMNS }

const batted = (t: Tally) => [total(t.r), average(t), strikeRate(t), dots(t), boundaries(t)]
const bowled = (t: Tally) => [total(t.w), perOver(t), perWicket(t), dots(t), boundaries(t), total(t.b)]
const onPitches = (skill: SplitSkill, figures: (t: Tally) => Figure[]): TeamRow[] =>
  PITCHES.flatMap(({ code, label }) => {
    const t = skill.pitches[code]
    return t ? [{ label, figures: figures(t) }] : []
  })

export const battingRows = (all: SplitCricketer[]): CricketerRow[] =>
  all.flatMap(({ playerId, name, bat }) => (bat ? [{
    id: playerId, name,
    figures: [...batted(bat.all), strikeRate(bat.pace ?? {}), strikeRate(bat.spin ?? {}), total(bat.all.b)],
    pitches: onPitches(bat, (t) => [...batted(t), total(t.b)]),
    note: `Faced ${bat.pace?.b ?? 0} ${bat.pace?.b === 1 ? 'ball' : 'balls'} of pace and ${bat.spin?.b ?? 0} of spin.`,
  }] : []))

/** Someone who has bowled only a wide has no legal ball yet, and isn't here. */
export const bowlingRows = (all: SplitCricketer[]): CricketerRow[] =>
  all.flatMap(({ playerId, name, bowl }) => (bowl?.all.b ? [{ id: playerId, name, figures: bowled(bowl.all), pitches: onPitches(bowl, bowled) }] : []))

const TABS = [
  { key: 'overview', label: 'Overview' },
  { key: 'batting', label: 'Batting' },
  { key: 'bowling', label: 'Bowling' },
  { key: 'tactics', label: 'Tactics' },
] as const
export type StatsTab = (typeof TABS)[number]['key']

/** Tactics are only for their owner. */
export const tabsFor = (own: boolean) => TABS.filter((t) => own || t.key !== 'tactics')

/** The tab in the page's address. */
export const readTab = (q: URLSearchParams, own: boolean): StatsTab => tabsFor(own).find((t) => t.key === q.get('tab'))?.key ?? 'overview'

export interface SplitFilters {
  /** "before" Season 1, or a season's number. */
  season?: string
  vs?: 'bots' | 'players'
  pitch?: Pitch
  bat?: 'first' | 'second'
}

const FILTERS = ['season', 'vs', 'pitch', 'bat'] as const

/** The filters in the page's address. Values it doesn't know are ignored. */
export function readFilters(q: URLSearchParams): SplitFilters {
  const one = <T extends string>(name: string, known: readonly T[]) => known.find((v) => v === q.get(name))
  const season = q.get('season') ?? ''
  const vs = one('vs', ['bots', 'players'])
  const pitch = PITCHES.find((p) => p.code === q.get('pitch'))?.code
  const bat = one('bat', ['first', 'second'])
  return {
    ...(/^(before|[1-9]\d*)$/.test(season) && { season }),
    ...(vs && { vs }),
    ...(pitch && { pitch }),
    ...(bat && { bat }),
  }
}

/** The same filters as a question for the server. */
export function filterQuery(f: SplitFilters): string {
  const q = new URLSearchParams()
  for (const name of FILTERS) if (f[name]) q.set(name, f[name])
  return q.size ? `?${q}` : ''
}

/** The address without its filters. */
export function clearFilters(q: URLSearchParams): URLSearchParams {
  const rest = new URLSearchParams(q)
  for (const name of FILTERS) rest.delete(name)
  return rest
}

/** Sorts by a figure. Those on too few balls come after the rest, and dashes last, whichever way it goes. */
export function sortRows<T>(rows: T[], by: (row: T) => Figure, dir: 'asc' | 'desc'): T[] {
  const place = (f: Figure) => (f.value === null ? 2 : f.thin ? 1 : 0)
  return rows
    .map((row) => ({ row, f: by(row) }))
    .sort((a, b) => place(a.f) - place(b.f) || ((a.f.value ?? 0) - (b.f.value ?? 0)) * (dir === 'asc' ? 1 : -1))
    .map((x) => x.row)
}
