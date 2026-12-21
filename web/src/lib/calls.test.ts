import {
  APPEAL_MS, REVEAL_CARD_MS, callBody, callCue, callErrorKind, countdownCue, heldMoment, playbackQueue, ownCallTimed, handedLine, isOverStart, readSides, resumeIndex, revealSummary, startIndex, waitingLine, opponentTendency, panelMode, playbackDelay, plainChance, revealFor, shownPercent, usesCalls, winChanceAt,
} from './calls'
import type { BallEvent, MatchDTO, PendingCall, PendingReview } from '../types/engine'

let seq = 0
function ball(innings: number, over: number, b: number, extra: Partial<BallEvent> = {}): BallEvent {
  return {
    innings, over, ball: b, seq: seq++, bowlerId: 'bw', strikerId: 's1', nonStrikerId: 's2',
    outcome: 'dot', runs: 0, legal: true, extras: {}, shot: { zone: 'cover', angle: 0, aerial: false, distance: 0.5 },
    commentary: '', score: 0, wickets: 0, ...extra,
  }
}

function eq(actual: unknown, expected: unknown, what: string) {
  if (JSON.stringify(actual) !== JSON.stringify(expected)) throw new Error(`${what}: expected ${JSON.stringify(expected)}, got ${JSON.stringify(actual)}`)
}

function near(actual: number | null, expected: number, what: string) {
  if (actual == null || Math.abs(actual - expected) > 1e-9) throw new Error(`${what}: expected ${expected}, got ${actual}`)
}

// The shown percent mirrors engine.ShownPercent: held to 1..99 until final.
{
  eq(shownPercent(0.004, false), 1, 'held up to 1')
  eq(shownPercent(0.996, false), 99, 'held down to 99')
  eq(shownPercent(1, true), 100, 'final win')
  eq(shownPercent(0, true), 0, 'final loss')
  eq(shownPercent(0.625, false), 63, 'rounds half up')
}

// Plain wording for the win chance.
{
  eq(plainChance(62), 'about 6 in 10', '62')
  eq(plainChance(3), 'less than 1 in 10', '3')
  eq(plainChance(97), 'more than 9 in 10', '97')
  eq(plainChance(50), 'about 5 in 10', '50')
  eq(plainChance(95), 'more than 9 in 10', '95 is not about 10 in 10')
  eq(plainChance(94), 'about 9 in 10', '94')
  eq(plainChance(5), 'less than 1 in 10', '5 mirrors 95')
  eq(plainChance(6), 'about 1 in 10', '6')
}

// Your chance after the last shown ball, from home's numbers.
{
  eq(winChanceAt([0.6, 0.7], 2, true), 0.7, 'home viewer')
  near(winChanceAt([0.6, 0.7], 2, false), 0.3, 'away viewer')
  eq(winChanceAt([0.6], 0, true), null, 'before the first ball')
  eq(winChanceAt([0.6, 0.5], 3, true), null, 'a Super Over ball has no number')
  eq(winChanceAt(undefined, 1, true), null, 'old matches have none')
}

// An over starts on its first ball, wides included.
{
  const a = ball(0, 0, 0)
  eq(isOverStart(undefined, a), true, 'first ball of the match')
  eq(isOverStart(a, ball(0, 0, 1)), false, 'same over')
  eq(isOverStart(ball(0, 0, 5), ball(0, 1, 0)), true, 'new over')
  eq(isOverStart(ball(0, 4, 5), ball(1, 0, 0)), true, 'new innings')
  eq(isOverStart(ball(0, 0, 5), ball(0, 1, 0, { outcome: 'wide', legal: false })), true, 'a wide opens the over')
}

