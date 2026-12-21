import type { Approach, BallEvent, CallBody, FieldPlan, MatchDTO, OverRef, PendingCall, PendingReview } from '../types/engine'
import { APPROACH, FIELD } from './strategy'

/** Matches played on calls, over by over (flow 2). Older matches replay a pre-played innings. */
export function usesCalls(m?: { flowVersion?: number }): boolean {
  return (m?.flowVersion ?? 1) >= 2
}

/** A win chance as a whole percent, held between min and max until the result is final. Mirrors engine.ShownPercent. */
export function shownPercent(p: number, final: boolean, min = 1, max = 99): number {
  const v = Math.floor(p * 100 + 0.5 + 1e-9)
  const [lo, hi] = final ? [0, 100] : [min, max]
  return Math.max(lo, Math.min(hi, v))
}

/** The win chance in plain words, e.g. "about 6 in 10". */
export function plainChance(percent: number): string {
  // 95 would round to "10 in 10", so the ends start at 5 and 95.
  if (percent <= 5) return 'less than 1 in 10'
  if (percent >= 95) return 'more than 9 in 10'
  return `about ${Math.round(percent / 10)} in 10`
}

/**
 * Your chance of winning after the last shown ball, from home's numbers.
 * null before the first ball and for Super Over balls, which have no number.
 */
export function winChanceAt(homeWin: number[] | null | undefined, shownCount: number, youAreHome: boolean): number | null {
  if (!homeWin || shownCount === 0 || shownCount > homeWin.length) return null
  const h = homeWin[shownCount - 1]
  return youAreHome ? h : 1 - h
}

/** The first ball of an over, wides and no-balls included. */
export function isOverStart(prev: BallEvent | undefined, b: BallEvent): boolean {
  return !prev || prev.innings !== b.innings || prev.over !== b.over
}

/** Both sides' calls for an over, as shown before its first ball. */
export interface RevealView {
  innings: number
  over: number
  approach?: Approach
  field?: FieldPlan
  bowlerId: string
  masterstroke?: string
  masterstrokeBy?: 'bat' | 'bowl'
  bowlStroke?: string
  counter?: string
  /** The bot read the call the player left to their captain. */
  botRead: boolean
}

/** The reveal for the over that b opens. */
export function revealFor(b: BallEvent, botReads?: OverRef[] | null): RevealView {
  return {
    innings: b.innings, over: b.over, approach: b.approach, field: b.field, bowlerId: b.bowlerId,
    masterstroke: b.masterstroke, masterstrokeBy: b.masterstrokeBy, bowlStroke: b.bowlStroke, counter: b.counter,
    botRead: !!botReads?.some((r) => r.innings === b.innings && r.over === b.over),
  }
}

/**
 * The opponent's most common call in the role they play now, counted per over
 * of the main match (innings 0 and 1). A tie goes to the latest of the tied calls.
 */
export function opponentTendency(
  balls: BallEvent[], opponentBatsIn: (innings: number) => boolean, role: 'bat' | 'bowl',
): { value: string; count: number; overs: number } | null {
  const counts = new Map<string, number>()
  const latest = new Map<string, number>()
  let overs = 0
  balls.forEach((b, i) => {
    if (b.innings > 1 || !isOverStart(balls[i - 1], b)) return
    if (opponentBatsIn(b.innings) !== (role === 'bat')) return
    const v = role === 'bat' ? b.approach : b.field
    if (!v) return
    overs++
    counts.set(v, (counts.get(v) ?? 0) + 1)
    latest.set(v, overs)
  })
  let best: string | null = null
  for (const [v, n] of counts) {
    const b = best == null ? 0 : counts.get(best)!
    if (best == null || n > b || (n === b && latest.get(v)! > latest.get(best)!)) best = v
  }
  return best == null ? null : { value: best, count: counts.get(best)!, overs }
}

export type PanelMode = 'none' | 'over' | 'batter' | 'review' | 'waiting'

