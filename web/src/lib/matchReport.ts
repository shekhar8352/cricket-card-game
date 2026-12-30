import { CENTRE, KEEPER, RELEASE, ROPE } from './fieldShape'
import { BALLS_PER_OVER, MAX_WICKETS, OVERS, computeLive, isExtra, rate, type BatLine, type BowlLine } from './matchState'
import { shownPercent } from './calls'
import { LABEL } from './caption'
import { APPROACH, FIELD, PHASES, phaseOf } from './strategy'
import type { Approach, BallEvent, FieldPlan, InningsResult } from '../types/engine'

/** A swing in your win chance smaller than this, in points, didn't decide anything. */
export const TURN_FROM = 10

export interface Tally {
  runs: number
  /** Legal balls. */
  balls: number
  wickets: number
  /** Legal balls without a run, wickets included. */
  dots: number
  fours: number
  sixes: number
}

export interface OverLine {
  over: number
  runs: number
  wickets: number
  /** The total after the over. */
  score: number
  bowlerId: string
  /** What each side called. Missing in older matches. */
  approach?: Approach
  field?: FieldPlan
}

/** A partnership: everything scored between two wickets. */
export interface Stand {
  /** The wicket that ended it, or would have. */
  wicket: number
  runs: number
  balls: number
  extras: number
  unbroken: boolean
  pair: { id: string; runs: number; balls: number }[]
}

/** One batter against one bowler. A run out isn't the bowler's wicket. */
export interface Duel extends Tally {
  batterId: string
  bowlerId: string
}

/** Where a shot ended, on the 200 by 200 ground of FieldSvg. */
export interface ShotMark {
  batterId: string
  x: number
  y: number
  kind: 'wicket' | 'six' | 'four' | 'runs'
  runs: number
  /** The part of the field, from the batter's own point of view, or who took a close catch. */
  zone: string
}

/** Everything hit to one part of the field. */
export interface ShotArea {
  zone: string
  shots: number
  runs: number
  fours: number
  sixes: number
  caught: number
}

export interface InningsReport {
  battingSide: string
  /** The overs that were bowled. */
  overs: OverLine[]
  /** As in PHASES; null for one that wasn't reached. */
  phases: (Tally | null)[]
  stands: Stand[]
  duels: Duel[]
  batters: BatLine[]
  bowlers: BowlLine[]
}

/** The over that moved your win chance the most. */
export interface Turn {
  innings: number
  over: number
  /** Your win chance before and after it, 0 to 100. */
  from: number
  to: number
  line: OverLine
}

/** Without the Super Over (innings 2 and 3). */
export function mainBalls(balls: BallEvent[]): BallEvent[] {
  return balls.filter((b) => b.innings < 2)
}

const emptyTally = (): Tally => ({ runs: 0, balls: 0, wickets: 0, dots: 0, fours: 0, sixes: 0 })

/** The batter's own runs. A completed run counts even if the next one ends in a run out. */
const offTheBat = (b: BallEvent) => (isExtra(b) ? 0 : b.runs)

/** The value for a key, made the first time it is asked for. */
function entry<K, V>(map: Map<K, V>, key: K, make: () => V): V {
  let v = map.get(key)
  if (v === undefined) map.set(key, (v = make()))
  return v
}

function count(t: Tally, b: BallEvent, runs: number, wicket: boolean) {
  t.runs += runs
  if (b.legal) {
    t.balls++
    if (b.runs === 0) t.dots++
  }
  if (wicket) t.wickets++
  if (b.outcome === 'four') t.fours++
  if (b.outcome === 'six') t.sixes++
}

function partnerships(balls: BallEvent[]): Stand[] {
  const stands: Stand[] = []
  let now: Stand | undefined
  for (const b of balls) {
    if (!now) {
      const ids = b.nonStrikerId ? [b.strikerId, b.nonStrikerId] : [b.strikerId]
      now = { wicket: stands.length + 1, runs: 0, balls: 0, extras: 0, unbroken: true, pair: ids.map((id) => ({ id, runs: 0, balls: 0 })) }
      stands.push(now)
    }
    now.runs += b.runs
    if (isExtra(b)) now.extras += b.runs
    const striker = now.pair.find((p) => p.id === b.strikerId)
    if (striker) striker.runs += offTheBat(b)
    if (b.legal) {
      now.balls++
      if (striker) striker.balls++
    }
    if (b.dismissal) {
      now.unbroken = false
      now = undefined
    }
  }
  return stands
}

