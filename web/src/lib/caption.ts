import type { BallEvent } from '../types/engine'

/** idle: no ball on show. live: being bowled or in the air. review: with the umpire. settled: it counts. */
export type BallPhase = 'idle' | 'live' | 'review' | 'settled'

/** What each part of the field is called. */
export const LABEL: Record<string, string> = {
  fine_leg: 'fine leg', square_leg: 'square leg', midwicket: 'midwicket', long_on: 'long on', long_off: 'long off',
  cover: 'cover', point: 'point', third_man: 'third man', keeper: 'the keeper', pitch: 'the pitch',
}

/** The ball in words, for whoever can't see it. */
export function caption(ball: BallEvent | undefined, phase: BallPhase) {
  if (!ball || phase === 'idle') return 'The field, waiting for the next ball'
  if (phase === 'live') return 'The ball is in play'
  if (phase === 'review') return 'A close call, waiting for the decision'
  const zone = LABEL[ball.shot.zone] ?? 'the field'
  if (ball.outcome === 'wicket') return `Wicket. The ball went to ${zone}`
  if (ball.outcome === 'four') return `Four. The ball went to ${zone}`
  if (ball.outcome === 'six') return `Six. The ball went to ${zone}`
  if (ball.chance && !ball.chance.converted) return `Chance dropped at ${zone}`
  if (ball.fieldingSave) return `Runs saved at ${zone}`
  return `${ball.runs} run${ball.runs === 1 ? '' : 's'} to ${zone}`
}
