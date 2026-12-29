import type { GoalCount, GoalStep } from '../types/engine'

/** A goal in full, such as "Win 3 matches after batting first". The server's text is what one win has to do. */
export function goalText({ text, of }: Pick<GoalStep, 'text' | 'of'>): string {
  if (text.includes('different captains')) return text.replace('different captains', `${of} different captains`)
  if (text.startsWith('Win a chase')) return of === 1 ? text : text.replace('Win a chase', `Win ${of} chases`)
  return text.replace(/^Win/, of === 1 ? 'Win once' : `Win ${of} matches`)
}

/** What one match did for a goal, such as "Win on a green seamer: 1 of 2". */
export const goalStep = ({ text, now, of }: Pick<GoalStep, 'text' | 'now' | 'of'>) => `${text}: ${now} of ${of}`

/** How far a player is with the season's goals. */
export function goalsLine({ done, need, total }: GoalCount): string {
  if (done >= total) return `All ${total} goals done`
  return done >= need ? "You've earned a retired legend" : `${done} of ${need} goals`
}