/** Everything the report says about one innings of the main match, counted from its balls. */
export function inningsReport(innings: 0 | 1, battingSide: string, balls: BallEvent[]): InningsReport {
  const mine = balls.filter((b) => b.innings === innings)
  const overs = new Map<number, OverLine>()
  const phases: (Tally | null)[] = PHASES.map(() => null)
  const duels = new Map<string, Duel>()
  for (const b of mine) {
    const over = entry(overs, b.over, () => ({
      over: b.over, runs: 0, wickets: 0, score: 0, bowlerId: b.bowlerId, ...(b.approach && { approach: b.approach }), ...(b.field && { field: b.field }),
    }))
    over.runs += b.runs
    over.score = b.score
    if (b.dismissal) over.wickets++
    count((phases[phaseOf(b.over)] ??= emptyTally()), b, b.runs, !!b.dismissal)
    const duel = entry(duels, `${b.strikerId} ${b.bowlerId}`, () => ({ batterId: b.strikerId, bowlerId: b.bowlerId, ...emptyTally() }))
    count(duel, b, offTheBat(b), !!b.dismissal && b.dismissal.type !== 'run_out')
  }
  // The live scoreboard's own figures, so the two can't disagree. It takes any innings but 0 for the chase.
  const live = computeLive(mine)
  const st = innings === 0 ? live.first : live.second
  return {
    battingSide,
    overs: [...overs.values()],
    phases,
    stands: partnerships(mine),
    duels: [...duels.values()],
    batters: st ? [...st.batters.values()] : [],
    bowlers: st ? [...st.bowlers.values()] : [],
  }
}

/** Both innings' totals after each legal ball. firstOut and secondOut: a wicket fell on it. */
export interface ScorePoint {
  ball: number
  first?: number
  second?: number
  firstOut?: true
  secondOut?: true
}

/** The two scores as lines that start together. A wide counts with the ball bowled in its place. */
export function scoreLines(balls: BallEvent[]): ScorePoint[] {
  const points: ScorePoint[] = [{ ball: 0 }]
  for (const [innings, score, out] of [[0, 'first', 'firstOut'], [1, 'second', 'secondOut']] as const) {
    const mine = balls.filter((b) => b.innings === innings)
    if (mine.length === 0) continue
    points[0][score] = 0
    let ball = 0
    for (const b of mine) {
      if (!b.legal) continue
      ball++
      points[ball] ??= { ball }
      points[ball][score] = b.score
      if (b.dismissal) points[ball][out] = true
    }
    points[ball][score] = mine[mine.length - 1].score
  }
  return points
}

export interface ChaseRate {
  over: number
  rate: number
  required: number
}

/** The chase after each full over: the rate so far, and the rate needed from there. Ends with the chase. */
export function chaseRates(first: InningsReport, second: InningsReport): ChaseRate[] {
  const target = (first.overs[first.overs.length - 1]?.score ?? 0) + 1
  const fullOvers = Math.floor(second.bowlers.reduce((n, b) => n + b.balls, 0) / BALLS_PER_OVER)
  const out: ChaseRate[] = []
  let wickets = 0
  for (const o of second.overs.slice(0, Math.min(fullOvers, OVERS - 1))) {
    wickets += o.wickets
    if (o.score >= target || wickets >= MAX_WICKETS) break
    out.push({ over: o.over, rate: rate(o.score, (o.over + 1) * BALLS_PER_OVER), required: (target - o.score) / (OVERS - 1 - o.over) })
  }
  return out
}

/**
 * Your win chance after each ball of the main match, 0 to 100, from home's
 * numbers. null when the match has none, or not one for each ball.
 */
export function winCurve(balls: BallEvent[], homeWin: number[] | null | undefined, youAreHome: boolean): number[] | null {
  if (!homeWin || homeWin.length === 0 || homeWin.length !== mainBalls(balls).length) return null
  return homeWin.map((h) => (youAreHome ? h : 1 - h) * 100)
}

/**
 * The over with the biggest change in your win chance, or null if none reached
 * TURN_FROM. The first over of an innings is measured from after its first ball:
 * the match has no earlier number, and the break changes the conditions too.
 */
export function turningPoint(balls: BallEvent[], curve: number[], reports: InningsReport[]): Turn | null {
  const main = mainBalls(balls)
  let best: Omit<Turn, 'line'> | undefined
  for (let start = 0; start < main.length;) {
    const { innings, over } = main[start]
    let end = start
    while (end + 1 < main.length && main[end + 1].innings === innings && main[end + 1].over === over) end++
    const from = curve[over === 0 ? start : start - 1]
    const to = curve[end]
    if (!best || Math.abs(to - from) > Math.abs(best.to - best.from)) best = { innings, over, from, to }
    start = end + 1
  }
  if (!best || Math.abs(best.to - best.from) < TURN_FROM - 1e-9) return null
  const { innings, over } = best
  const line = reports[innings]?.overs.find((o) => o.over === over)
  return line ? { ...best, line } : null
}

