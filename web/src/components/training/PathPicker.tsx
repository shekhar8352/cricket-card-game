import { useRef, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { api } from '../../api/client'
import { cn } from '../../lib/cn'
import { pathOf, pathsFor, skillNames, skillsAt, type PathDef } from '../../lib/paths'
import { capOf, withCard, type Progression } from '../../lib/training'
import type { PathOption, PlayerCard as Card } from '../../types/engine'
import { RadioRow } from '../match/callParts'
import { Button } from '../ui/button'
import { Panel } from '../ui/chrome'
import { ConfirmSheet } from './ConfirmSheet'

/**
 * A card's training path: which skills its levels raise most. The first pick is
 * free and can be saved with a training session; after that there is one change.
 */
export function PathPanel({ card, prog, options, pick, onPick, training }: {
  card: Card
  prog?: Progression
  /** Ratings per path from the server; undefined until they load. */
  options?: PathOption[]
  pick: string
  onPick: (id: string) => void
  /** A session is set up, so a first path is saved with it. */
  training: boolean
}) {
  const qc = useQueryClient()
  const [wantChange, setChanging] = useState(false)
  const changing = wantChange && !card.pathChanged
  const [ask, setAsk] = useState(false)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const [saved, setSaved] = useState('')
  // Takes focus when the button that had it goes away.
  const title = useRef<HTMLHeadingElement>(null)

  const paths = pathsFor(card.role, prog)
  const now = pathOf(card, prog)
  const picked = paths.find((x) => x.id === pick)
  const choosing = !now || changing

  function choose(id: string) {
    setErr('')
    setSaved('')
    onPick(id === now?.id ? '' : id)
  }
  function stop() {
    setChanging(false)
    onPick('')
  }
  async function save() {
    if (!picked) return
    setBusy(true)
    setErr('')
    try {
      const r = await api.setPath(card.id, picked.id)
      // Shown at once, without waiting for the cards to reload.
      qc.setQueryData<Card[]>(['cards'], (all) => withCard(all, r.card))
      setSaved(now ? 'Path changed.' : 'Path saved.')
      stop()
    } catch (e) {
      setErr((e as Error).message)
    } finally {
      setAsk(false)
      setBusy(false)
      // Also after a refusal: the change may have been used on another device.
      for (const key of ['cards', 'squad']) qc.invalidateQueries({ queryKey: [key] })
    }
  }

  return (
    <Panel className="mb-4 !p-3 sm:!p-4">
      <div className="flex items-center justify-between gap-3">
        <h2 ref={title} id="path-title" tabIndex={-1} className="font-display text-lg font-bold uppercase scroll-mt-24 focus:outline-none">{now ? 'Training path' : 'Choose a training path'}</h2>
        {now && !changing && (card.pathChanged
          ? <p className="text-sm text-muted">Path already changed</p>
          : <Button variant="outline" onClick={() => { setSaved(''); setChanging(true); title.current?.focus() }}>Change path</Button>)}
      </div>

      {now && !changing && (
        <p className="text-sm text-muted"><b className="font-display text-xl text-fg">{now.name}</b><br />{now.blurb} Main skills: {skillNames(now)}.</p>
      )}
      {saved && <p className="text-sm text-success font-semibold mt-1" role="status">{saved}</p>}

      {choosing && (
        <>
          <p className="text-sm text-muted mt-0.5">
            {now
              ? 'You can change this card’s path once. Its level and XP stay.'
              : 'A path decides which skills this card’s levels raise most. You can change it once.'}
          </p>
          <RadioRow label="Training path" className="grid sm:grid-cols-2 gap-2 mt-3">
            <PathTiles paths={paths} options={options} value={pick || now?.id || ''} current={now?.id} onChange={choose} />
          </RadioRow>
          {picked && <Compare card={card} prog={prog} options={options} from={now} to={picked} />}
          {(picked || now) && (
            <div className="flex flex-wrap items-center gap-x-3 gap-y-2 mt-3">
              {!now && training
                ? <p className="text-sm font-semibold">This path is saved when you train.</p>
                : picked && <Button onClick={() => setAsk(true)}>{now ? 'Change path' : 'Save path'}</Button>}
              {now && <Button variant="ghost" onClick={() => { stop(); title.current?.focus() }}>Keep {now.name}</Button>}
            </div>
          )}
        </>
      )}
      {err && <p className="text-sm text-wicket mt-2" role="alert">{err}</p>}

      {ask && picked && (
        <ConfirmSheet title={now ? `Change to ${picked.name}?` : `Save ${picked.name}?`} action={now ? 'Change path' : 'Save path'} busyText="Saving…" busy={busy} fallback="path-title" onConfirm={save} onClose={() => setAsk(false)}>
          <p className="text-sm text-muted mt-1">
            {card.name}’s levels will raise {skillNames(picked)} most.{' '}
            <b className="text-fg">{now ? 'This is your one change for this card.' : 'You can change it once.'}</b>
          </p>
        </ConfirmSheet>
      )}
    </Panel>
  )
}

/** One tile per path. A batter's two matchups share a box, as one choice with two sides. */
function PathTiles({ paths, options, value, current, onChange }: { paths: PathDef[]; options?: PathOption[]; value: string; current?: string; onChange: (id: string) => void }) {
  const matchups = paths.filter((x) => x.role === 'BAT' && (x.id === 'pace' || x.id === 'spin'))
  const tile = (x: PathDef, small?: string) => (
    <PathTile key={x.id} path={x} small={small} option={options?.find((o) => o.id === x.id)} on={value === x.id} tab={value ? value === x.id : x === paths[0]} current={current === x.id} onClick={() => onChange(x.id)} />
  )
  return (
    <>
      {paths.filter((x) => !matchups.includes(x)).map((x) => tile(x))}
      {matchups.length > 0 && (
        <div className="sm:col-span-2 rounded-xl border border-border p-2">
          <p className="px-1 leading-tight"><b className="font-display text-lg">Matchup</b> <span className="text-sm text-muted">Built to face one kind of bowling.</span></p>
          <div className="grid grid-cols-2 gap-2 mt-1.5">{matchups.map((x) => tile(x, x.id === 'pace' ? 'Pace' : 'Spin'))}</div>
        </div>
      )}
    </>
  )
}

function PathTile({ path, small, option, on, tab, current, onClick }: { path: PathDef; small?: string; option?: PathOption; on: boolean; tab: boolean; current: boolean; onClick: () => void }) {
  return (
    <button
      type="button"
      role="radio"
      aria-checked={on}
      tabIndex={tab ? 0 : -1}
      onClick={onClick}
      className={cn(
        'min-h-12 rounded-xl border-2 px-3 py-2 text-left cursor-pointer transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent',
        on ? 'border-cta bg-cta/10' : 'border-border hover:border-muted',
      )}
    >
      <span className="flex flex-wrap items-center gap-x-2">
        <span className="font-display text-lg font-bold leading-tight">{small && <span className="sr-only">Matchup: </span>}{small ?? path.name}</span>
        {current && <span className="rounded bg-black/10 dark:bg-white/15 px-1.5 text-[11px] font-bold">Your path</span>}
      </span>
      {!small && <span className="block text-sm text-muted">{path.blurb}</span>}
      <span className="block text-sm font-semibold">{skillNames(path)}</span>
      <span className="block text-sm text-muted tabular">Rating {option ? <><b className="text-fg">{option.now}</b> now, <b className="text-fg">{option.full}</b> fully trained</> : '…'}</span>
    </button>
  )
}

/** Every trained skill before and after picking a path, now and fully trained. Drops are shown too. */
function Compare({ card, prog, options, from, to }: { card: Card; prog?: Progression; options?: PathOption[]; from?: PathDef; to: PathDef }) {
  const cap = capOf(card, prog)
  // At level 1 nothing has grown yet, and at the limit both columns are the same.
  const cols = [
    { level: card.level, head: `Now, Lv ${card.level}`, rating: 'now' as const },
    { level: cap, head: `Fully trained, Lv ${cap}`, rating: 'full' as const },
  ].filter((_, i) => (i === 0 ? card.level > 1 : card.level < cap))
  const skills = cols.map((c) => ({ before: skillsAt(card, c.level, from?.id, prog), after: skillsAt(card, c.level, to.id, prog) }))
  const before = options?.find((o) => o.id === (from?.id ?? ''))
  const after = options?.find((o) => o.id === to.id)

  return (
    <div className="mt-3 rounded-xl bg-black/[0.03] dark:bg-white/[0.04] px-3 py-2">
      <table className="w-full text-sm tabular">
        <caption className="text-left text-sm text-muted pb-1">
          {`The first number is ${from ? `on ${from.name}` : 'without a path'}, the second on ${to.name}.`}
          {card.level === 1 && ' At level 1 every path is the same. The difference grows with each level.'}
        </caption>
        <thead>
          <tr className="text-muted">
            <th scope="col" className="text-left font-semibold py-1">Skill</th>
            {cols.map((c) => <th key={c.rating} scope="col" className="text-right font-semibold py-1 pl-2">{c.head}</th>)}
          </tr>
        </thead>
        <tbody>
          {before && after && (
            <tr className="border-t border-border font-bold">
              <th scope="row" className="text-left py-1">Rating</th>
              {cols.map((c) => <td key={c.rating} className="text-right py-1 pl-2"><Step from={before[c.rating]} to={after[c.rating]} /></td>)}
            </tr>
          )}
          {skills[0].after.map((s, i) => (
            <tr key={s.key} className="border-t border-border">
              <th scope="row" className={cn('text-left py-1', s.main ? 'font-bold' : 'font-normal text-muted')}>
                {s.name}{s.main && <span className="ml-1.5 whitespace-nowrap rounded bg-cta/20 px-1.5 text-[11px] text-fg">Main</span>}
              </th>
              {skills.map((x, j) => <td key={cols[j].rating} className="text-right py-1 pl-2"><Step from={x.before[i].value} to={x.after[i].value} /></td>)}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

/** A number before and after: green if it rises, red if it drops. */
export function Step({ from, to }: { from: number; to: number }) {
  if (from === to) return <>{to}</>
  return <span className="whitespace-nowrap">{from} → <b className={to > from ? 'text-success' : 'text-wicket'}>{to}</b></span>
}
