import type { Approach, BallEvent, CallBody, FieldPlan, MatchDTO, OverRef, PendingCall } from '../types/engine'
import { ballTiming } from './ballScene'
import { bestApproachVs, bestFieldVs } from './captaincy'
import { OVERS } from './matchState'
import { closeCallView } from './reviews'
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

/** How far the last ball moved your chance to win, in points; shown from 5 either way. null or undefined: not known. */
export function winSwing(before: number | null | undefined, after: number | null | undefined): { delta: number; show: boolean } {
  if (before == null || after == null) return { delta: 0, show: false }
  const delta = after - before
  return { delta, show: Math.abs(delta) >= 5 }
}

/** The first ball of an over, wides and no-balls included. */
export function isOverStart(prev: BallEvent | undefined, b: BallEvent): boolean {
  return !prev || prev.innings !== b.innings || prev.over !== b.over
}

/** The match goes from its first innings to the chase. The turns of a Super Over have no break. */
export function isInningsBreak(last: BallEvent | undefined, next: BallEvent | undefined): boolean {
  return last?.innings === 0 && next?.innings === 1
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
  batCard?: string
  bowlCard?: string
  /** The name of the counter when one card halves the other. */
  cardCountered?: string
  /** The bot read the call the player left to their captain. */
  botRead: boolean
}

