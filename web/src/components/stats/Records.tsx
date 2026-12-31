import { cn } from '../../lib/cn'
import { winRate } from '../../lib/splits'
import type { Results } from '../../types/engine'

export interface RecordRow {
  label: string
  record?: Results
}

/** Matches won and lost, with the win rate as a bar. Rows without a match are left out. */
export function Records({ title, rows, tied }: { title: string; rows: RecordRow[]; tied: boolean }) {
  const shown = rows.flatMap((r) => (r.record ? [{ label: r.label, record: r.record }] : []))
  if (shown.length === 0) return null
  const head = [title, 'Won', 'Lost', ...(tied ? ['Tied'] : []), 'Win rate']
  return (
    <table className="w-full self-start tabular text-sm">
      <caption className="sr-only">Won and lost: {title.toLowerCase()}</caption>
      <thead>
        <tr className="text-muted">{head.map((h, i) => <th key={h} scope="col" className={cn('py-1 font-semibold', i ? 'whitespace-nowrap pl-3 text-right' : 'text-left text-fg')}>{h}</th>)}</tr>
      </thead>
      <tbody>
        {shown.map(({ label, record: r }) => {
          const rate = winRate(r)
          return (
            <tr key={label} className="border-t border-border">
              <th scope="row" className="w-full py-1.5 text-left font-medium">
                {label}
                <span className="mt-1 block h-1.5 overflow-hidden rounded-full meter-track" aria-hidden>
                  <span className={cn('block h-full rounded-full', rate.thin ? 'bg-muted/60' : 'bg-[var(--chart-you)]')} style={{ width: `${rate.value ?? 0}%` }} />
                </span>
              </th>
              {[r.won, r.lost, ...(tied ? [r.tied] : [])].map((n, i) => <td key={i} className="py-1.5 pl-3 text-right align-top">{n}</td>)}
              <td className={cn('py-1.5 pl-3 text-right align-top', rate.thin ? 'text-muted' : 'font-bold')}>{rate.text}</td>
            </tr>
          )
        })}
      </tbody>
    </table>
  )
}