// The reveal comes from the over's first ball; the bot's read from the match.
{
  const b = ball(1, 2, 0, { approach: 'attack', field: 'defend', bowlerId: 'k9', counter: 'Holing out', masterstroke: 'Death yorkers', masterstrokeBy: 'bowl' })
  const r = revealFor(b, [{ innings: 1, over: 2 }])
  eq([r.innings, r.over, r.approach, r.field, r.bowlerId, r.counter, r.masterstroke, r.masterstrokeBy, r.botRead],
    [1, 2, 'attack', 'defend', 'k9', 'Holing out', 'Death yorkers', 'bowl', true], 'read over')
  eq(revealFor(b, [{ innings: 0, over: 2 }]).botRead, false, 'other innings')
  eq(revealFor(b, null).botRead, false, 'no reads')
  const c = revealFor(ball(0, 1, 0, { batCard: 'pinch_hitter', bowlCard: 'yorker_plan', cardCountered: 'Yorked' }))
  eq([c.batCard, c.bowlCard, c.cardCountered], ['pinch_hitter', 'yorker_plan', 'Yorked'], 'the cards both sides played')
}

// The opponent's habit in the role they play now, main match only.
{
  const fields = [ball(1, 0, 0, { field: 'attack' }), ball(1, 0, 1, { field: 'attack' }), ball(1, 1, 0, { field: 'attack' }), ball(1, 2, 0, { field: 'defend' })]
  const oppBowlsIn1 = (innings: number) => innings === 0
  eq(opponentTendency(fields, oppBowlsIn1, 'bowl'), { value: 'attack', count: 2, overs: 3 }, 'counts overs, not balls')
  eq(opponentTendency([ball(1, 0, 0, { field: 'attack' }), ball(1, 1, 0, { field: 'defend' })], oppBowlsIn1, 'bowl'), { value: 'defend', count: 1, overs: 2 }, 'a tie goes to the latest')
  eq(opponentTendency([ball(3, 0, 0, { field: 'attack' })], (i) => i !== 3, 'bowl'), null, 'Super Over ignored')
  eq(opponentTendency([], oppBowlsIn1, 'bowl'), null, 'no overs yet')
  const bats = [ball(0, 0, 0, { approach: 'attack' }), ball(1, 0, 0, { approach: 'defend' })]
  eq(opponentTendency(bats, (i) => i === 0, 'bat'), { value: 'attack', count: 1, overs: 1 }, 'only overs they batted')
}

// What the call panel shows.
{
  const pending = (p: Partial<PendingCall>): PendingCall => ({ seq: 3, kind: 'over', innings: 0, over: 1, ball: 0, yourTurn: true, answered: false, opponentAnswered: false, ...p })
  const m = (x: Partial<MatchDTO>) => ({ flowVersion: 2, status: 'AWAITING_CALL', pending: pending({}), ...x }) as Pick<MatchDTO, 'flowVersion' | 'status' | 'pending'>
  eq(panelMode(m({ flowVersion: 1 }), true), 'none', 'old flow')
  eq(panelMode(m({}), true), 'over', 'over call')
  eq(panelMode(m({ pending: pending({ kind: 'next_batter' }) }), true), 'batter', 'next batter')
  eq(panelMode(m({ pending: pending({ yourTurn: false }) }), true), 'waiting', 'not yours')
  eq(panelMode(m({}), false), 'none', 'balls still playing')
  eq(panelMode(m({ pending: null }), true), 'none', 'no pending')
  eq(panelMode(m({ status: 'INNINGS_BREAK' }), true), 'none', 'break')
  eq(usesCalls({ flowVersion: 2 }), true, 'flow 2')
  eq(usesCalls({}), false, 'no flow version')
}

// The request body carries only what was chosen.
{
  eq(callBody(4, { approach: 'attack', stroke: false }), { seq: 4, approach: 'attack' }, 'approach only')
  eq(callBody(4, { field: 'defend', nextBowler: undefined }), { seq: 4, field: 'defend' }, 'last over: no next bowler')
  eq(callBody(4, { field: 'attack', nextBowler: 'k9', stroke: true }), { seq: 4, field: 'attack', nextBowler: 'k9', stroke: true }, 'full bowling call')
  eq(callBody(7, { approach: 'attack', card: 'dig_in' }), { seq: 7, approach: 'attack', card: 'dig_in' }, 'a call with a card')
  eq(callBody(7, { approach: 'attack', card: '' }), { seq: 7, approach: 'attack' }, 'no card picked')
  eq(callBody(4, { captain: true }), { seq: 4, captain: true }, 'captain')
  eq(callBody(5, { batter: 'c7' }), { seq: 5, batter: 'c7' }, 'next batter')
}

