import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { Brain } from 'lucide-react'
import type { ComponentProps, ReactNode } from 'react'
import { api, retryUnlessRefused } from '../../api/client'
import { cn } from '../../lib/cn'
import { filterQuery, MIN_BALLS, MIN_MATCHES, type SplitFilters } from '../../lib/splits'
import { cardName, moveName, planName } from '../../lib/tactics'
import { CAPTAIN_COLUMNS, callGrid, CALLERS, captainRows, everyOver, ownShare, PATH_COLUMNS, pathRows, PLAN_COLUMNS, planRows, readBands, USED_COLUMNS, usedRows, type Caller } from '../../lib/tacticStats'
import type { TacticsSplits, Used } from '../../types/engine'
import { RadioRow } from '../match/callParts'
import { Button } from '../ui/button'
import { EmptyState, Panel } from '../ui/chrome'
import { CallGrid } from './CallGrid'
import { Records } from './Records'
import { FigureTable } from './TeamSplits'

/** Only on your own page. total: the matches that fit the filters; counted: those the page has added up, of all; clear: the button that drops the filters, if there are any. */
export function Tactics({ filters, total, counted, caller, onCaller, clear }: { filters: SplitFilters; total: number; counted: number; caller: Caller; onCaller: (c: Caller) => void; clear: ReactNode }) {
  const q = useQuery({
    queryKey: ['tactics', filterQuery(filters)],
    queryFn: () => api.tactics(filters),
    retry: retryUnlessRefused,
    placeholderData: keepPreviousData,
  })
  const model = useQuery({ queryKey: ['engine-model'], queryFn: api.engineModel, staleTime: Infinity })
  if (q.isPending) return <p className="text-muted">Loading tactics…</p>
  // A refresh that fails leaves the figures up.
  if (!q.data) return <EmptyState title="Couldn’t load your tactics" body={q.error?.message ?? ''} action={<Button onClick={() => q.refetch()}>Retry</Button>} />

  const t = q.data
  const counting = t.counted < t.played
  if (t.matches === 0) {
    if (t.counted === 0 && counting) return <EmptyState title="Nothing counted yet" body="Tactics are added a few matches at a time. Come back in a few minutes." action={clear} />
    return counting
      ? <EmptyState title="No over calls here so far" body={`Tactics are counted for ${t.counted} of your ${t.played} matches. Older ones are added a few at a time.`} action={clear} />
      : <EmptyState title="No over calls in these matches" body="They were played before captains made a call for each over." action={clear} />
  }
  return (
    <div className={cn('space-y-4 transition-opacity', q.isPlaceholderData && 'opacity-60')} aria-busy={q.isPlaceholderData}>
      <p className="max-w-prose text-sm text-muted sm:text-base">
        Only you can see this tab. It shows what happened, not why. Grey figures rest on fewer than {MIN_BALLS} balls or {MIN_MATCHES} matches.
        {t.counted < counted && ` Tactics are counted for ${t.counted} of your ${t.played} matches so far. Older ones are added a few at a time.`}
        {!counting && !q.isPlaceholderData && t.matches < total && ` Over calls were saved for ${t.matches} of these ${total} matches; the oldest have none.`}
      </p>
      <Calls tactics={t} caller={caller} onCaller={onCaller} />
      <Panel>
        <h2 className="flex items-center gap-2 font-display text-2xl font-semibold"><Brain size={20} className="text-success" aria-hidden /> Good reads</h2>
        <p className="mt-1 max-w-prose text-sm text-muted sm:text-base">How matches went by the number of overs in which your side read theirs, whoever made the call.</p>
        <div className="mt-3 max-w-xl"><Records title="Good reads in a match" rows={readBands(t.reads)} tied={Object.values(t.reads).some((r) => r.tied > 0)} /></div>
      </Panel>
      <Played title="Tactic cards" corner="Card" tactics={t} used={t.cards} name={(code) => cardName(model.data, code)} lede="The overs each card was played in, next to every over there." />
      <Played title="Masterstrokes" corner="Masterstroke" tactics={t} used={t.strokes} name={(code) => moveName(model.data, code)} lede="The overs each one was played in, next to every over there." />
      <div className="grid items-start gap-4 xl:grid-cols-2">
        {t.captains.length > 0 && (
          <Panel>
            <h2 className="font-display text-2xl font-semibold">Captains</h2>
            <p className="mt-1 max-w-prose text-sm text-muted sm:text-base">Who led your side, and their own match ratings.</p>
            <Table caption="Captains" corner="Captain" columns={CAPTAIN_COLUMNS} rows={captainRows(t.captains)} />
          </Panel>
        )}
        <div className="min-w-0 space-y-4">
          <Panel>
            <h2 className="font-display text-2xl font-semibold">Training paths</h2>
            {t.paths.length > 0 ? (
              <>
                <p className="mt-1 max-w-prose text-sm text-muted sm:text-base">Matches with a card on each path in your seven, and those cards’ match ratings.</p>
                <Table caption="Training paths" corner="Path" columns={PATH_COLUMNS} rows={pathRows(t.paths)} />
              </>
            ) : <p className="mt-1 text-base">Put a card on a training path and play a ranked match to see it here.</p>}
          </Panel>
          {t.plans.length > 0 && (
            <Panel>
              <h2 className="font-display text-2xl font-semibold">Game plans</h2>
              <p className="mt-1 max-w-prose text-sm text-muted sm:text-base">Innings you picked a plan for. Those left to your captain aren’t counted.</p>
              <Table caption="Game plans" corner="Plan" columns={PLAN_COLUMNS} rows={planRows(t.plans, (code) => planName(model.data, code))} />
            </Panel>
          )}
        </div>
      </div>
    </div>
  )
}

