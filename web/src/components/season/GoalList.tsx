import { Check, Lock } from 'lucide-react'
import { cn } from '../../lib/cn'
import { goalText } from '../../lib/goals'
import { weekday } from '../../lib/season'
import type { GoalCount, GoalStep, SeasonView } from '../../types/engine'
import { ProgressBar } from '../ui/chrome'

/** The season's goals as one mark each: the ones a retired legend needs, then the rest for a gold mark. */
export function GoalTrack({ count: { done, need, total } }: { count: GoalCount }) {
  const part = (from: number, to: number, colour: string, note: string) => (
    <div className="min-w-0" style={{ flex: to - from }} aria-hidden>
      <div className="flex gap-[3px] sm:gap-1">
        {Array.from({ length: to - from }, (_, i) => (
          <span key={i} className={cn('h-3 flex-1 rounded-[3px]', from + i < done ? colour : 'bg-black/10 dark:bg-white/15')} />
        ))}
      </div>
      <p className="mt-1 text-right text-xs sm:text-sm text-muted">{note}</p>
    </div>
  )
  return (
    <div role="progressbar" aria-label="Season goals" aria-valuemin={0} aria-valuemax={total} aria-valuenow={done} aria-valuetext={`${done} of ${total} goals done`} className="flex gap-2 sm:gap-3">
      {part(0, need, 'bg-cta', `${need}: retired legend`)}
      {part(need, total, 'bg-[#f2b705]', `${total}: gold mark`)}
    </div>
  )
}

/** Every week of the season: the goals of those that are open, and when the others open. */
export function GoalWeeks({ weeks }: { weeks: SeasonView['weeks'] }) {
  const later = weeks.filter((w) => !w.goals)
  return (
    <div className="grid gap-x-8 gap-y-6 lg:grid-cols-2">
      {weeks.map(({ week, goals }) => goals && (
        <section key={week} aria-labelledby={`week-${week}`}>
          <h3 id={`week-${week}`} className="font-display text-xl font-bold">Week {week}</h3>
          <ul className="mt-1 divide-y divide-border border-y border-border">
            {goals.map((g) => <Goal key={g.id} goal={g} />)}
          </ul>
        </section>
      ))}
      {later.length > 0 && (
        <section aria-labelledby="later-weeks">
          <h3 id="later-weeks" className="font-display text-xl font-bold">Later weeks</h3>
          <ul className="mt-1 divide-y divide-border border-y border-border">
            {later.map(({ week, opensAt }) => (
              <li key={week} className="flex items-center gap-3 py-3 text-muted">
                <Lock size={18} className="shrink-0" aria-hidden />
                <span>Week {week} opens on {weekday(opensAt)}</span>
              </li>
            ))}
          </ul>
        </section>
      )}
    </div>
  )
}

function Goal({ goal }: { goal: GoalStep }) {
  const done = goal.now >= goal.of
  const text = goalText(goal)
  return (
    <li className="py-3">
      <div className="flex items-start justify-between gap-3">
        <span className="font-medium">{text}</span>
        {done
          ? <span className="inline-flex shrink-0 items-center gap-1 font-semibold text-success"><Check size={18} strokeWidth={3} aria-hidden /> Done</span>
          : <span className="shrink-0 tabular text-muted">{goal.now} of {goal.of}</span>}
      </div>
      {!done && <div className="mt-2"><ProgressBar value={(goal.now / goal.of) * 100} label={text} /></div>}
    </li>
  )
}