// Refusals that mean the call is already settled.
{
  eq(callErrorKind(new Error('that call is no longer open')), 'stale', 'stale')
  eq(callErrorKind(new Error('you’ve already made this call')), 'already', 'curly apostrophe')
  eq(callErrorKind(new Error("you've already made this call")), 'already', 'straight apostrophe')
  eq(callErrorKind(new Error('Failed to fetch')), 'failed', 'network')
}

// Playback keeps today's lingering and adds the reveal before each over.
{
  const six = ball(0, 1, 2, { outcome: 'six', runs: 6 })
  const same = ball(0, 1, 3)
  const opens = ball(0, 2, 0)
  eq(playbackDelay(six, same, 1, true), { linger: 2550, reveal: 0 }, 'six lingers, no reveal mid-over')
  eq(playbackDelay(same, opens, 1, true), { linger: 1500, reveal: 1800 }, 'reveal at 1x')
  eq(playbackDelay(same, opens, 2, true), { linger: 750, reveal: 900 }, 'reveal at 2x')
  eq(playbackDelay(same, opens, 1, false), { linger: 1500, reveal: 0 }, 'old flow: no reveal')
  eq(playbackDelay(undefined, opens, 1, true), { linger: 1500, reveal: 1800 }, 'first over')
  eq(playbackDelay(same, ball(0, 2, 0, { bowlCard: 'yorker_plan' }), 1, true).reveal, 2400, 'a card takes longer to read')
  eq(playbackDelay(same, ball(0, 2, 0, { batCard: 'dig_in' }), 2, true).reveal, 1200, 'a card at 2x')
  eq(playbackDelay(same, ball(0, 2, 0, { masterstroke: 'Death yorkers' }), 1, true).reveal, 2400, 'so does a masterstroke')
  eq(playbackDelay(ball(0, 4, 5), ball(1, 0, 0), 1, false), { linger: 5250, reveal: 0 }, 'innings change')
  eq(playbackDelay(ball(0, 1, 2, { outcome: 'four', runs: 4 }), same, 2, false), { linger: 1050, reveal: 0 }, 'four at 2x')
  eq(playbackDelay(same, undefined, 1, true), { linger: 1500, reveal: 0 }, 'nothing next')
  eq(playbackDelay(ball(1, 4, 5), ball(2, 0, 0), 1, true), { linger: 5250, reveal: 0 }, 'no reveal before a Super Over over')
}

console.log('calls ok')

// "Read it" only where a published counter worked for that side. A Balanced
// field has no counter; Balanced batting has one, against Protect the rope.
{
  eq(readSides('attack', 'defend'), { bat: false, bowl: true }, 'Go big into Protect the rope: the field read it')
  eq(readSides('defend', 'attack'), { bat: false, bowl: true }, 'Play safe into Attack: the field read it')
  eq(readSides('defend', 'defend'), { bat: true, bowl: false }, 'Play safe against Protect the rope: the batter read it')
  eq(readSides('attack', 'attack'), { bat: true, bowl: false }, 'Go big against Attack: the batter read it')
  eq(readSides('balanced', 'defend'), { bat: false, bowl: false }, 'Balanced against Protect the rope: a named counter, but Play safe is the best reply')
  eq(readSides('balanced', 'attack'), { bat: false, bowl: false }, 'Balanced against Attack: nobody')
  eq(readSides('defend', 'balanced'), { bat: false, bowl: false }, 'Play safe against Balanced: nobody')
  eq(readSides('balanced', 'balanced'), { bat: false, bowl: true }, 'Balanced is the best field against Balanced')
  eq(readSides('attack', 'balanced'), { bat: true, bowl: false }, 'Go big is the best reply to a Balanced field')
  eq(readSides('attack', undefined), { bat: false, bowl: false }, 'missing field')
  eq(readSides(undefined, 'attack'), { bat: false, bowl: false }, 'missing call')
  console.log('read sides ok')
}

