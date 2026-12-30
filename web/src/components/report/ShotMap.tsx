import { useId, useState } from 'react'
import { FIELD_ZONES, RESULT_COLORS } from '../../lib/ballScene'
import { LABEL } from '../../lib/caption'
import { BAT, CENTRE, DEEP, ROPE, mirrorX } from '../../lib/fieldShape'
import { shotAreas, shotText, type ShotMark } from '../../lib/matchReport'
import { Panel, controlClass } from '../ui/chrome'
import { DataTable } from './ChartFrame'

const KINDS = [
  { kind: 'runs', label: '1 to 3 runs', color: RESULT_COLORS.plain },
  { kind: 'four', label: 'Four', color: RESULT_COLORS.four },
  { kind: 'six', label: 'Six', color: RESULT_COLORS.six },
  { kind: 'wicket', label: 'Caught', color: RESULT_COLORS.wicket },
] as const
const COLOR = Object.fromEntries(KINDS.map((k) => [k.kind, k.color])) as Record<ShotMark['kind'], string>

const CLOSE: Record<string, string> = { keeper: 'Behind the stumps', pitch: 'On the pitch', bowler: 'Back to the bowler' }
const areaName = (zone: string) => CLOSE[zone] ?? (LABEL[zone] ?? zone).replace(/^./, (c) => c.toUpperCase())

/** The end of a shot: a dot, or a W where it was caught. Several catches in one place are counted, as in "2W". */
function End({ m, caught }: { m: ShotMark; caught: number }) {
  if (m.kind !== 'wicket') return <circle cx={m.x} cy={m.y} r={m.kind === 'runs' ? 1.8 : 2.8} fill={COLOR[m.kind]} />
  return (
    <>
      <circle cx={m.x} cy={m.y} r="5.5" fill={COLOR.wicket} stroke="#0a4527" strokeWidth="1" />
      <text x={m.x} y={m.y + 2.4} textAnchor="middle" fontSize={caught > 1 ? 5.5 : 7} fontWeight="700" fill="#2a0606">{caught > 1 ? caught : ''}W</text>
    </>
  )
}

/** Where the runs came from, seen from above. The ground is dark green in both themes, as in a live match. */
export function ShotMap({ marks: all, batters, name, leftHanded }: {
  marks: ShotMark[]
  batters: string[]
  name: (id: string) => string
  leftHanded: (id: string) => boolean
}) {
  const menu = useId()
  const [batter, setBatter] = useState('')
  const [at, setAt] = useState<ShotMark>()
  // Wickets last, so they are on top.
  const marks = all.filter((m) => !batter || m.batterId === batter).sort((a, b) => KINDS.findIndex((k) => k.kind === a.kind) - KINDS.findIndex((k) => k.kind === b.kind))
  // The names of the areas swap sides for a left-hander, so they are only written when everyone shown bats the same way.
  const hands = new Set((batter ? [batter] : marks.map((m) => m.batterId)).map(leftHanded))
  const caught = marks.filter((m) => m.kind === 'wicket')
  // Catches behind all end in one place, so pointing there names everyone.
  const same = (m: ShotMark, o: ShotMark) => m.kind === o.kind && m.x === o.x && m.y === o.y
  const pointed = at && marks.filter((m) => same(m, at))
  const scoring = marks.length - caught.length
  const summary = `${scoring} scoring shot${scoring === 1 ? '' : 's'}, ${caught.length} caught`

  return (
    <Panel className="lg:col-span-2">
      <h2 className="font-display text-2xl font-semibold">Shots</h2>
      <p className="mt-1 text-sm text-muted sm:text-base">Directions are as recorded. Lengths show the result, not the distance.</p>
      <div className="mt-3 grid gap-4 lg:grid-cols-2">
        <div className="min-w-0 rounded-xl bg-[#0a4527] p-3 text-white">
          <svg viewBox="-8 -8 216 216" className="mx-auto w-full max-w-md" role="img" aria-label={`The ground from above: ${summary}`}>
            <circle cx={CENTRE} cy={CENTRE} r={ROPE} fill="#0f6a3c" stroke="rgba(255,255,255,0.75)" strokeWidth="1.5" />
            <circle cx={CENTRE} cy={CENTRE} r="52" fill="none" stroke="rgba(255,255,255,0.35)" strokeWidth="1" strokeDasharray="3 4" />
            <rect x="93" y="70" width="14" height="44" rx="2" fill="#c8a978" />
            {hands.size === 1 && FIELD_ZONES.map((z) => (
              <text key={z} x={mirrorX(DEEP[z].x, hands.has(true))} y={DEEP[z].y + 10} textAnchor="middle" fontSize="8.5" fill="rgba(255,255,255,0.85)">{LABEL[z]}</text>
            ))}
            {marks.map((m, i) => (
              <g key={i} onPointerEnter={() => setAt(m)} onClick={() => setAt(m)}>
                <line x1={BAT.x} y1={BAT.y} x2={m.x} y2={m.y} stroke={COLOR[m.kind]} strokeWidth={m === at ? 3 : 1.5} strokeLinecap="round" />
                <End m={m} caught={caught.filter((c) => same(c, m)).length} />
                {/* Easier to point at than the line. */}
                <line x1={BAT.x} y1={BAT.y} x2={m.x} y2={m.y} stroke="transparent" strokeWidth="8" />
              </g>
            ))}
          </svg>
          <ul className="mt-2 flex flex-wrap justify-center gap-x-4 gap-y-1 text-sm">
            {KINDS.map((k) => (
              <li key={k.kind} className="flex items-center gap-1.5">
                {k.kind === 'wicket' ? <span className="grid h-4 w-4 place-items-center rounded-full text-[10px] font-bold text-[#2a0606]" style={{ background: k.color }} aria-hidden>W</span> : <span className="w-5 border-t-2" style={{ borderColor: k.color }} aria-hidden />}
                {k.label}
              </li>
            ))}
          </ul>
        </div>
        <div className="min-w-0">
          <label htmlFor={menu} className="block text-sm text-muted">Batter</label>
          <select id={menu} value={batter} onChange={(e) => { setBatter(e.target.value); setAt(undefined) }} className={`${controlClass} mt-1 w-full cursor-pointer`}>
            <option value="">All batters</option>
            {batters.map((id) => <option key={id} value={id}>{name(id)}</option>)}
          </select>
          <p className="mt-3 font-semibold">{summary}</p>
          <p className="min-h-6 text-muted">{at && pointed?.length ? `${shotText(at)}: ${[...new Set(pointed.map((m) => name(m.batterId)))].join(', ')}` : marks.length > 0 && 'Tap or point at a shot to see whose it was.'}</p>
          {marks.length > 0 && <div className="mt-3"><DataTable title="Shots by area" table={{ head: ['Area', 'Shots', 'Runs', '4s', '6s', 'Caught'], rows: shotAreas(marks).map((a) => [areaName(a.zone), a.shots, a.runs, a.fours, a.sixes, a.caught]) }} /></div>}
        </div>
      </div>
    </Panel>
  )
}
