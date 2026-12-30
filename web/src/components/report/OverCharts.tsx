import { Bar, BarChart, CartesianGrid, LabelList, Line, LineChart, Rectangle, ReferenceDot, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import { type ChaseRate, type InningsReport, type OverLine, type ScorePoint } from '../../lib/matchReport'
import { BALLS_PER_OVER, OVERS } from '../../lib/matchState'
import { ChartFrame, ChartTip, type LegendKey, type ReportSide } from './ChartFrame'
import { AXIS, CURSOR, GRID, axisName } from './chartStyle'

/** Both innings in the order they were played, and the side that batted in each. */
interface Both {
  reports: InningsReport[]
  sides: ReportSide[]
}

/** Beside the end of a line: a little above the higher one, a little below the lower one. */
const endLabel = (above: boolean) => ({ position: above ? 'insideBottomLeft' : 'insideTopLeft', offset: 4 }) as const
const wicketMark = (n = 0) => (n === 0 ? '' : n === 1 ? 'W' : `${n}W`)
const legend = (sides: ReportSide[], mark: LegendKey['mark']): LegendKey[] => sides.map((s) => ({ label: s.name, color: s.color, mark }))

/** Runs in each over, side by side. */
export function RunsPerOver({ reports, sides }: Both) {
  const data = Array.from({ length: OVERS }, (_, over) => {
    const lines = reports.map((r) => r.overs.find((o) => o.over === over))
    return { over: over + 1, lines, first: lines[0]?.runs, second: lines[1]?.runs, firstW: wicketMark(lines[0]?.wickets), secondW: wicketMark(lines[1]?.wickets) }
  })
  const cell = (o?: OverLine) => (o ? `${o.runs}${o.wickets ? ` (${wicketMark(o.wickets)})` : ''}` : '–')
  return (
    <ChartFrame
      title="Runs per over"
      lede={<span className="text-muted">W is a wicket, 2W two wickets.</span>}
      legend={legend(sides, 'bar')}
      table={{ head: ['Over', ...sides.map((s) => s.name)], rows: data.map((d) => [d.over, cell(d.lines[0]), cell(d.lines[1])]) }}
    >
      <ResponsiveContainer width="100%" height="100%">
        <BarChart data={data} aria-label="Runs per over" barGap={2} margin={{ top: 18, right: 4, bottom: 12, left: 0 }}>
          <CartesianGrid {...GRID} />
          <XAxis dataKey="over" {...AXIS} axisLine={{ stroke: 'var(--border)' }} label={axisName('Overs')} />
          <YAxis {...AXIS} axisLine={false} width={32} allowDecimals={false} />
          <Tooltip
            cursor={{ fill: 'var(--fg)', fillOpacity: 0.06 }} isAnimationActive={false}
            content={({ active, payload }) => {
              const d = payload?.[0]?.payload as (typeof data)[number] | undefined
              return active && d ? <ChartTip title={`Over ${d.over}`} rows={sides.flatMap((s, i) => (d.lines[i] ? [{ value: cell(d.lines[i]), label: s.name, color: s.color }] : []))} /> : null
            }}
          />
          {/* With a shape of its own, an over of no runs still gets its wicket mark; Recharts drops empty bars and their labels otherwise. */}
          {sides.map((s, i) => (
            <Bar key={i} dataKey={i ? 'second' : 'first'} fill={s.color} maxBarSize={24} radius={[4, 4, 0, 0]} shape={(bar: object) => <Rectangle {...bar} />} isAnimationActive={false}>
              <LabelList dataKey={i ? 'secondW' : 'firstW'} position="top" fill="var(--fg)" fontSize={12} fontWeight={700} />
            </Bar>
          ))}
        </BarChart>
      </ResponsiveContainer>
    </ChartFrame>
  )
}

/** Both scores after each legal ball, from the same start. */
export function ScoreLines({ points, reports, sides }: Both & { points: ScorePoint[] }) {
  const keys = [['first', 'firstOut'], ['second', 'secondOut']] as const
  const ends = keys.map(([key]) => points.filter((p) => p[key] != null).at(-1))
  const total = (i: number) => `${ends[i]?.[keys[i][0]] ?? 0}/${reports[i].overs.reduce((n, o) => n + o.wickets, 0)}`
  const at = (over: number, key: 'first' | 'second') => points[over * BALLS_PER_OVER]?.[key] ?? '–'
  const overs = Array.from({ length: OVERS }, (_, i) => i + 1)
  return (
    <ChartFrame
      title="Score, ball by ball"
      lede={<span className="text-muted">A dot on a line is a wicket.</span>}
      legend={legend(sides, 'line')}
      table={{ head: ['After over', ...sides.map((s) => s.name)], rows: [...overs.map((o) => [o, at(o, 'first'), at(o, 'second')]), ['Final score', total(0), total(1)]] }}
    >
      <ResponsiveContainer width="100%" height="100%">
        <LineChart data={points} aria-label="Score, ball by ball" margin={{ top: 18, right: 66, bottom: 12, left: 0 }}>
          <CartesianGrid {...GRID} />
          <XAxis
            dataKey="ball" type="number" domain={[0, OVERS * BALLS_PER_OVER]} ticks={[0, ...overs.map((o) => o * BALLS_PER_OVER)]} interval={0} {...AXIS} axisLine={{ stroke: 'var(--border)' }}
            tickFormatter={(b: number) => String(b / BALLS_PER_OVER)} label={axisName('Overs')}
          />
          <YAxis {...AXIS} axisLine={false} width={32} allowDecimals={false} />
          <Tooltip
            cursor={CURSOR} isAnimationActive={false}
            content={({ active, payload }) => {
              const p = payload?.[0]?.payload as ScorePoint | undefined
              if (!active || !p) return null
              return <ChartTip title={`After ${p.ball} ball${p.ball === 1 ? '' : 's'}`} rows={sides.flatMap((s, i) => (p[keys[i][0]] == null ? [] : [{ value: `${p[keys[i][0]]}${p[keys[i][1]] ? ' (W)' : ''}`, label: s.name, color: s.color }]))} />
            }}
          />
          {sides.map((s, i) => (
            <Line
              key={i} dataKey={keys[i][0]} stroke={s.color} strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" isAnimationActive={false}
              dot={({ key, cx, cy, payload }) => (payload[keys[i][1]] ? <circle key={key} cx={cx} cy={cy} r={5} fill={s.color} stroke="var(--card-bg)" strokeWidth={2} /> : <g key={key} />)}
              activeDot={{ r: 5, stroke: 'var(--card-bg)', strokeWidth: 2, fill: s.color }}
            />
          ))}
          {/* The higher total is written higher, so the two never meet. */}
          {ends.map((p, i) => {
            const mine = p?.[keys[i][0]]
            if (!p || mine == null) return null
            const other = ends[1 - i]?.[keys[1 - i][0]] ?? -1
            const above = mine > other || (mine === other && i === 0)
            return <ReferenceDot key={i} x={p.ball} y={mine} r={0} label={{ value: `${sides[i].short} ${total(i)}`, ...endLabel(above), fill: 'var(--fg)', fontSize: 12, fontWeight: 700 }} />
          })}
        </LineChart>
      </ResponsiveContainer>
    </ChartFrame>
  )
}

/** The rate the chase was going at against the rate it needed. */
export function ChaseRates({ rates, reports, sides }: Both & { rates: ChaseRate[] }) {
  const data = rates.map((r) => ({ ...r, over: r.over + 1 }))
  const target = (reports[0].overs.at(-1)?.score ?? 0) + 1
  const chasing = sides[1]
  const last = data[data.length - 1]
  const keys: (LegendKey & { key: 'rate' | 'required' })[] = [
    { key: 'rate', label: 'Runs an over so far', color: chasing.color, mark: 'line' },
    { key: 'required', label: 'Runs an over needed', color: 'var(--fg)', mark: 'dashed' },
  ]
  return (
    <ChartFrame
      title="The chase"
      lede={`${chasing.name} needed ${target} to win, ${(target / OVERS).toFixed(1)} an over.`}
      legend={keys}
      table={{ head: ['After over', 'So far', 'Needed'], rows: data.map((d) => [d.over, d.rate.toFixed(1), d.required.toFixed(1)]) }}
    >
      <ResponsiveContainer width="100%" height="100%">
        <LineChart data={data} aria-label="The chase" margin={{ top: 18, right: 38, bottom: 12, left: 0 }}>
          <CartesianGrid {...GRID} />
          <XAxis dataKey="over" type="number" domain={[1, last.over]} ticks={data.map((d) => d.over)} interval={0} padding={{ left: 12 }} {...AXIS} axisLine={{ stroke: 'var(--border)' }} label={axisName('After over')} />
          <YAxis {...AXIS} axisLine={false} width={32} allowDecimals={false} />
          <Tooltip
            cursor={CURSOR} isAnimationActive={false}
            content={({ active, payload }) => {
              const d = payload?.[0]?.payload as (typeof data)[number] | undefined
              return active && d ? <ChartTip title={`After over ${d.over}`} rows={keys.map((k) => ({ value: d[k.key].toFixed(1), label: k.key === 'rate' ? 'so far' : 'needed', color: k.color }))} /> : null
            }}
          />
          {keys.map((k) => (
            <Line
              key={k.key} dataKey={k.key} stroke={k.color} strokeWidth={2} strokeDasharray={k.mark === 'dashed' ? '6 4' : undefined} strokeLinecap="round" isAnimationActive={false}
              dot={{ r: 4, fill: k.color, stroke: 'var(--card-bg)', strokeWidth: 2, strokeDasharray: 'none' }} activeDot={{ r: 5, stroke: 'var(--card-bg)', strokeWidth: 2, fill: k.color }}
            />
          ))}
          {keys.map((k) => {
            const above = last[k.key] >= last[k.key === 'rate' ? 'required' : 'rate']
            return <ReferenceDot key={k.key} x={last.over} y={last[k.key]} r={0} label={{ value: last[k.key].toFixed(1), ...endLabel(above), fill: 'var(--fg)', fontSize: 12, fontWeight: 700 }} />
          })}
        </LineChart>
      </ResponsiveContainer>
    </ChartFrame>
  )
}