// Opening a match on calls that isn't over: start at the latest over, not ball 1.
{
  const log = [ball(0, 0, 1), ball(0, 0, 2), ball(0, 1, 1), ball(0, 1, 2), ball(0, 1, 3)]
  eq(resumeIndex(log, true, false), 2, 'starts at the first ball of the latest over')
  eq(resumeIndex(log, false, false), 0, 'old matches replay from the start')
  eq(resumeIndex(log, true, true), 0, 'finished matches replay from the start')
  eq(resumeIndex([], true, false), 0, 'no balls yet')
  const chase = [ball(0, 4, 6), ball(1, 0, 1)]
  eq(resumeIndex(chase, true, false), 1, 'the chase over, not the first innings')
  const extra = [ball(0, 2, 6), ball(0, 3, 1), ball(0, 3, 1, { legal: false }), ball(0, 3, 2)]
  eq(resumeIndex(extra, true, false), 1, 'a wide does not start a new over')
  console.log('resume ok')
}

// Review fix 1: where playback starts. Never on socket or cached data alone, and
// straight to your own open call against a person, whose timer is running.
{
  const log = [ball(0, 0, 1), ball(0, 0, 2), ball(0, 1, 1), ball(0, 1, 2)]
  const at = (o: Partial<Parameters<typeof startIndex>[0]>) =>
    startIndex({ ready: true, balls: log, calls: true, complete: false, ownCallOpen: false, ...o })
  eq(at({ ready: false }), null, 'waits for fresh match data (socket log first, or a cached copy)')
  eq(at({}), 2, 'otherwise the latest over')
  eq(at({ ownCallOpen: true }), 4, 'your call against a person is open: straight to it')
  eq(at({ balls: [] }), 0, 'no balls yet: start at once, later balls play live')
  eq(at({ balls: [], ownCallOpen: true }), 0, 'no balls, open call')
  eq(at({ calls: false }), 0, 'old flow replays from ball 1')
  eq(at({ complete: true, ownCallOpen: true }), 0, 'finished matches replay from ball 1')
  console.log('start ok')
}

// Review fix 2: what a screen reader hears.
{
  eq(countdownCue(null), '', 'no deadline')
  eq(countdownCue(15), '', 'plenty of time: quiet')
  eq(countdownCue(10), 'About 10 seconds left', '10')
  eq(countdownCue(6), 'About 10 seconds left', 'the cue only changes at the thresholds')
  eq(countdownCue(5), 'About 5 seconds left', '5')
  eq(countdownCue(1), 'About 5 seconds left', '1')
  eq(countdownCue(0), '', 'time is up')

  const p = (o: Partial<PendingCall>): PendingCall => ({ seq: 3, kind: 'over', innings: 0, over: 2, ball: 0, yourTurn: true, answered: false, opponentAnswered: false, ...o })
  eq(callCue('over', p({}), 'Sam', false), 'Your call for over 3. Your captain decides if time runs out.', 'over call, person')
  eq(callCue('over', p({}), 'Sam', true), 'Your call for over 3.', 'over call, bot: no timer')
  eq(callCue('batter', p({ kind: 'next_batter' }), 'Sam', true, 'Roy'), 'Pick your next batter. Roy is out.', 'next batter')
  eq(callCue('waiting', p({ yourTurn: false, answered: true }), 'Sam', false), 'Call locked in. Waiting for Sam.', 'waiting, answered')
  eq(callCue('none', p({}), 'Sam', false), '', 'no panel')
  eq(waitingLine(p({ yourTurn: false }), 'Sam'), 'Waiting for Sam’s call.', 'waiting for their over call')
  eq(waitingLine(p({ yourTurn: false, kind: 'next_batter' }), 'Sam'), 'Sam is picking their next batter.', 'waiting for their batter')

  const rv = { innings: 0, over: 2, approach: 'attack' as const, field: 'defend' as const, bowlerId: 'b', counter: 'Holing out', botRead: true }
  eq(revealSummary(rv, true, 'Sam', true), 'Over 3. You: Go big. Sam: Protect the rope. Holing out. The bot read your captain’s call.', 'reveal, batting, read')
  eq(revealSummary({ ...rv, counter: undefined, botRead: false }, false, 'Sam', false), 'Over 3. You: Protect the rope. Sam: Go big.', 'reveal, bowling')
  const names: Record<string, string> = { dig_in: 'Dig in', slip_cordon: 'Slip cordon' }
  const withCards = { innings: 0, over: 1, approach: 'defend' as const, field: 'attack' as const, bowlerId: 'b', botRead: false, batCard: 'dig_in', bowlCard: 'slip_cordon', cardCountered: 'Edged to slip' }
  eq(revealSummary(withCards, true, 'Sam', false, (c) => names[c ?? ''] ?? ''), 'Over 2. You: Play safe with Dig in. Sam: Attack with Slip cordon. Edged to slip.', 'reveal, with cards')
  eq(revealSummary({ ...withCards, batCard: undefined, cardCountered: undefined }, false, 'Sam', false, (c) => names[c ?? ''] ?? ''), 'Over 2. You: Attack with Slip cordon. Sam: Play safe.', 'reveal, one card')
  eq(revealSummary({ ...rv, botRead: true }, true, 'Sam', false), 'Over 3. You: Go big. Sam: Protect the rope. Holing out.', 'no bot mark against a person')
  console.log('announce ok')
}

