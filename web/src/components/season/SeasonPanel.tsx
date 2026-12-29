import type { ReactNode } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { CalendarDays, Crown } from 'lucide-react'
import { cn } from '../../lib/cn'
import { goalsLine } from '../../lib/goals'
import { day, levelWords, weekday } from '../../lib/season'
import { placementProgress } from '../../lib/trophies'
import type { SeasonState } from '../../types/engine'
import { PlacementSteps } from '../trophy/PlacementSteps'
import { Button } from '../ui/button'

/**
 * The season in one notice: the choice a player owes, the first season's date,
 * or the season being played, under any legend they can choose. Nothing without
 * seasons.
 */
export function SeasonPanel({ season }: { season?: SeasonState }) {
  const nav = useNavigate()
  if (!season) return null
  const { now, next, owes, placement, goals, claims = [] } = season
  const show = (title: string, body: ReactNode, action?: string, to = '/season') => (
    <section className={cn('flex flex-wrap items-center gap-x-4 gap-y-3 rounded-2xl border p-4 sm:p-5', owes ? 'border-2 border-cta/60 bg-cta/10' : 'border-border bg-card')}>
      <CalendarDays size={24} className="shrink-0 text-cta" aria-hidden />
      <div className="min-w-0 flex-1 basis-56">
        <h2 className="font-bold text-lg leading-tight">{title}</h2>
        <p className={owes ? undefined : 'text-muted'}>{body}</p>
        {goals && !owes && (
          <Link to="/season" className="inline-flex min-h-11 items-center font-semibold text-accent underline underline-offset-2 tabular">{goalsLine(goals)}</Link>
        )}
      </div>
      {placement && <PlacementSteps placement={placement} />}
      {action && <Button variant={owes ? 'primary' : 'outline'} className="w-full sm:w-auto" onClick={() => nav(to)}>{action}</Button>}
    </section>
  )

  if (now && owes) return show(`Season ${now.number} has started`, 'Choose your 14 to play. No card is lost until you confirm.', 'Choose your 14')
  if (now) {
    const levels = now.nextLimit
      ? `Cards can reach level ${now.levelLimit} this week, and ${levelWords(now.nextLimit.level)} from ${weekday(now.nextLimit.at)}.`
      : 'Cards can reach their own maximum level.'
    const news = placement ? `${placementProgress(placement)} ${levels}` : levels
    const running = show(
      `Season ${now.number}, week ${now.week}`,
      next ? `${news} Season ${next.number} starts on ${day(next.startsAt)}, when you choose 14 cards to keep again.` : news,
      next ? 'Plan your 14' : undefined,
      '/season?plan',
    )
    if (!claims.length) return running
    return <div className="space-y-3"><ClaimNotice claims={claims} onChoose={() => nav('/season')} />{running}</div>
  }
  if (next) {
    return show(
      `Season ${next.number} starts on ${day(next.startsAt)}`,
      'You choose 14 cards to keep. The rest are lost for good. Keep at least 4 Silver and 2 Bronze cards to fill every place. Trophies above 1,200 are halved, to at most 3,100, and five placement matches set your start. Finish 16 goals in the season to choose a retired legend.',
      'Plan your 14',
    )
  }
  return null
}

/** A retired legend that waits to be chosen. It stands out like an owed choice, though it has no deadline. */
export function ClaimNotice({ claims, onChoose }: { claims: number[]; onChoose: () => void }) {
  const many = claims.length > 1
  return (
    <section className="flex flex-wrap items-center gap-x-4 gap-y-3 rounded-2xl border-2 border-cta/60 bg-cta/10 p-4 sm:p-5">
      <Crown size={24} className="shrink-0 text-cta" aria-hidden />
      <div className="min-w-0 flex-1 basis-56">
        <h2 className="font-bold text-lg leading-tight">{many ? 'Choose your legends' : 'Choose your legend'}</h2>
        <p>You earned {many ? 'retired legends' : 'a retired legend'} with your goals in {many ? 'Seasons' : 'Season'} {claims.slice(0, -1).join(', ')}{many && ' and '}{claims.at(-1)}.</p>
      </div>
      <Button className="w-full sm:w-auto" onClick={onChoose}>{many ? 'Choose your legends' : 'Choose your legend'}</Button>
    </section>
  )
}

/** On the Training page: who keeps what is spent now or, with `limits`, how far cards can go this week. */
export function SeasonNote({ season, limits }: { season?: SeasonState; limits?: boolean }) {
  if (!season) return null
  const { now, next, owes } = season
  const box = (children: ReactNode) => <p className="mb-4 rounded-xl border border-border bg-card px-4 py-3 text-sm">{children}</p>
  const link = (text: string, to = '/season') => <Link to={to} className="font-semibold text-accent underline underline-offset-2">{text}</Link>

  if (now && owes) return box(<>Season {now.number} has started. Only the two cards that stay trained keep what you spend here. {link('Choose your 14')}</>)
  if (next) return box(<>Season {next.number} starts on {day(next.startsAt)}. After that, only the two cards that stay trained keep what you spend here. {link('Plan your 14', '/season?plan')}</>)
  if (limits && now?.nextLimit) {
    return box(<>Cards can reach level {now.levelLimit} this week, and {levelWords(now.nextLimit.level)} from {weekday(now.nextLimit.at)}. Extra XP is saved on the card. Cards that stayed trained have no weekly limit.</>)
  }
  return null
}
