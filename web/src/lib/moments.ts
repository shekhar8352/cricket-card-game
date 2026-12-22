import type { BallEvent } from '../types/engine'
import { ballTiming } from './ballScene'
import { REVIEW_RESULT_MS, type PanelMode } from './calls'
import { cueWords } from './reviews'
import { BALLS_PER_OVER, MAX_BALLS, SUPER_OVER_WICKETS, standouts, type BatLine, type InningsState } from './matchState'

/** What a big moment over the pitch says. Phase 3 of the UI and motion revamp. */
export type MomentKind = 'four' | 'six' | 'wicket' | 'drop' | 'appeal' | 'review' | 'innings' | 'tie' | 'result'
export interface Moment {
  key: string
  /** The ball it belongs to, `${innings}-${seq}`; '' for the end of an innings or the match. */
  ball: string
  kind: MomentKind
  title: string
  line: string
  who?: string
  /** Good (true) or bad (false) for you; unset when it is neither. */
  forYou?: boolean
}

const OUT: Record<string, string> = {
  bowled: 'Bowled',
  lbw: 'LBW',
  caught: 'Caught',
  caught_behind: 'Caught behind',
  caught_and_bowled: 'Caught and bowled',
  stumped: 'Stumped',
  run_out: 'Run out',
}

const zone = (b: BallEvent) => b.shot.zone.replace(/_/g, ' ')

function dropLine(c: NonNullable<BallEvent['chance']>, b: BallEvent, name: (id: string) => string): string {
  if (c.type === 'caught_behind') return `${name(c.fielderId)} behind the stumps`
  if (c.type === 'caught_and_bowled') return `Return catch, ${name(c.fielderId)}`
  if (c.type === 'stumped') return name(c.fielderId)
  return `${name(c.fielderId)} at ${zone(b)}`
}

/**
 * The moment a settled ball makes, or null. A reviewed ball has none: the review's verdict says it.
 * Ranked as its scene is: a wicket, then a drop or missed stumping, then a six, then a four.
 * striker: the striker's line with this ball counted; the engine does not record which batter a run out removes.
 */
export function ballMoment(b: BallEvent, o: { name: (id: string) => string; striker: BatLine; youBat: boolean }): Moment | null {
  if (b.review?.reviewed) return null
  const ball = `${b.innings}-${b.seq}`
  const who = `${o.name(o.striker.id)} ${o.striker.runs} (${o.striker.balls})`
  const at = (kind: MomentKind, title: string, line: string, forYou: boolean, w?: string): Moment => ({ key: `${ball}-${kind}`, ball, kind, title, line, ...(w ? { who: w } : {}), forYou })
  if (b.dismissal) return at('wicket', OUT[b.dismissal.type] ?? 'Out', b.dismissal.text, !o.youBat, who)
  if (b.chance && !b.chance.converted) return at('drop', b.chance.type === 'stumped' ? 'Missed stumping' : 'Dropped', dropLine(b.chance, b, o.name), o.youBat)
  if (b.outcome === 'six') return at('six', 'Six', `Over ${zone(b)}`, o.youBat, who)
  if (b.outcome === 'four') return at('four', 'Four', `${b.shot.aerial ? 'Over' : 'To'} ${zone(b)}`, o.youBat, who)
  return null
}

/** How long the match's result shows over the pitch before the result page, at 1x. */
export const RESULT_CARD_MS = 2000

/**
 * How long an innings' last ball keeps its own card before the innings', tie's or result's card takes over.
 * A reviewed ball keeps its review's result for as long as that shows.
 */
export function lastBallHold(last: BallEvent | undefined, speed: number, still: boolean): number {
  if (!last) return 0
  return (last.review?.reviewed ? REVIEW_RESULT_MS : ballTiming(last, still).settle) / speed
}

/** The end of an innings: what it made, what the chase needs, and who stood out. */
export function inningsMoment(o: { made: InningsState; batted: string; chasing: string; superOver: boolean; name: (id: string) => string }): Moment {
  const { runs, wickets, innings } = o.made
  return {
    key: `innings-${innings}`,
    ball: '',
    kind: 'innings',
    title: `${o.batted} made ${runs}/${wickets}`,
    line: `${o.chasing} need ${runs + 1} off ${o.superOver ? BALLS_PER_OVER : MAX_BALLS} balls`,
    who: standouts(o.made, o.name),
  }
}

/** The main match ends level: a Super Over follows. */
export function tieMoment(runs: number): Moment {
  return { key: 'tie', ball: '', kind: 'tie', title: 'Scores level', line: `Both sides made ${runs}`, who: `Super Over: ${BALLS_PER_OVER} balls, ${SUPER_OVER_WICKETS} wickets` }
}

/** Who won. margin: the server's, as `won by 6 runs` or `won the Super Over`. */
export function resultMoment(r: { winner: string; margin: string }, youAreHome: boolean, opponent: string): Moment {
  const base = { key: 'result', ball: '', kind: 'result' as const }
  if (r.winner !== 'home' && r.winner !== 'away') return { ...base, title: 'Tied', line: 'Scores level' }
  const youWon = (r.winner === 'home') === youAreHome
  return { ...base, title: `${youWon ? 'You' : opponent} won`, line: r.margin.replace(/^won /, ''), forYou: youWon }
}

/**
 * Whether a ball's moment shows: over its own ball, until the next ball, a reveal, a review or a call takes the pitch.
 * A wicket's stays while the next batter is picked.
 */
export function momentShows(o: { moment: Moment | null; current?: BallEvent; inPlay: boolean; underReview: boolean; reveal: boolean; mode: PanelMode }): boolean {
  if (!o.moment || !o.current || o.moment.ball !== `${o.current.innings}-${o.current.seq}`) return false
  if (o.inPlay || o.underReview || o.reveal) return false
  return o.mode === 'none' || (o.mode === 'batter' && o.moment.kind === 'wicket')
}

/** An appeal, then the umpire's decision on it, each for half of the appeal's time. Neither is good or bad for you yet. */
export function appealMoments(kind: 'lbw' | 'caught_behind', out: boolean, ball: string): [Moment, Moment] {
  return [
    { key: `${ball}-appeal`, ball, kind: 'appeal', title: 'How’s that?', line: kind === 'lbw' ? 'LBW appeal' : 'Caught behind appeal' },
    { key: `${ball}-call`, ball, kind: out ? 'wicket' : 'appeal', title: out ? 'Out' : 'Not out', line: 'Umpire’s decision' },
  ]
}

/** What a reviewed ball's replay showed, or null when there is no review or its hint isn't known. */
export function replayMoment(b: BallEvent): Moment | null {
  const line = b.review ? cueWords(b.review.cue) : ''
  if (!line) return null
  const ball = `${b.innings}-${b.seq}`
  return { key: `${ball}-replay`, ball, kind: 'review', title: 'Replay', line }
}

/** What a review came to: reviewResult's words, good or bad for you. */
export function verdictMoment(b: BallEvent, r: { title: string; detail: string; good: boolean }): Moment {
  const ball = `${b.innings}-${b.seq}`
  return { key: `${ball}-verdict`, ball, kind: 'review', title: r.title, line: r.detail, forYou: r.good }
}
