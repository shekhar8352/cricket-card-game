import type { WeightDelta } from '../../types/engine'

/** How a change to the ball's weights is named and ordered on the How it works page. */
export const DELTA_KEYS: (keyof WeightDelta)[] = ['dot', 'one', 'two', 'four', 'six', 'wicket']
export const DELTA_LABEL: Record<keyof WeightDelta, string> = { dot: 'Dot', one: '1', two: '2', four: '4', six: '6', wicket: 'Wkt' }

const DELTA_WORD: Record<keyof WeightDelta, string> = { dot: 'dots', one: 'singles', two: 'twos', four: 'fours', six: 'sixes', wicket: 'wickets' }

/** An effect in words, e.g. "singles +1, fours +2, sixes +1". */
export function deltaWords(d: WeightDelta): string {
  return DELTA_KEYS.filter((k) => d[k]).map((k) => `${DELTA_WORD[k]} ${d[k] > 0 ? '+' : '−'}${Math.abs(d[k])}`).join(', ')
}
