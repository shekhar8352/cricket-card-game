import { MIN_MATCHES, PITCHES, winRate } from '../../lib/splits'
import type { Splits } from '../../types/engine'
import { Panel } from '../ui/chrome'
import { Records, type RecordRow } from './Records'
import { TrendChart } from './TrendChart'

/** The scoring trend, then won and lost by pitch, by batting first or second, and by opponent. name: whose team it is. */
export function Overview({ splits: s, name }: { splits: Splits; name: string }) {
  const groups: { title: string; rows: RecordRow[] }[] = [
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
