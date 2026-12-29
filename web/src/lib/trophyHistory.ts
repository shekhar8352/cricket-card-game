import type { TrophyProgress } from '../types/engine'

export interface TrophyPoint {
  /** Place on the chart: the match's number, or a place between two matches for a season's start. */
  n: number
  trophies: number
  delta?: number
  at?: string
  /** The season this point started, for a reset. */
  season?: number
}

/** The points of the trophy chart. Season starts don't use up match numbers. */
export function trophyPoints({ start, history }: Pick<TrophyProgress, 'start' | 'history'>): TrophyPoint[] {
  const points: TrophyPoint[] = [{ n: 0, trophies: start }]
  let match = 0
  history.forEach((h, i) => {
    if (!h.season) {
      points.push({ n: ++match, trophies: h.trophies, delta: h.delta, at: h.at })
      return
    }
    // Several seasons can start between two matches: share out the space.
    let before = 0
    while (history[i - before - 1]?.season) before++
    let after = 0
    while (history[i + after + 1]?.season) after++
    points.push({ n: match + (before + 1) / (before + after + 2), trophies: h.trophies, delta: h.delta, at: h.at, season: h.season })
  })
  return points
}
