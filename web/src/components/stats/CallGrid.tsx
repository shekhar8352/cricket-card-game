import { Brain } from 'lucide-react'
import { cn } from '../../lib/cn'
import type { GridRow } from '../../lib/tacticStats'

const count = (n: number, one: string, many = one) => `${n.toLocaleString()} ${n === 1 ? one : many}`

/** Your three calls down, their three across, and the runs an over where they met. */
export function CallGrid({ title, note, theirs, rows }: { title: string; note: string; theirs: string; rows: GridRow[] }) {
  return (
    <div className="min-w-0">
      <h3 className="font-display text-xl font-semibold">{title}</h3>
      <p className="text-sm text-muted">{note}</p>
      <table className="-mx-1 mt-2 w-[calc(100%+0.5rem)] table-fixed border-separate border-spacing-1 tabular text-sm">
        <caption className="sr-only">{title}. {note}</caption>
        <thead className="text-muted">
          <tr>
            <td className="w-[4.25rem] sm:w-28" />
            <th scope="colgroup" colSpan={3} className="text-center font-normal">{theirs}</th>
          </tr>
          <tr className="align-bottom">
            <th scope="col" className="text-left font-normal">You</th>
            {rows[0].cells.map((c) => <th key={c.theirs} scope="col" className="px-0.5 pb-1 text-center font-semibold leading-tight text-fg">{c.label}</th>)}
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => (
            <tr key={r.mine}>
              <th scope="row" className="pr-1 text-left font-semibold leading-tight">{r.label}</th>
              {r.cells.map((c) => (
                <td key={c.theirs} className={cn('h-20 rounded-lg px-0.5 py-1.5 text-center', c.read ? 'bg-success/12 ring-1 ring-inset ring-success/40' : 'bg-black/[0.04] dark:bg-white/5')}>
                  <span className="flex items-center justify-center gap-1">
                    {c.read && <Brain size={14} className="shrink-0 text-success" aria-hidden />}
                    <span className={cn('text-lg leading-tight', c.runs.thin ? 'text-muted' : 'font-bold')}>{c.runs.text}</span>
                  </span>
                  {c.read && <span className="sr-only">, a good read</span>}
                  {c.overs > 0 && (
                    <span className="block text-xs leading-snug text-muted">
                      <span className="sr-only">, </span>{count(c.balls, 'ball', 'balls')}<span className="sr-only">, </span>
                      <span className="block">{count(c.wickets, 'out')}</span>
                    </span>
                  )}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
