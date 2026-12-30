import type { ReactNode } from 'react'
import { Panel } from '../ui/chrome'

/** A side in the charts: its name, a short one for the end of a line, and the colour it keeps in all of them. */
export interface ReportSide {
  name: string
  short: 'You' | 'Them'
  color: string
}

export interface LegendKey {
  label: string
  color: string
  mark: 'line' | 'dashed' | 'bar' | 'dot'
}

export function Key({ color, mark }: Omit<LegendKey, 'label'>) {
  if (mark === 'bar') return <span className="h-3 w-3 shrink-0 rounded-[3px]" style={{ background: color }} aria-hidden />
  if (mark === 'dot') return <span className="h-2.5 w-2.5 shrink-0 rounded-full" style={{ background: color }} aria-hidden />
  return <span className="w-5 shrink-0 border-t-2" style={{ borderColor: color, borderStyle: mark === 'dashed' ? 'dashed' : 'solid' }} aria-hidden />
}

/** What a tooltip says: the values first, each beside its key. */
export function ChartTip({ title, rows }: { title: string; rows: { value: ReactNode; label?: string; color?: string }[] }) {
  return (
    <div className="rounded-lg border border-border bg-[var(--card-bg)] px-3 py-2 text-sm shadow-lg">
      <p className="text-xs text-muted">{title}</p>
      {rows.map((r, i) => (
        <p key={i} className="flex items-center gap-2">
          {r.color && <Key color={r.color} mark="line" />}
          <b className="tabular">{r.value}</b>
          {r.label && <span className="max-w-40 truncate text-muted">{r.label}</span>}
        </p>
      ))}
    </div>
  )
}

export interface TableData {
  head: string[]
  rows: (string | number)[][]
}

export function DataTable({ title, table }: { title: string; table: TableData }) {
  return (
    <div className="overflow-x-auto text-sm">
      <table className="w-full tabular">
        <caption className="sr-only">{title}</caption>
        <thead><tr className="text-muted">{table.head.map((h, i) => <th key={i} scope="col" className={i ? 'py-1 pl-3 text-right font-semibold' : 'py-1 text-left font-semibold'}>{h}</th>)}</tr></thead>
        <tbody>
          {table.rows.map((row, r) => (
            <tr key={r} className="border-t border-border">
              {row.map((cell, i) => (i ? <td key={i} className="py-1 pl-3 text-right">{cell}</td> : <th key={i} scope="row" className="py-1 text-left font-medium">{cell}</th>))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

/** A chart of the report: heading, what it says in a line, its key, the chart, and the same numbers as a table. */
export function ChartFrame({ title, lede, legend, table, className, children }: {
  title: string
  lede?: ReactNode
  legend?: LegendKey[]
  table: TableData
  className?: string
  children: ReactNode
}) {
  return (
    <Panel className={className}>
      <h2 className="font-display text-2xl font-semibold">{title}</h2>
      {lede && <p className="mt-1 max-w-prose break-words text-sm sm:text-base">{lede}</p>}
      {legend && (
        <ul className="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-sm text-muted">
          {legend.map((k) => (
            <li key={k.label} className="flex min-w-0 items-center gap-1.5"><Key color={k.color} mark={k.mark} /><span className="truncate">{k.label}</span></li>
          ))}
        </ul>
      )}
      <div className="mt-3 h-56">{children}</div>
      <details className="mt-2 text-sm">
        <summary className="inline-flex min-h-11 cursor-pointer items-center text-muted underline underline-offset-2">Show as a table</summary>
        <DataTable title={title} table={table} />
      </details>
    </Panel>
  )
}
