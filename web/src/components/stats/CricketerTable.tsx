import { ArrowDown, ArrowUp, ChevronDown } from 'lucide-react'
import { Fragment, useId, useState } from 'react'
import { cn } from '../../lib/cn'
import { sortRows, type CricketerRow } from '../../lib/splits'
import { Panel } from '../ui/chrome'
import { FigureCell, FigureTable } from './TeamSplits'

const focus = 'cursor-pointer rounded focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-accent'

/** Every cricketer, sorted by any column. Opening one shows them on each pitch. It starts on the first column, highest first. */
export function CricketerTable({ title, lede, columns, pitchColumns, rows }: { title: string; lede: string; columns: string[]; pitchColumns: string[]; rows: CricketerRow[] }) {
  const [sort, setSort] = useState<{ by: number; dir: 'asc' | 'desc' }>({ by: 0, dir: 'desc' })
  const [open, setOpen] = useState<string | null>(null)
  const id = useId()
  if (rows.length === 0) return null
  const Arrow = sort.dir === 'desc' ? ArrowDown : ArrowUp
  return (
    <Panel>
      <h2 className="font-display text-2xl font-semibold">{title}</h2>
      <p className="mt-1 max-w-prose text-sm text-muted sm:text-base">{lede}</p>
      <div className="@container relative mt-2 scroll-pl-36 overflow-x-auto">
        <table className="w-full tabular text-sm">
          <caption className="sr-only">{title}</caption>
          <thead>
            <tr className="align-bottom text-muted">
              <th scope="col" className="sticky left-0 z-10 bg-[var(--card-bg)] @2xl:bg-transparent py-1 text-left font-semibold">Name</th>
              {columns.map((c, i) => {
                const on = sort.by === i
                return (
                  <th key={c} scope="col" aria-sort={on ? (sort.dir === 'desc' ? 'descending' : 'ascending') : undefined} className="p-0 text-right font-semibold">
                    <button
                      type="button"
                      onClick={() => setSort({ by: i, dir: on && sort.dir === 'desc' ? 'asc' : 'desc' })}
                      className={cn(focus, 'inline-flex min-h-11 w-full items-end justify-end gap-0.5 whitespace-nowrap py-1 pl-2 hover:text-fg sm:pl-3', on && 'text-fg')}
                    >
                      {on && <Arrow size={14} className="mb-0.5 shrink-0" aria-hidden />}{c}
                    </button>
                  </th>
                )
              })}
            </tr>
          </thead>
          <tbody>
            {sortRows(rows, (r) => r.figures[sort.by], sort.dir).map((r) => {
              const shown = open === r.id
              const panel = `${id}-${r.id}`
              return (
                <Fragment key={r.id}>
                  <tr className="border-t border-border">
                    <th scope="row" className="sticky left-0 z-10 min-w-32 max-w-36 bg-[var(--card-bg)] @2xl:bg-transparent p-0 text-left font-medium sm:max-w-none">
                      <button type="button" aria-expanded={shown} aria-controls={shown ? panel : undefined} onClick={() => setOpen(shown ? null : r.id)} className={cn(focus, 'flex min-h-11 w-full items-center gap-1 py-1 text-left hover:text-accent')}>
                        <ChevronDown size={14} className={cn('shrink-0 text-muted transition-transform', !shown && '-rotate-90')} aria-hidden />
                        <span className="min-w-0 break-words">{r.name}</span>
                      </button>
                    </th>
                    {r.figures.map((f, i) => <FigureCell key={i} figure={f} strong={i === sort.by} />)}
                  </tr>
                  {shown && (
                    <tr id={panel}>
                      <td colSpan={columns.length + 1} className="p-0">
                        {/* As wide as the box, not the table, so on a phone it doesn't slide away with the columns. */}
                        <div className="sticky left-0 w-[100cqw] border-l-2 border-accent py-1 pl-3">
                          {r.pitches.length > 0
                            ? <div className="relative overflow-x-auto"><FigureTable caption={`${r.name} on each pitch`} corner="Pitch" columns={pitchColumns} rows={r.pitches} /></div>
                            : <p className="py-2 text-muted">No pitch was saved for these matches.</p>}
                          {r.note && <p className="py-2 text-muted">{r.note}</p>}
                        </div>
                      </td>
                    </tr>
                  )}
                </Fragment>
              )
            })}
          </tbody>
        </table>
      </div>
    </Panel>
  )
}
