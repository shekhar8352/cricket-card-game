import { closeCallView, reviewOdds, reviewResult, reviewWorks } from './reviews'
import type { BallEvent, PendingReview } from '../types/engine'

function eq(actual: unknown, expected: unknown, what: string) {
  if (JSON.stringify(actual) !== JSON.stringify(expected)) throw new Error(`${what}: expected ${JSON.stringify(expected)}, got ${JSON.stringify(actual)}`)
}

const ball = { innings: 0, over: 2, ball: 3, seq: 15, strikerId: 'k', bowlerId: 'b' } as BallEvent

// The close call in words, for the side that may review it and for the other.
{
  const view = (o: Partial<PendingReview>, mine = true) =>
    closeCallView({ side: 'home', ball, kind: 'lbw', onFieldOut: true, cue: 'inside_edge', ...o }, 'Kohli', 'Khan', mine)
  eq(view({ cue: 'outside_leg' }), { title: 'Given out lbw', detail: 'Kohli, facing Khan.', replay: 'The replay suggests it pitched outside leg.' }, 'yours, out lbw')
  eq(view({ kind: 'caught_behind', cue: 'no_edge' }), { title: 'Given out caught behind', detail: 'Kohli, facing Khan.', replay: 'The replay suggests no edge.' }, 'yours, out caught behind')
  eq(view({ onFieldOut: false, cue: 'hitting_stumps' }), { title: 'Given not out', detail: 'Your lbw appeal against Kohli.', replay: 'The replay suggests it was hitting the stumps.' }, 'your lbw appeal turned down')
  eq(view({ onFieldOut: false, kind: 'caught_behind', cue: 'faint_edge' }), { title: 'Given not out', detail: 'Your caught-behind appeal against Kohli.', replay: 'The replay suggests a faint edge.' }, 'your caught-behind appeal turned down')
  eq(view({}).replay, 'The replay suggests an inside edge.', 'inside edge')
  eq(view({ cue: 'new_cue' }).replay, '', 'a cue this page doesn’t know')

  eq(view({}, false), { title: 'Kohli given out lbw', detail: 'Off Khan’s bowling.', replay: 'The replay suggests an inside edge.' }, 'theirs, out')
  eq(view({ onFieldOut: false, kind: 'caught_behind', cue: 'faint_edge' }, false),
    { title: 'Kohli given not out', detail: 'A caught-behind appeal off Khan’s bowling.', replay: 'The replay suggests a faint edge.' }, 'theirs, not out')
  eq(view({ onFieldOut: false }, false).detail, 'An lbw appeal off Khan’s bowling.', 'an lbw')
}

// How often a review like this works, from the engine's published rates.
{
  const rules = { closeDotShare: 0.1, umpireWrongOut: 0.22, umpireWrongNotOut: 0.22, cueRight: 0.7, appealLbwSpin: 0.6, appealLbwPace: 0.4, captainReviewBase: 0.5, captainReviewTacticsDivisor: 200 }
  const to2 = (p: number | null) => (p == null ? p : Math.round(p * 100) / 100)
  eq(to2(reviewWorks(rules, true, 'outside_leg')), 0.4, 'given out, the replay disagrees')
  eq(to2(reviewWorks(rules, true, 'hitting_stumps')), 0.11, 'given out, the replay agrees')
  eq(to2(reviewWorks(rules, false, 'faint_edge')), 0.4, 'given not out, the replay disagrees')
  eq(to2(reviewWorks(rules, false, 'no_edge')), 0.11, 'given not out, the replay agrees')
  eq(to2(reviewWorks({ ...rules, umpireWrongNotOut: 0.5 }, false, 'faint_edge')), 0.7, 'each decision has its own rate')
  eq(reviewWorks(undefined, true, 'outside_leg'), null, 'an older server')
  eq(reviewWorks(rules, true, 'new_cue'), null, 'a cue this page doesn’t know')

  eq(reviewOdds(0.397), 'Reviews like this work about 4 times in 10.', '4 in 10')
  eq(reviewOdds(0.108), 'Reviews like this work about 1 time in 10.', '1 in 10')
  eq(reviewOdds(0.02), 'Reviews like this work less than 1 time in 10.', 'almost never')
  eq(reviewOdds(0.98), 'Reviews like this work more than 9 times in 10.', 'almost always')
  eq(reviewOdds(null), '', 'not known')
}

// What a review came to.
{
  const reviewed = (o: Partial<NonNullable<BallEvent['review']>>) =>
    ({ ...ball, review: { kind: 'lbw', onFieldOut: true, cue: 'outside_leg', by: 'home', reviewed: true, overturned: true, ...o } }) as BallEvent
  eq(reviewResult(reviewed({}), 'home', 'Sam', 'Kohli'), { title: 'Decision overturned', detail: 'Kohli is not out. You keep your review.', good: true }, 'your dismissal, overturned')
  eq(reviewResult(reviewed({ overturned: false }), 'home', 'Sam', 'Kohli'), { title: 'Decision stands', detail: 'Kohli is out. You have no reviews left this innings.', good: false }, 'your dismissal stands')
  eq(reviewResult(reviewed({ by: 'away', onFieldOut: false, overturned: false }), 'home', 'Sam', 'Kohli'), { title: 'Decision stands', detail: 'Kohli is not out. Sam has no reviews left this innings.', good: true }, 'Sam’s appeal fails')
  eq(reviewResult(reviewed({ by: 'away', onFieldOut: false }), 'home', 'Sam', 'Kohli'), { title: 'Decision overturned', detail: 'Kohli is out. Sam keeps their review.', good: false }, 'Sam’s appeal works')
  eq(reviewResult(reviewed({ reviewed: false, overturned: false }), 'home', 'Sam', 'Kohli'), null, 'a close call nobody reviewed')
  eq(reviewResult(ball, 'home', 'Sam', 'Kohli'), null, 'an ordinary ball')
}

console.log('reviews ok')