/** What the docked call panel shows once the known balls have played. */
export function panelMode(m: Pick<MatchDTO, 'flowVersion' | 'status' | 'pending'>, playbackDone: boolean): PanelMode {
  const p = m.pending
  if (!usesCalls(m) || m.status !== 'AWAITING_CALL' || !p || !playbackDone) return 'none'
  if (!p.yourTurn) return 'waiting'
  if (p.kind === 'next_batter') return 'batter'
  return p.kind
}

/** Your open call has a running timer: any call against a person, and a review against the bot too. */
export function ownCallTimed(m: Pick<MatchDTO, 'isBot' | 'pending'>): boolean {
  const p = m.pending
  return !!p?.yourTurn && !p.answered && (!m.isBot || p.kind === 'review')
}

const CUE: Record<string, string> = {
  outside_leg: 'it pitched outside leg',
  inside_edge: 'an inside edge',
  hitting_stumps: 'it was hitting the stumps',
  faint_edge: 'a faint edge',
  no_edge: 'no edge',
}

/** The close call in words for the side that may review it. */
export function closeCallView(r: PendingReview, batter: string, bowler: string): { title: string; detail: string } {
  const lbw = r.kind === 'lbw'
  const cue = CUE[r.cue] ? ` ${cueLine(r.cue)}` : ''
  if (r.onFieldOut) return { title: `Given out ${lbw ? 'lbw' : 'caught behind'}`, detail: `${batter}, facing ${bowler}.${cue}` }
  return { title: 'Given not out', detail: `Your ${lbw ? 'lbw' : 'caught-behind'} appeal against ${batter}.${cue}` }
}

const cueLine = (cue: string) => (CUE[cue] ? `The replay suggests ${CUE[cue]}.` : '')

export type Selection =
  | { captain: true }
  | { approach?: Approach; field?: FieldPlan; nextBowler?: string; stroke?: boolean; batter?: string; review?: boolean }

/** The request body for a call: only what was chosen. */
export function callBody(seq: number, sel: Selection): CallBody {
  if ('captain' in sel) return { seq, captain: true }
  const body: CallBody = { seq }
  if (sel.approach) body.approach = sel.approach
  if (sel.field) body.field = sel.field
  if (sel.nextBowler) body.nextBowler = sel.nextBowler
  if (sel.stroke) body.stroke = true
  if (sel.batter) body.batter = sel.batter
  if (sel.review != null) body.review = sel.review
  return body
}

/** stale or already: the call was settled elsewhere (a timeout, another tab); refetch quietly. */
export function callErrorKind(e: Error): 'stale' | 'already' | 'failed' {
  if (e.message.includes('no longer open')) return 'stale'
  if (e.message.includes('already made')) return 'already'
  return 'failed'
}

export const REVEAL_MS = 1800

/**
 * How long the last ball lingers before the next one, and how long the reveal
 * holds before an over's first ball (matches on calls only, main match only:
 * the Super Over is played on picks, not calls).
 */
export function playbackDelay(last: BallEvent | undefined, next: BallEvent | undefined, speed: 1 | 2, reveals: boolean): { linger: number; reveal: number } {
  const base = speed === 2 ? 750 : 1500
  let linger = base
  if (last && next && last.innings !== next.innings) linger = base * 3.5
  else if (last && (last.outcome === 'wicket' || last.outcome === 'six')) linger = base * 1.7
  else if (last && (last.outcome === 'four' || (last.chance && !last.chance.converted))) linger = base * 1.4
  const reveal = reveals && next && next.innings < 2 && isOverStart(last, next) ? REVEAL_MS / speed : 0
  return { linger, reveal }
}

/**
 * Which side "read" the other: its call was the published counter to theirs.
 * A Balanced field has no counter. Balanced batting has one: Working the gaps,
 * against Protect the rope.
 */