/** Catches by the keeper and the bowler are recorded at the bat, so they go where the live field shows them. */
const CLOSE_CATCH: Record<string, { x: number; y: number; zone: string }> = {
  caught_behind: { ...KEEPER, zone: 'keeper' },
  caught_and_bowled: { ...RELEASE, zone: 'bowler' },
}

/** Scoring shots and catches, where the engine recorded them: angle 0 is behind the batter, distance 1 the rope. */
export function shotMarks(balls: BallEvent[], leftHanded: (batterId: string) => boolean): ShotMark[] {
  return mainBalls(balls).flatMap((b): ShotMark[] => {
    const close = CLOSE_CATCH[b.dismissal?.type ?? '']
    const caught = !!close || b.dismissal?.type === 'caught'
    if (isExtra(b) || (!caught && b.runs === 0)) return []
    const angle = (b.shot.angle * Math.PI) / 180
    const r = b.shot.distance * ROPE
    const across = Math.sin(angle) * (leftHanded(b.strikerId) ? -1 : 1)
    const kind = caught ? 'wicket' : b.outcome === 'four' || b.outcome === 'six' ? b.outcome : 'runs'
    const at = close ?? (b.shot.zone === 'keeper' ? CLOSE_CATCH.caught_behind : null) ?? { x: CENTRE + r * across, y: CENTRE - r * Math.cos(angle), zone: b.shot.zone }
    return [{ batterId: b.strikerId, ...at, kind, runs: b.runs }]
  })
}

/** The shots by part of the field, the most runs first. */
export function shotAreas(marks: ShotMark[]): ShotArea[] {
  const areas = new Map<string, ShotArea>()
  for (const m of marks) {
    const a = entry(areas, m.zone, () => ({ zone: m.zone, shots: 0, runs: 0, fours: 0, sixes: 0, caught: 0 }))
    a.shots++
    a.runs += m.runs
    if (m.kind === 'four') a.fours++
    if (m.kind === 'six') a.sixes++
    if (m.kind === 'wicket') a.caught++
  }
  return [...areas.values()].sort((a, b) => b.runs - a.runs || b.shots - a.shots)
}

/**
 * A saved innings with the batting and bowling figures counted from its balls.
 * The saved ones charge byes to the bowler and miss a run out batter's completed run.
 */
export function countedInnings(inn: InningsResult, innings: 0 | 1, balls: BallEvent[]): InningsResult {
  const { batters, bowlers } = inningsReport(innings, inn.battingSide, balls)
  if (bowlers.length === 0) return inn
  return {
    ...inn,
    batters: inn.batters.map((saved) => {
      const b = batters.find((x) => x.id === saved.cardId)
      return b ? { ...saved, runs: b.runs, balls: b.balls, fours: b.fours, sixes: b.sixes } : saved
    }),
    bowlers: inn.bowlers.map((saved) => {
      const b = bowlers.find((x) => x.id === saved.cardId)
      return b ? { ...saved, balls: b.balls, runs: b.runs, wickets: b.wickets } : saved
    }),
  }
}

const some = (n: number, one: string) => `${n} ${one}${n === 1 ? '' : 's'}`

/** A shot in words. */
export function shotText({ kind, runs, zone }: ShotMark): string {
  if (kind === 'wicket') return zone === 'keeper' ? 'Caught behind' : zone === 'bowler' ? 'Caught by the bowler' : `Caught at ${LABEL[zone] ?? zone}`
  const what = kind === 'runs' ? some(runs, 'run') : kind === 'four' ? 'Four' : 'Six'
  return `${what} ${zone === 'keeper' ? 'behind the stumps' : zone === 'pitch' ? 'on the pitch' : `to ${LABEL[zone] ?? zone}`}`
}

/** The turning point in words. ended: the match ended with that over, so the last chance is certain. */
export function turnText(t: Turn, youBat: boolean, ended: boolean): string {
  const { runs, wickets, approach, field } = t.line
  const did = [runs ? some(runs, 'run') : 'no runs', wickets && some(wickets, 'wicket')].filter(Boolean).join(', ')
  const from = shownPercent(t.from / 100, false)
  const to = shownPercent(t.to / 100, ended)
  const calls = approach && field && [APPROACH[approach].label, FIELD[field].label]
  return [
    `Over ${t.over + 1} of the ${t.innings === 0 ? 'first innings' : 'chase'}: ${did}.`,
    `Your chance ${t.to > t.from ? 'rose' : 'fell'} from ${from}% to ${to}%.`,
    calls && `You called ${calls[youBat ? 0 : 1]}, they called ${calls[youBat ? 1 : 0]}.`,
  ].filter(Boolean).join(' ')
}
