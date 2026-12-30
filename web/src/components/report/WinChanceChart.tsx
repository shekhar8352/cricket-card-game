import { CartesianGrid, Line, LineChart, ReferenceArea, ReferenceLine, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import { shownPercent } from '../../lib/calls'
import { turnText, type Turn } from '../../lib/matchReport'
import type { BallEvent } from '../../types/engine'
import { ChartFrame, ChartTip, type ReportSide } from './ChartFrame'
import { AXIS, CURSOR, GRID, axisName } from './chartStyle'

interface Point { n: number; chance: number; ball: BallEvent }

const innings = (b: BallEvent) => (b.innings === 0 ? 'First innings' : 'Chase')

/**
 * Your chance of winning after every ball, with the over that moved it most.
 * superOver: the match went on after the last ball, so nothing is certain on it.
 */
export function WinChanceChart({ balls, curve, turn, youBattedFirst, superOver, you, className }: {
  balls: BallEvent[]
  curve: number[]
  turn: Turn | null
  youBattedFirst: boolean
  superOver: boolean
  you: ReportSide
  className?: string
}) {
  const points: Point[] = balls.map((ball, i) => ({ n: i + 1, chance: curve[i], ball }))
  const last = points[points.length - 1]
  const shown = (p: Point) => `${shownPercent(p.chance / 100, p === last && !superOver)}%`
  const overEnds = points.filter((p, i) => points[i + 1]?.ball.over !== p.ball.over || points[i + 1]?.ball.innings !== p.ball.innings)
  const chaseFrom = points.find((p) => p.ball.innings === 1)
  const turned = turn ? points.filter((p) => p.ball.innings === turn.innings && p.ball.over === turn.over) : []
  const ended = turned[turned.length - 1] === last && !superOver

  return (
    <ChartFrame
      title="Your chance of winning"
      lede={<><b>{turn ? 'Turning point.' : 'No turning point.'}</b> {turn ? turnText(turn, (turn.innings === 0) === youBattedFirst, ended) : 'No single over decided this match.'}{superOver && ' It went to a Super Over.'}</>}
      table={{ head: ['After', 'Score', 'Your chance'], rows: overEnds.map((p) => [`${innings(p.ball)}, over ${p.ball.over + 1}`, `${p.ball.score}/${p.ball.wickets}`, shown(p)]) }}
      className={className}
    >
      <ResponsiveContainer width="100%" height="100%">
        <LineChart data={points} aria-label="Your chance of winning" margin={{ top: 8, right: 44, bottom: 12, left: 0 }}>
          <CartesianGrid {...GRID} />
          <XAxis
            dataKey="n" type="number" domain={[1, points.length]} ticks={overEnds.map((p) => p.n)} interval={0} {...AXIS} axisLine={{ stroke: 'var(--border)' }}
            tickFormatter={(n: number) => String(points[n - 1].ball.over + 1)}
            label={axisName('Overs')}
          />
          <YAxis domain={[0, 100]} ticks={[0, 50, 100]} {...AXIS} axisLine={false} width={44} tickFormatter={(v: number) => `${v}%`} />
          {turned.length > 0 && <ReferenceArea x1={Math.max(1, turned[0].n - (turn!.over === 0 ? 0 : 1))} x2={turned[turned.length - 1].n} fill="var(--fg)" fillOpacity={0.08} />}
          <ReferenceLine y={50} stroke="var(--muted)" strokeWidth={1.5} strokeDasharray="6 4" />
          {chaseFrom && <ReferenceLine x={chaseFrom.n - 0.5} stroke="var(--muted)" strokeWidth={1} label={{ value: 'Chase', position: 'insideTopLeft', fill: 'var(--fg)', fontSize: 12 }} />}
          <Tooltip
            cursor={CURSOR} isAnimationActive={false}
            content={({ active, payload }) => {
              const p = payload?.[0]?.payload as Point | undefined
              return active && p ? <ChartTip title={`${innings(p.ball)}, over ${p.ball.over + 1}: ${p.ball.score}/${p.ball.wickets}`} rows={[{ value: shown(p), label: 'your chance', color: you.color }]} /> : null
            }}
          />
          <Line
            dataKey="chance" stroke={you.color} strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" dot={false} isAnimationActive={false}
            activeDot={{ r: 5, stroke: 'var(--card-bg)', strokeWidth: 2, fill: you.color }}
          />
          <ReferenceLine y={last.chance} stroke="transparent" label={{ value: shown(last), position: 'right', fill: 'var(--fg)', fontSize: 13, fontWeight: 700 }} />
        </LineChart>
      </ResponsiveContainer>
    </ChartFrame>
  )
}