export function readSides(approach?: Approach, field?: FieldPlan): { bat: boolean; bowl: boolean } {
  if (!approach || !field || field === 'balanced') return { bat: false, bowl: false }
  if (approach === 'balanced') return { bat: field === 'defend', bowl: false }
  const bat = approach === field // Play safe vs Protect the rope, Go big vs Attack
  return { bat, bowl: !bat }
}

/**
 * Where playback starts when the page opens. A match on calls that isn't over
 * starts at the first ball of the latest over: you've seen the rest, and the
 * call timer only allows for that over's balls. Anything else replays from ball 1.
 */
export function resumeIndex(balls: BallEvent[], calls: boolean, complete: boolean): number {
  if (!calls || complete || balls.length === 0) return 0
  const last = balls[balls.length - 1]
  const i = balls.findIndex((b) => b.innings === last.innings && b.over === last.over)
  return i < 0 ? 0 : i
}

/**
 * The ball playback starts at, or null to wait. It waits for match data fetched
 * after the page opened: the live socket sends the ball log first and the cache
 * may be stale, and either would pick the wrong start. Against a person, with
 * your own call open, it goes straight to the call: its timer is running.
 */
export function startIndex(o: { ready: boolean; balls: BallEvent[]; calls: boolean; complete: boolean; ownCallOpen: boolean }): number | null {
  if (!o.ready) return null
  if (o.calls && !o.complete && o.ownCallOpen) return o.balls.length
  return resumeIndex(o.balls, o.calls, o.complete)
}

/** What a screen reader hears as a call's timer runs down: only at 10 and 5 seconds. */
export function countdownCue(seconds: number | null): string {
  if (seconds == null || seconds <= 0 || seconds > 10) return ''
  return seconds <= 5 ? 'About 5 seconds left' : 'About 10 seconds left'
}

/** The line shown while the other side makes its call. */
export function waitingLine(p: PendingCall, opponent: string): string {
  if (p.answered) return `Call locked in. Waiting for ${opponent}.`
  if (p.kind === 'review') return `${opponent} is deciding whether to review.`
  return p.kind === 'next_batter' ? `${opponent} is picking their next batter.` : `Waiting for ${opponent}’s call.`
}

/** Announced once when a call opens or changes state. */
export function callCue(mode: PanelMode, p: PendingCall, opponent: string, isBot: boolean, outName?: string): string {
  const timer = isBot ? '' : ' Your captain decides if time runs out.'
  if (mode === 'over') return `Your call for over ${p.over + 1}.${timer}`
  if (mode === 'batter') return `Pick your next batter.${outName ? ` ${outName} is out.` : ''}${timer}`
  if (mode === 'review') {
    const title = p.review ? closeCallView(p.review, '', '').title : ''
    const call = title ? [`${title}.`, cueLine(p.review!.cue)].filter(Boolean).join(' ') : 'Review the call?'
    return `${call} The umpire’s call stands if time runs out.`
  }
  if (mode === 'waiting') return waitingLine(p, opponent)
  return ''
}

/** Announced when both calls are revealed. */
export function revealSummary(r: RevealView, youBat: boolean, opponent: string, isBot: boolean): string {
  const bat = r.approach ? APPROACH[r.approach].label : 'Balanced'
  const bowl = r.field ? FIELD[r.field].label : 'Balanced'
  const [yours, theirs] = youBat ? [bat, bowl] : [bowl, bat]
  return `Over ${r.over + 1}. You: ${yours}. ${opponent}: ${theirs}.${r.counter ? ` ${r.counter}.` : ''}${isBot && r.botRead ? ' The bot read your captain’s call.' : ''}`
}

/** Shown while your captain makes the rest of your calls. States what happened, without blame. */
export function handedLine(captainPlays?: '' | 'finish' | 'missed' | 'idle', missedInARow?: number): string {
  if (!captainPlays) return ''
  if (captainPlays === 'missed') return `Your last ${missedInARow ?? 2} calls ran out of time, so your captain is making the rest of your calls.`
  return 'Your captain is making the rest of your calls.'
}
