import type { ArenaRank, MatchStakes, SeasonState, Streak } from '../types/engine'

/** Season trophies in words. The server works out every number. */
type Placement = NonNullable<SeasonState['placement']>

export const PLACEMENTS = 5
const signed = (n: number) => (n > 0 ? `+${n}` : `${n}`)

/** What a match is worth, before it ends. */
export function stakesText({ win, loss, streak, placement }: MatchStakes): string {
  if (!win && !loss) return 'No trophies at stake: this match began before you started the season'
  if (placement) return `Placement ${placement} of ${PLACEMENTS}: win ${signed(win)}, lose ${signed(loss)}`
  return `Win ${signed(win)}${streak ? ` (${streak} for your streak)` : ''}, lose ${signed(loss)}`
}

/** The placement match that comes next. */
export const placementText = (p: Placement) => `Placement match ${p.played + 1} of ${p.of}`

export function placementProgress({ played, of }: Placement): string {
  if (!played) return `Play ${of} placement matches to find your level.`
  const left = of - played
  return `You have ${left} placement ${left === 1 ? 'match' : 'matches'} left.`
}

export const placedText = ({ label, trophies }: Pick<ArenaRank, 'label' | 'trophies'>) => `You're placed in ${label} with ${trophies.toLocaleString()} trophies.`

/** What starting a season does to a player's trophies, or null if they have none. */
export function resetText({ before, after }: { before: number; after: number }, season: number): string | null {
  if (!before) return null
  if (before === after) return `You keep all your ${before.toLocaleString()} trophies at the start of Season ${season}.`
  return `Your trophies: ${before.toLocaleString()} now, ${after.toLocaleString()} at the start of Season ${season}.`
}

/** What the next win in a row adds, as the main part and the rest, or null for nothing extra. */
export function nextWin({ nextWinBonus, nextWinBoosted }: Omit<Streak, 'pays'>): [string, string] | null {
  if (nextWinBonus) return [`+${nextWinBonus} bonus trophies`, nextWinBoosted ? ' and a boosted reward card' : '']
  return nextWinBoosted ? ['a boosted reward card', ''] : null
}
