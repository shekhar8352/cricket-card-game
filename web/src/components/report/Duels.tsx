import { shortName } from '../../lib/cardStats'
import type { InningsReport } from '../../lib/matchReport'
import { Panel } from '../ui/chrome'

/** Each batter against each bowler. A pair who never met is blank. */
export function Duels({ report, name }: { report: InningsReport; name: (id: string) => string }) {
  const batters = report.batters.filter((b) => report.duels.some((d) => d.batterId === b.id))
  const bowlers = report.bowlers.map((b) => name(b.id))
  return (
    <Panel>
      <h2 className="font-display text-2xl font-semibold">Head to head</h2>
      <p className="mt-1 text-sm text-muted sm:text-base">Each batter’s runs against each bowler, with balls in brackets. “Out” means that bowler took the wicket.</p>
      <div className="mt-2 overflow-x-auto">
        <table className="w-full tabular text-sm">
          <caption className="sr-only">Runs and balls for each batter against each bowler</caption>
          <thead>
            <tr className="text-muted">
              <th scope="col" className="py-1 text-left font-semibold">Batter</th>
              {report.bowlers.map((b, i) => <th key={b.id} scope="col" title={bowlers[i]} className="py-1 pl-2 text-right font-semibold">{shortName(bowlers[i], bowlers)}</th>)}
            </tr>
          </thead>
          <tbody>
            {batters.map((b) => (
              <tr key={b.id} className="border-t border-border">
                <th scope="row" className="py-2 text-left font-medium">{name(b.id)}</th>
                {report.bowlers.map((w) => {
                  const d = report.duels.find((x) => x.batterId === b.id && x.bowlerId === w.id)
                  return <td key={w.id} className="py-2 pl-2 text-right align-top">{d && <><span className="whitespace-nowrap">{d.runs} ({d.balls})</span>{d.wickets > 0 && <b className="block">out</b>}</>}</td>
                })}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </Panel>
  )
}