// Review fix 3: the handover notice states what happened, without blame.
{
  eq(handedLine('missed', 2), 'Your last 2 calls ran out of time, so your captain is making the rest of your calls.', 'missed')
  eq(handedLine('missed', undefined), 'Your last 2 calls ran out of time, so your captain is making the rest of your calls.', 'missed, older model')
  eq(handedLine('finish'), 'Your captain is making the rest of your calls.', 'finish')
  eq(handedLine('idle'), 'Your captain is making the rest of your calls.', 'idle')
  eq(handedLine(''), '', 'not handed')
  eq(handedLine(undefined), '', 'older server')
  console.log('handover ok')
}

// A close call waits on the side that may review it: never a batter pick.
{
  const review = (o: Partial<PendingReview> = {}): PendingReview => ({ side: 'home', ball: ball(0, 2, 3), kind: 'lbw', onFieldOut: true, cue: 'inside_edge', ...o })
  const p = (o: Partial<PendingCall> = {}): PendingCall => ({ seq: 5, kind: 'review', innings: 0, over: 2, ball: 3, yourTurn: true, answered: false, opponentAnswered: true, review: review(), ...o })
  const m = (o: Partial<PendingCall> = {}, isBot = true) => ({ flowVersion: 2, status: 'AWAITING_CALL', isBot, pending: p(o) }) as MatchDTO
  eq(panelMode(m(), true), 'review', 'your review')
  eq(panelMode(m({ yourTurn: false }), true), 'waiting', 'their review')
  eq(panelMode(m(), false), 'none', 'the balls before it are still playing')

  eq(callBody(5, { review: true }), { seq: 5, review: true }, 'review it')
  eq(callBody(5, { review: false }), { seq: 5, review: false }, 'accepting the call is said, not left out')
  eq(callBody(5, { captain: true }), { seq: 5, captain: true }, 'captain decides the review')

  eq(waitingLine(p({ yourTurn: false }), 'Sam'), 'Sam is deciding whether to review.', 'waiting for their review')

  // The timer runs in bot matches too, so the page opens at the review.
  eq(ownCallTimed(m({}, true)), true, 'your review against the bot is timed')
  eq(ownCallTimed(m({ kind: 'over' }, true)), false, 'an over call against the bot is not')
  eq(ownCallTimed(m({ kind: 'over' }, false)), true, 'an over call against a person is')
  eq(ownCallTimed(m({ yourTurn: false }, false)), false, 'their review')
  eq(ownCallTimed(m({ answered: true }, false)), false, 'already answered')
  eq(ownCallTimed({ isBot: false, pending: null } as MatchDTO), false, 'nothing open')

  eq(callCue('review', p(), 'Sam', true), 'Given out lbw. The replay suggests an inside edge. The umpire’s call stands if time runs out.', 'announced, with the timer against the bot too')
  eq(callCue('review', p({ review: undefined }), 'Sam', true), 'Review the call? The umpire’s call stands if time runs out.', 'no details sent')
  eq(callCue('waiting', p({ yourTurn: false }), 'Sam', true, undefined, 'Roy'), 'Roy given out lbw. The replay suggests an inside edge. Sam is deciding whether to review.', 'their review: what they are looking at')

  // The ball under review plays last, until it joins the log with its result.
  const log = [0, 1, 2, 3, 4, 5].map((b) => ball(0, 1, b))
  const appeal = ball(0, 2, 0, { outcome: 'wicket' })
  const settled = { ...appeal, outcome: 'dot' as const, review: { kind: 'lbw' as const, onFieldOut: true, cue: 'outside_leg', by: 'home' as const, reviewed: true, overturned: true } }
  eq(playbackQueue(log, appeal).length, 7, 'the appeal plays after the log')
  eq(playbackQueue(log, undefined), log, 'nothing under review')
  eq(playbackQueue([...log, settled], appeal), [...log, settled], 'already settled: it plays once, with its result')

  eq(playbackDelay(log[5], appeal, 1, true).reveal > 0, true, 'an appeal on an over’s first ball comes after the reveal')
  const six = ball(0, 1, 5, { outcome: 'six', runs: 6 })
  eq(playbackDelay(six, appeal, 1, true, true), { linger: 0, reveal: 1800 }, 'before an appeal the reveal starts at once: the review’s time is already running')
  eq(playbackDelay(six, appeal, 1, true).linger, 2550, 'any other over waits for the six')
  eq(playbackDelay(log[0], log[1], 1, true, true).linger, 1500, 'an appeal later in the over follows the ball before it as usual')
  eq(playbackDelay(settled, ball(0, 2, 1), 1, true), { linger: 3600, reveal: 0 }, 'then its result holds, with no second reveal')
  eq(playbackDelay(settled, ball(0, 2, 1), 2, true).linger, 1800, 'result at 2x')
  const accepted = { ...appeal, outcome: 'dot' as const, review: { ...settled.review, onFieldOut: false, reviewed: false, overturned: false } }
  eq(playbackDelay(accepted, ball(0, 2, 1), 1, true).linger, 1500, 'an accepted call that stays a dot is a dot')
  // match.AppealSeconds: what the server's review timer allows before the prompt.
  eq(REVEAL_CARD_MS + APPEAL_MS <= 5000, true, 'the reveal and the appeal fit in the time allowed')

  // What holds the page before it moves on: the appeal, then a review's result.
  const queue = playbackQueue(log, appeal)
  eq(heldMoment(queue, 6, true), null, 'the appeal hasn’t come up yet')
  eq(heldMoment(queue, 7, true)?.kind, 'appeal', 'the appeal')
  eq(heldMoment(queue, 7, true)?.ms, 2400, 'the appeal’s time')
  eq(heldMoment([...log, settled], 7, false)?.kind, 'result', 'the result')
  eq(heldMoment([...log, settled], 7, false)?.ms, 3600, 'the result’s time')
  eq(heldMoment(queue, 7, true)?.key === heldMoment([...log, settled], 7, false)?.key, false, 'one ball, two moments')
  eq(heldMoment([...log, accepted], 7, false), null, 'an accepted call has no result to show')
  eq(heldMoment(log, 6, false), null, 'an ordinary ball')
  eq(heldMoment([], 0, false), null, 'no balls')

  eq(startIndex({ ready: true, balls: queue, calls: true, complete: false, ownCallOpen: true }), 7, 'your timer is running: past the appeal, to the prompt')
  eq(startIndex({ ready: true, balls: queue, calls: true, complete: false, ownCallOpen: false }), 6, 'their review: the appeal plays')
  console.log('review ok')
}
