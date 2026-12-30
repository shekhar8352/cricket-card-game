import { CartesianGrid, Line, LineChart, ReferenceDot, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import { rateTicks, TREND_MATCHES, trend } from '../../lib/splits'
import type { Recent } from '../../types/engine'
import { ChartFrame, ChartTip } from '../report/ChartFrame'
import { AXIS, CURSOR, GRID, axisName } from '../report/chartStyle'
import { Panel } from '../ui/chrome'

const TITLE = 'Runs an over'
const day = (at: string) => new Date(at).toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' })
const ago = (n: number) => (n === 0 ? 'Latest' : String(n))

/** How fast a team and its opponents have scored lately. name: whose team it is. */
export function TrendChart({ recent, name }: { recent: Recent[]; name: string }) {
  const points = trend(recent)
  const data = points.map((p, i) => ({ ...p, x: i - points.length + 1 }))
  const last = data.at(-1)
  if (!last) {
    return (
      <Panel>
        <h2 className="font-display text-2xl font-semibold">{TITLE}</h2>
        <p className="mt-1 text-muted">This chart averages {TREND_MATCHES} matches at a time, so it starts at {TREND_MATCHES}. There {recent.length === 1 ? 'is' : 'are'} {recent.length} here so far.</p>
      </Panel>
    )
  }
  const sides = [{ key: 'you', name, color: 'var(--chart-you)' }, { key: 'them', name: 'Opponents', color: 'var(--chart-them)' }] as const
  const rates = rateTicks(points)
  const first = data[0].x
  const ticks = first > -10 && first < 0 ? [first, 0] : [-40, -30, -20, -10, 0].filter((x) => x >= first)
  return (
    <ChartFrame
      title={TITLE}
      lede={<span className="text-muted">Each point averages {TREND_MATCHES} matches: that one and the {TREND_MATCHES - 1} before it.</span>}
      legend={sides.map((s) => ({ label: s.name, color: s.color, mark: 'line' }))}
      table={{ head: ['Matches up to', ...sides.map((s) => s.name)], rows: data.toReversed().map((d) => [day(d.at), d.you.toFixed(1), d.them.toFixed(1)]) }}
    >
      <ResponsiveContainer width="100%" height="100%">
        <LineChart data={data} aria-label={TITLE} margin={{ top: 18, right: 38, bottom: 12, left: 0 }}>
          <CartesianGrid {...GRID} />
          <XAxis
            dataKey="x" type="number" domain={[Math.min(first, -1), 0]} ticks={ticks} interval={0} {...AXIS} axisLine={{ stroke: 'var(--border)' }}
            tickFormatter={(x: number) => ago(-x)} label={axisName('Matches ago')}
          />
          <YAxis {...AXIS} axisLine={false} width={32} ticks={rates} interval={0} domain={[rates[0], rates[rates.length - 1]]} />
          <Tooltip
            cursor={CURSOR} isAnimationActive={false}
            content={({ active, payload }) => {
              const d = payload?.[0]?.payload as (typeof data)[number] | undefined
              return active && d ? <ChartTip title={`${TREND_MATCHES} matches up to ${day(d.at)}`} rows={sides.map((s) => ({ value: d[s.key].toFixed(1), label: s.name, color: s.color }))} /> : null
            }}
          />
          {sides.map((s) => (
            <Line
              key={s.key} dataKey={s.key} stroke={s.color} strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" isAnimationActive={false}
              dot={data.length === 1 ? { r: 4, fill: s.color, stroke: 'var(--card-bg)', strokeWidth: 2 } : false} activeDot={{ r: 5, stroke: 'var(--card-bg)', strokeWidth: 2, fill: s.color }}
            />
          ))}
          {sides.map((s) => {
            const above = s.key === 'you' ? last.you >= last.them : last.them > last.you
            return (
              <ReferenceDot
                key={s.key} x={0} y={last[s.key]} r={0}
                label={{ value: last[s.key].toFixed(1), position: above ? 'insideBottomLeft' : 'insideTopLeft', offset: 4, fill: 'var(--fg)', fontSize: 12, fontWeight: 700 }}
              />
            )
          })}
        </LineChart>
      </ResponsiveContainer>
    </ChartFrame>
  )
}
