import { cn } from '../../lib/cn'
import type { InningsReport } from '../../lib/matchReport'
import { PHASES } from '../../lib/strategy'
import { Panel } from '../ui/chrome'
import { Key, type ReportSide } from './ChartFrame'

/** How each side did at the start, in the middle and at the end. wide: it has a whole row of the page. */
export function Phases({ reports, sides, wide }: { reports: InningsReport[]; sides: ReportSide[]; wide: boolean }) {
  return (
    <Panel className={wide ? 'lg:col-span-2' : undefined}>
      <h2 className="font-display text-2xl font-semibold">Phase by phase</h2>
      <p className="mt-1 text-sm text-muted sm:text-base">Dots are balls without a run.</p>
      <div className={cn('mt-2 grid gap-x-8 gap-y-4', wide && 'lg:grid-cols-2')}>
        {reports.map((r, i) => (
          <table key={i} className="w-full tabular text-sm">
            <caption className="py-1 text-left font-semibold"><span className="flex items-center gap-1.5"><Key color={sides[i].color} mark="bar" /><span className="[overflow-wrap:anywhere]">{sides[i].name}</span></span></caption>
            <thead><tr className="text-muted">{['Phase', 'Runs', 'Wickets', 'Dots', '4s, 6s'].map((h, c) => <th key={h} scope="col" className={c ? 'py-1 pl-2 text-right font-semibold' : 'py-1 text-left font-semibold'}>{h}</th>)}</tr></thead>
            <tbody>
              {PHASES.map((p, n) => {
                const t = r.phases[n]
                return (
                  <tr key={p.label} className="border-t border-border">
                    <th scope="row" className="py-1 text-left font-medium">{p.label} <span className="block text-xs font-normal text-muted">{p.overs}</span></th>
                    {(t ? [t.runs, t.wickets, `${t.dots} of ${t.balls}`, t.fours + t.sixes] : ['–', '–', '–', '–']).map((v, c) => <td key={c} className="whitespace-nowrap py-1 pl-2 text-right">{v}</td>)}
                  </tr>
                )
              })}
            </tbody>
          </table>
        ))}
      </div>
    </Panel>
  )
}
