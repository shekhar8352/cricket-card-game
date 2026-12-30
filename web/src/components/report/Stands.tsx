import type { Stand } from '../../lib/matchReport'
import { Panel } from '../ui/chrome'

const NTH = ['1st', '2nd', '3rd', '4th', '5th', '6th']

/** Every partnership, with a bar as long as its runs. All its numbers are written out, so it needs no table. */
export function Stands({ stands, color, name }: { stands: Stand[]; color: string; name: (id: string) => string }) {
  const most = Math.max(1, ...stands.map((s) => s.runs))
  return (
    <Panel>
      <h2 className="font-display text-2xl font-semibold">Partnerships</h2>
      <p className="mt-1 text-sm text-muted sm:text-base">Runs for each wicket, with balls in brackets.</p>
      <ol className="mt-3 space-y-3">
        {stands.map((s) => (
          <li key={s.wicket}>
            <p className="flex items-baseline justify-between gap-3">
              <span className="font-medium">{NTH[s.wicket - 1]} wicket{s.unbroken && ', not out'}</span>
              <span className="tabular"><b>{s.runs}</b> ({s.balls})</span>
            </p>
            <div className="my-1 h-3 border-l border-border" aria-hidden><div className="h-full rounded-r-[4px]" style={{ width: `${(100 * s.runs) / most}%`, background: color }} /></div>
            <p className="tabular text-sm text-muted">{[...s.pair.map((p) => `${name(p.id)} ${p.runs} (${p.balls})`), s.extras && `${s.extras} extra${s.extras === 1 ? '' : 's'}`].filter(Boolean).join(', ')}</p>
          </li>
        ))}
      </ol>
    </Panel>
  )
}