const Table = (props: ComponentProps<typeof FigureTable>) => <div className="@container relative mt-2 overflow-x-auto"><FigureTable {...props} /></div>

/** Tactic cards or masterstrokes, batting and bowling. Nothing when none was played. */
function Played({ title, lede, corner, tactics, used, name }: { title: string; lede: string; corner: string; tactics: TacticsSplits; used: Used[]; name: (code: string) => string }) {
  const sides = [{ head: 'When you bat', bat: true }, { head: 'When you bowl', bat: false }]
    .map(({ head, bat }) => ({ head, rows: usedRows(used, bat, everyOver(tactics, bat), name) }))
    .filter((s) => s.rows.length > 0)
  if (sides.length === 0) return null
  return (
    <Panel>
      <h2 className="font-display text-2xl font-semibold">{title}</h2>
      <p className="mt-1 max-w-prose text-sm text-muted sm:text-base">{lede} “You chose” counts the overs you called yourself.</p>
      <div className="mt-3 grid gap-x-8 gap-y-6 xl:grid-cols-2">
        {sides.map((s) => (
          <div key={s.head} className="min-w-0">
            <h3 className="font-display text-xl font-semibold">{s.head}</h3>
            <Table caption={`${title}: ${s.head.toLowerCase()}`} corner={corner} columns={USED_COLUMNS} rows={s.rows} />
          </div>
        ))}
      </div>
    </Panel>
  )
}

function Calls({ tactics: t, caller, onCaller }: { tactics: TacticsSplits; caller: Caller; onCaller: (c: Caller) => void }) {
  const { own, overs } = ownShare([...t.batting, ...t.bowling])
  const none = caller === 'you' ? own === 0 : caller === 'captain' && own === overs
  return (
    <Panel>
      <h2 className="font-display text-2xl font-semibold">Calls</h2>
      <p className="mt-1 max-w-prose text-sm text-muted sm:text-base">
        Runs an over each time your call met theirs. <Brain size={14} className="inline align-[-2px] text-success" aria-hidden /> marks a good read: the best reply to their call.
      </p>
      <div className="mt-3 flex flex-wrap items-center gap-x-4 gap-y-2">
        <RadioRow label="Whose calls" className="flex w-full gap-1 rounded-xl bg-black/5 p-1 dark:bg-white/5 sm:w-fit">
          {CALLERS.map((c) => (
            <button
              key={c.key} type="button" role="radio" aria-checked={caller === c.key} tabIndex={caller === c.key ? 0 : -1} onClick={() => onCaller(c.key)}
              className={cn(
                'min-h-11 flex-1 cursor-pointer whitespace-nowrap rounded-lg px-2 text-sm font-semibold focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent sm:px-4 sm:text-base',
                caller === c.key ? 'bg-[var(--card-bg)] text-fg shadow dark:bg-white/15' : 'text-muted hover:text-fg',
              )}
            >
              {c.label}
            </button>
          ))}
        </RadioRow>
        <p className="text-sm text-muted">You called <b className="tabular text-fg">{own.toLocaleString()}</b> of {overs.toLocaleString()} overs.</p>
      </div>
      <div className="mt-4" aria-live="polite">
        {none ? (
          <p className="py-4 text-base">{caller === 'you' ? 'You haven’t made a call in these matches. Your captain made them all.' : 'Your captain hasn’t made a call in these matches. You made them all.'}</p>
        ) : (
          <div className="grid gap-x-8 gap-y-6 lg:grid-cols-2">
            <CallGrid title="When you bat" note="Runs you scored an over" theirs="Their field" rows={callGrid(t.batting, true, caller)} />
            <CallGrid title="When you bowl" note="Runs you gave away an over" theirs="Their batting" rows={callGrid(t.bowling, false, caller)} />
          </div>
        )}
      </div>
    </Panel>
  )
}
