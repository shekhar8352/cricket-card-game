import { cn } from '../../lib/cn'
import type { Figure, TeamRow } from '../../lib/splits'
import { Panel } from '../ui/chrome'

/** A number in a table: grey when it rests on too few balls or matches. */
export function FigureCell({ figure: f, strong }: { figure: Figure; strong?: boolean }) {
  return (
    <td className={cn('whitespace-nowrap py-2 pl-2 text-right sm:pl-3', f.thin ? 'text-muted' : strong && 'font-bold')}>
      {f.text}{f.thin && f.value !== null && <span className="sr-only"> (too few to go by)</span>}
    </td>
  )
}

/** Rows of figures with a name for each, inside an @container. The names stay put while a narrow box scrolls. caption is only read out. */
export function FigureTable({ caption, corner, columns, rows }: { caption: string; corner: string; columns: string[]; rows: TeamRow[] }) {
  return (
    <table className="w-full tabular text-sm">
      <caption className="sr-only">{caption}</caption>
      <thead>
        <tr className="align-bottom text-muted">
          <th scope="col" className="sticky left-0 z-10 bg-[var(--card-bg)] @2xl:bg-transparent py-1 text-left font-semibold">{corner}</th>
          {columns.map((c) => <th key={c} scope="col" className="py-1 pl-2 text-right font-semibold sm:pl-3">{c}</th>)}
        </tr>
      </thead>
      <tbody>
        {rows.map((r, n) => (
          <tr key={n} className="border-t border-border">
            <th scope="row" className="sticky left-0 z-10 min-w-24 bg-[var(--card-bg)] @2xl:bg-transparent py-2 text-left font-medium">
              {r.label}{r.note && <span className="block text-xs font-normal text-muted">{r.note}</span>}
            </th>
            {r.figures.map((f, i) => <FigureCell key={i} figure={f} />)}
          </tr>
        ))}
      </tbody>
    </table>
  )
}

/** How the team does in each phase, and against pace and spin or with them. */
export function TeamSplits({ title, columns, rows }: { title: string; columns: string[]; rows: TeamRow[] }) {
  return (
    <Panel>
      <h2 className="font-display text-2xl font-semibold">{title}</h2>
      <div className="@container relative mt-2 overflow-x-auto"><FigureTable caption={title} corner="When" columns={columns} rows={rows} /></div>
    </Panel>
  )
}