/** The reveal for the over that b opens. */
export function revealFor(b: BallEvent, botReads?: OverRef[] | null): RevealView {
  return {
    innings: b.innings, over: b.over, approach: b.approach, field: b.field, bowlerId: b.bowlerId,
    masterstroke: b.masterstroke, masterstrokeBy: b.masterstrokeBy, bowlStroke: b.bowlStroke, counter: b.counter,
    batCard: b.batCard, bowlCard: b.bowlCard, cardCountered: b.cardCountered,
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

/** What the pitch shows while you make an over's call: your side of it, never theirs. */
export interface CallPreview { youBat: boolean; approach?: Approach; field?: FieldPlan; powerplay: boolean; strikerId?: string }

/**
 * The preview for an over call, open or sent and waiting; null for any other call. picked: while waiting,
 * only what you sent, so a reload or your captain's call draws nothing of yours. powerplayOvers: from the engine model.
 */
export function previewFor(p: PendingCall | undefined, mode: PanelMode, youBat: boolean, picked: { approach?: Approach; field?: FieldPlan }, powerplayOvers: number): CallPreview | null {
  if (!p || p.kind !== 'over' || (mode !== 'over' && mode !== 'waiting')) return null
  if (mode === 'waiting' && !(youBat ? picked.approach : picked.field)) return null
  const powerplay = p.innings < 2 && p.over < powerplayOvers
  return youBat
    ? { youBat, approach: picked.approach, powerplay, strikerId: p.striker }
    : { youBat, field: picked.field, powerplay, strikerId: p.striker }
}

/** Your over call as you locked it in, kept by the page until its over starts. from: where it lay in the tray, on screen. */
export interface SentCall { innings: number; over: number; youBat: boolean; captain: boolean; approach?: Approach; field?: FieldPlan; card?: string; stroke?: string; from?: { x: number; y: number } }

/**
 * Which call cards lie on the pitch: yours once it is in, both at the reveal, none once the over is under way.
 * sent: only until a ball of its over has played (the page drops it then), whatever call the server has open since.
 */
export function cardsOnPitch(o: { sent: SentCall | null; pending?: PendingCall | null; reveal: RevealView | null; ballInPlay: boolean }): 'none' | 'locked' | 'reveal' {
  if (o.reveal) return 'reveal'
  if (o.ballInPlay) return 'none'
  if (o.sent) return 'locked'
  return o.pending?.kind === 'over' && o.pending.answered ? 'locked' : 'none'
}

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

export type Selection =
  | { captain: true }
  | { approach?: Approach; field?: FieldPlan; nextBowler?: string; stroke?: boolean; card?: string; batter?: string; review?: boolean }

/** The request body for a call: only what was chosen. */
export function callBody(seq: number, sel: Selection): CallBody {
  if ('captain' in sel) return { seq, captain: true }
  const body: CallBody = { seq }
  if (sel.approach) body.approach = sel.approach
  if (sel.field) body.field = sel.field
  if (sel.nextBowler) body.nextBowler = sel.nextBowler
  if (sel.stroke) body.stroke = true
  if (sel.card) body.card = sel.card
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
/** With a tactic card or a masterstroke there is more to read. */
export const REVEAL_CARD_MS = 2400
/** After a close call's ball: the shout, then the umpire's decision. Then the prompt. */
export const APPEAL_MS = 1500
/** How long a review's result stays up. */
export const REVIEW_RESULT_MS = 3600
/** Of that, how long the replay shows before the verdict. */
export const REVIEW_REPLAY_MS = 1500
/** From an innings' last ball to the next innings' first: the last ball's own hold, then the innings' card. */
export const INNINGS_CHANGE_MS = 5250
/** A beat before every ball of an innings' last over, whatever the ball comes to. */
export const LAST_OVER_BEAT_MS = 600
/** The most the last ball holds the page before a call opens, and the least. */
export const CALL_HOLD_MS = 1300
const CALL_HOLD_MIN_MS = 500

/** The balls to play: the log, then the ball under review until it joins the log with its result. */
export function playbackQueue(balls: BallEvent[], appeal?: BallEvent): BallEvent[] {
  if (!appeal || balls.some((b) => b.innings === appeal.innings && b.seq === appeal.seq)) return balls
  return [...balls, appeal]
}

/**
 * What holds the page after the ball at idx-1 has come up: the appeal, when
 * that is the ball under review (the last one, if appealOpen), the result of a
 * review, or the last known ball itself, so a call never opens over it.
 */
export function heldMoment(queue: BallEvent[], idx: number, appealOpen: boolean, still = false): { kind: 'appeal' | 'result' | 'settle'; key: string; ms: number } | null {
  const b = queue[idx - 1]
  if (!b) return null
  const key = `${b.innings}-${b.seq}`
  const lastKnown = idx === queue.length
  if (appealOpen && lastKnown) return { kind: 'appeal', key: `appeal-${key}`, ms: APPEAL_MS }
  if (b.review?.reviewed) return { kind: 'result', key: `result-${key}`, ms: REVIEW_RESULT_MS }
  if (lastKnown) return { kind: 'settle', key: `settle-${key}`, ms: Math.max(CALL_HOLD_MIN_MS, Math.min(ballTiming(b, still).settle, CALL_HOLD_MS)) }
  return null
}

/**
 * The three waits before the next ball counts: how long the last one lingers,
 * how long the reveal holds before an over's first ball (matches on calls only,
 * main match only: the Super Over is played on picks, not calls), and how long
 * the next ball is in play. With a review open in the over about to play, its
 * reveal comes at once: the review's time is running.
 */
export function playbackDelay(
  last: BallEvent | undefined, next: BallEvent | undefined, speed: 1 | 2, reveals: boolean, reviewOpen = false, still = false,
): { linger: number; reveal: number; stage: number } {
  let linger = 1500
  if (last && next && last.innings !== next.innings) linger = INNINGS_CHANGE_MS
  else if (last?.review?.reviewed) linger = REVIEW_RESULT_MS
  else if (last) linger = ballTiming(last, still).settle
  if (next && next.innings < 2 && next.over >= OVERS - 1) linger += LAST_OVER_BEAT_MS
  const stage = next ? ballTiming(next, still).stage / speed : 0
  if (!reveals || !next || next.innings > 1 || !isOverStart(last, next)) return { linger: linger / speed, reveal: 0, stage }
  const played = next.batCard || next.bowlCard || next.masterstroke
  return { linger: reviewOpen ? 0 : linger / speed, reveal: (played ? REVEAL_CARD_MS : REVEAL_MS) / speed, stage }
}

/**
 * Which side "read" the other: its call was the best reply to theirs. The same
 * test the engine uses, so a badge always means a good read on the result page
 * and counts towards winning the over for momentum.
 */
export function readSides(approach?: Approach, field?: FieldPlan): { bat: boolean; bowl: boolean } {
  if (!approach || !field) return { bat: false, bowl: false }
  return { bat: approach === bestApproachVs(field), bowl: field === bestFieldVs(approach) }
}

/** Who read whom. The two sides can never both read each other. */
export type Read = 'you' | 'them' | 'none'

export function readBy(approach: Approach | undefined, field: FieldPlan | undefined, youBat: boolean): Read {
  const { bat, bowl } = readSides(approach, field)
  if (!bat && !bowl) return 'none'
  return bat === youBat ? 'you' : 'them'
}

export function readLine(read: Read, opponent: string): string {
  if (read === 'none') return 'No read this over'
  return read === 'you' ? 'You read them' : `${opponent} read you`
}

/** One badge in the row under the pitch. you and them: whose call it was. good and bad: for you. */
export interface CallBadge { key: string; text: string; tone: 'you' | 'them' | 'good' | 'bad' | 'plain' }

/** The calls behind a ball's over, yours first, and who read whom; then the cards, and what else came of them. */
export function callBadges(b: BallEvent, youBat: boolean, opponent: string, cardName: (code?: string) => string): CallBadge[] {
  const badges: CallBadge[] = []
  const add = (kind: string, bat: string | undefined, bowl: string | undefined) => {
    const [yours, theirs] = youBat ? [bat, bowl] : [bowl, bat]
    if (yours) badges.push({ key: `${kind}-you`, text: `You: ${yours}`, tone: 'you' })
    if (theirs) badges.push({ key: `${kind}-them`, text: `${opponent}: ${theirs}`, tone: 'them' })
  }
  add('call', b.approach && APPROACH[b.approach].label, b.field && FIELD[b.field].label)
  const read = readBy(b.approach, b.field, youBat)
  if (read !== 'none') badges.push({ key: 'read', text: readLine(read, opponent), tone: read === 'you' ? 'good' : 'bad' })
  add('card', b.batCard && cardName(b.batCard), b.bowlCard && cardName(b.bowlCard))
  add('move', b.masterstrokeBy === 'bat' ? b.masterstroke : undefined, b.masterstrokeBy === 'bowl' ? b.masterstroke : b.bowlStroke)
  if (b.counter) badges.push({ key: 'counter', text: b.counter, tone: 'plain' })
  if (b.cardCountered) badges.push({ key: 'halved', text: b.cardCountered, tone: 'plain' })
  return badges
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
 * balls is the playback queue, so a review opens past its appeal.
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
export function callCue(mode: PanelMode, p: PendingCall, opponent: string, isBot: boolean, outName?: string, batter = 'The batter'): string {
  const timer = isBot ? '' : ' Your captain decides if time runs out.'
  if (mode === 'over') return `Your call for over ${p.over + 1}.${timer}`
  if (mode === 'batter') return `Pick your next batter.${outName ? ` ${outName} is out.` : ''}${timer}`
  const close = p.review && closeCallView(p.review, batter, '', p.yourTurn)
  const call = close ? [`${close.title}.`, close.replay].filter(Boolean).join(' ') : ''
  if (mode === 'review') return `${call || 'Review the call?'} The umpire’s call stands if time runs out.`
  if (mode === 'waiting') return [call, waitingLine(p, opponent)].filter(Boolean).join(' ')
  return ''
}

/** Announced when both calls are revealed. */
export function revealSummary(
  r: RevealView, youBat: boolean, opponent: string, isBot: boolean, cardName: (code?: string) => string = (c) => c ?? '',
): string {
  const withCard = (call: string, code?: string) => (code ? `${call} with ${cardName(code)}` : call)
  const bat = withCard(r.approach ? APPROACH[r.approach].label : 'Balanced', r.batCard)
  const bowl = withCard(r.field ? FIELD[r.field].label : 'Balanced', r.bowlCard)
  const [yours, theirs] = youBat ? [bat, bowl] : [bowl, bat]
  const read = readBy(r.approach, r.field, youBat)
  return `Over ${r.over + 1}. You: ${yours}. ${opponent}: ${theirs}.${read === 'none' ? '' : ` ${readLine(read, opponent)}.`}${r.counter ? ` ${r.counter}.` : ''}${r.cardCountered ? ` ${r.cardCountered}.` : ''}${isBot && r.botRead ? ' The bot read your captain’s call.' : ''}`
}

/** Shown while your captain makes the rest of your calls. States what happened, without blame. */
export function handedLine(captainPlays?: '' | 'finish' | 'missed' | 'idle', missedInARow?: number): string {
  if (!captainPlays) return ''
  if (captainPlays === 'missed') return `Your last ${missedInARow ?? 2} calls ran out of time, so your captain is making the rest of your calls.`
  return 'Your captain is making the rest of your calls.'
}
