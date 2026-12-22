import type { BallEvent, EngineModel, PendingReview } from '../types/engine'

/** What each replay hint says, and whether it points to the batter being out. */
const CUE: Record<string, { words: string; out: boolean }> = {
  outside_leg: { words: 'it pitched outside leg', out: false },
  inside_edge: { words: 'an inside edge', out: false },
  hitting_stumps: { words: 'it was hitting the stumps', out: true },
  faint_edge: { words: 'a faint edge', out: true },
  no_edge: { words: 'no edge', out: false },
}

/** What a replay hint says, as a sentence (`It pitched outside leg`); '' for a hint not known here. */
export function cueWords(cue: string): string {
  const w = CUE[cue]?.words ?? ''
  return w && w[0].toUpperCase() + w.slice(1)
}

/** The close call in words. mine: your side may review it. */
export function closeCallView(r: PendingReview, batter: string, bowler: string, mine: boolean): { title: string; detail: string; replay: string } {
  const lbw = r.kind === 'lbw'
  const given = `iven ${r.onFieldOut ? `out ${lbw ? 'lbw' : 'caught behind'}` : 'not out'}`
  const appeal = `${lbw ? 'lbw' : 'caught-behind'} appeal`
  const cue = CUE[r.cue]
  const replay = cue ? `The replay suggests ${cue.words}.` : ''
  if (mine) return { title: `G${given}`, detail: r.onFieldOut ? `${batter}, facing ${bowler}.` : `Your ${appeal} against ${batter}.`, replay }
  return { title: `${batter} g${given}`, detail: `${r.onFieldOut ? 'Off' : `${lbw ? 'An' : 'A'} ${appeal} off`} ${bowler}’s bowling.`, replay }
}

/**
 * The chance a review of this call works, from the published rates: how often
 * the umpire is wrong, and how often the replay is right. null when either the
 * rates or the hint aren't known.
 */
export function reviewWorks(rules: EngineModel['reviews'], onFieldOut: boolean, cue: string): number | null {
  if (!rules || !CUE[cue]) return null
  const wrong = onFieldOut ? rules.umpireWrongOut : rules.umpireWrongNotOut
  const disagrees = CUE[cue].out !== onFieldOut
  const ifWrong = wrong * (disagrees ? rules.cueRight : 1 - rules.cueRight)
  const ifRight = (1 - wrong) * (disagrees ? 1 - rules.cueRight : rules.cueRight)
  return ifWrong / (ifWrong + ifRight)
}

export function reviewOdds(p: number | null): string {
  if (p == null) return ''
  const n = Math.round(p * 10)
  const often = n <= 0 ? 'less than 1 time' : n >= 10 ? 'more than 9 times' : `about ${n} ${n === 1 ? 'time' : 'times'}`
  return `Reviews like this work ${often} in 10.`
}

/** What a review came to, once its ball is in the log. null when nobody reviewed. */
export function reviewResult(b: BallEvent, yourSide: 'home' | 'away', opponent: string, batter: string): { title: string; detail: string; good: boolean } | null {
  const r = b.review
  if (!r?.reviewed) return null
  const mine = r.by === yourSide
  const out = r.onFieldOut !== r.overturned
  const kept = mine ? 'You keep your review.' : `${opponent} keeps their review.`
  const lost = `${mine ? 'You have' : `${opponent} has`} no reviews left this innings.`
  return {
    title: r.overturned ? 'Decision overturned' : 'Decision stands',
    detail: `${batter} is ${out ? 'out' : 'not out'}. ${r.overturned ? kept : lost}`,
    good: mine === r.overturned,
  }
}
