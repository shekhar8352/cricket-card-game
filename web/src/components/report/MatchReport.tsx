import { useMemo, useState } from 'react'
import { chaseRates, inningsReport, mainBalls, scoreLines, shotMarks, turningPoint, winCurve } from '../../lib/matchReport'
import type { MatchDTO } from '../../types/engine'
import { Choice, Panel } from '../ui/chrome'
import type { ReportSide } from './ChartFrame'
import { Duels } from './Duels'
import { ChaseRates, RunsPerOver, ScoreLines } from './OverCharts'
import { Phases } from './Phases'
import { ShotMap } from './ShotMap'
import { Stands } from './Stands'
import { WinChanceChart } from './WinChanceChart'

/** Why the match was won or lost, counted from its balls. The Super Over isn't part of it. */
export function MatchReport({ m, sideName, cardName }: { m: MatchDTO; sideName: (side: string) => string; cardName: (id: string) => string }) {
  const { result, homeWin, youAreHome } = m
  const [yours, setYours] = useState(true)
  const report = useMemo(() => {
    if (!result) return null
    const balls = mainBalls(result.balls ?? [])
    const reports = ([0, 1] as const).map((i) => inningsReport(i, result.innings[i].battingSide, balls))
    const curve = winCurve(balls, homeWin, youAreHome)
    return { balls, reports, curve, turn: curve && turningPoint(balls, curve, reports), points: scoreLines(balls), rates: chaseRates(reports[0], reports[1]) }
  }, [result, homeWin, youAreHome])
  if (!result || !report || report.balls.length === 0) return <p className="text-muted">This match has no ball-by-ball record.</p>

  const { balls, reports, curve, turn, points, rates } = report
  const yourSide = youAreHome ? 'home' : 'away'
  const sides = reports.map((r): ReportSide => {
    const name = sideName(r.battingSide)
    return r.battingSide === yourSide ? { name, short: 'You', color: 'var(--chart-you)' } : { name, short: 'Them', color: 'var(--chart-them)' }
  })
  const youBattedFirst = reports[0].battingSide === yourSide
  const shown = youBattedFirst === yours ? 0 : 1
  const inn = reports[shown]
  const left = new Set([...(m.homeLineup?.cards ?? []), ...(m.awayLineup?.cards ?? [])].filter((c) => c.batHand === 'left').map((c) => c.id))
  const leftHanded = (id: string) => left.has(id)

  return (
    <div className="grid gap-4 lg:grid-cols-2">
      {curve ? (
        <WinChanceChart balls={balls} curve={curve} turn={turn} youBattedFirst={youBattedFirst} superOver={!!result.superOver} you={sides[youBattedFirst ? 0 : 1]} className="lg:col-span-2" />
      ) : (
        <Panel className="lg:col-span-2">
          <h2 className="font-display text-2xl font-semibold">Your chance of winning</h2>
          <p className="text-muted">This match was played before win chances were saved.</p>
        </Panel>
      )}
      <RunsPerOver reports={reports} sides={sides} />
      <ScoreLines points={points} reports={reports} sides={sides} />
      {/* A chase of less than two overs is too short to follow. */}
      {rates.length > 1 && <ChaseRates rates={rates} reports={reports} sides={sides} />}
      <Phases reports={reports} sides={sides} wide={rates.length < 2} />

      <div className="flex flex-wrap gap-2 lg:col-span-2" role="group" aria-label="Whose innings to show below">
        <Choice pressed={yours} onClick={() => setYours(true)}>Your innings</Choice>
        <Choice pressed={!yours} onClick={() => setYours(false)}>Their innings</Choice>
      </div>
      <Stands stands={inn.stands} color={sides[shown].color} name={cardName} />
      <Duels report={inn} name={cardName} />
      <ShotMap
        key={shown} marks={shotMarks(balls.filter((b) => b.innings === shown), leftHanded)} name={cardName} leftHanded={leftHanded}
        batters={inn.batters.filter((b) => b.balls > 0).map((b) => b.id)}
      />
    </div>
  )
}
