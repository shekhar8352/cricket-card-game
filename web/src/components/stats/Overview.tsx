import { cn } from '../../lib/cn'
import { MIN_MATCHES, PITCHES, winRate } from '../../lib/splits'
import type { SplitRecord, Splits } from '../../types/engine'
import { Panel } from '../ui/chrome'
import { TrendChart } from './TrendChart'

interface Row {
  label: string
  record?: SplitRecord
}

/** The scoring trend, then won and lost by pitch, by batting first or second, and by opponent. name: whose team it is. */
export function Overview({ splits: s, name }: { splits: Splits; name: string }) {
  const groups: { title: string; rows: Row[] }[] = [
    { title: 'Pitch', rows: PITCHES.map((p) => ({ label: p.label, record: s.pitches[p.code] })) },
    { title: 'Batting', rows: [{ label: 'First', record: s.order.first }, { label: 'Second', record: s.order.second }] },
    { title: 'Against', rows: [{ label: 'Players', record: s.opponents.players }, { label: 'Bots', record: s.opponents.bots }] },
  ]
  const thin = groups.some((g) => g.rows.some((r) => r.record && winRate(r.record).thin))
  const unknown = s.total.matches - Object.values(s.pitches).reduce((n, r) => n + r.matches, 0)
  return (
    <div className="space-y-4">
      <TrendChart recent={s.recent} name={name} />
      <Panel>
        <h2 className="font-display text-2xl font-semibold">Won and lost</h2>
        <p className="mt-1 max-w-prose text-sm text-muted sm:text-base">
          A win rate shows what happened, not why.{thin && ` Grey ones rest on fewer than ${MIN_MATCHES} matches.`}
        </p>
        <div className="mt-3 grid gap-x-8 gap-y-5 lg:grid-cols-3">
          {groups.map((g) => <Records key={g.title} title={g.title} rows={g.rows} tied={s.total.tied > 0} />)}
        </div>
        {unknown > 0 && s.total.matches > unknown && (
          <p className="mt-3 text-sm text-muted">{unknown === 1 ? 'One of the oldest matches has no pitch saved, so it isn’t' : `${unknown} of the oldest matches have no pitch saved, so they aren’t`} counted under Pitch.</p>
        )}
      </Panel>
    </div>
  )
}

/** Rows without a match are left out. */
function Records({ title, rows, tied }: { title: string; rows: Row[]; tied: boolean }) {
  const shown = rows.flatMap((r) => (r.record ? [{ label: r.label, record: r.record }] : []))
  if (shown.length === 0) return null
  const head = [title, 'Won', 'Lost', ...(tied ? ['Tied'] : []), 'Win rate']
  return (
    <table className="w-full self-start tabular text-sm">
      <caption className="sr-only">Won and lost: {title.toLowerCase()}</caption>
      <thead>
        <tr className="text-muted">{head.map((h, i) => <th key={h} scope="col" className={cn('py-1 font-semibold', i ? 'whitespace-nowrap pl-3 text-right' : 'text-left text-fg')}>{h}</th>)}</tr>
      </thead>
      <tbody>
        {shown.map(({ label, record: r }) => {
          const rate = winRate(r)
          return (
            <tr key={label} className="border-t border-border">
              <th scope="row" className="w-full py-1.5 text-left font-medium">
                {label}
                <span className="mt-1 block h-1.5 overflow-hidden rounded-full meter-track" aria-hidden>
                  <span className={cn('block h-full rounded-full', rate.thin ? 'bg-muted/60' : 'bg-[var(--chart-you)]')} style={{ width: `${rate.value ?? 0}%` }} />
                </span>
              </th>
              {[r.won, r.lost, ...(tied ? [r.tied] : [])].map((n, i) => <td key={i} className="py-1.5 pl-3 text-right align-top">{n}</td>)}
              <td className={cn('py-1.5 pl-3 text-right align-top', rate.thin ? 'text-muted' : 'font-bold')}>{rate.text}</td>
            </tr>
          )
        })}
      </tbody>
    </table>
  )
}
