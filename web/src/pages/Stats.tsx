import * as Tabs from '@radix-ui/react-tabs'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { ArrowLeft } from 'lucide-react'
import { useEffect, useRef } from 'react'
import { Link, useNavigate, useNavigationType, useParams, useSearchParams } from 'react-router-dom'
import { api, retryUnlessRefused } from '../api/client'
import { CricketerTable } from '../components/stats/CricketerTable'
import { Filters } from '../components/stats/Filters'
import { Overview } from '../components/stats/Overview'
import { Tactics } from '../components/stats/Tactics'
import { TeamSplits } from '../components/stats/TeamSplits'
import { Button } from '../components/ui/button'
import { EmptyState } from '../components/ui/chrome'
import { cn } from '../lib/cn'
import { BATTING_COLUMNS, battingRows, BOWLING_COLUMNS, bowlingRows, clearFilters, filterQuery, MIN_BALLS, PITCH_COLUMNS, readFilters, readTab, tabsFor, TEAM_COLUMNS, teamRows, winRate, type SplitFilters } from '../lib/splits'
import { readCaller } from '../lib/tacticStats'
import type { SplitRecord, Splits } from '../types/engine'

/** "98 matches: 61 won, 36 lost and 1 tied (62% won)" */
function summary(t: SplitRecord) {
  const parts = [`${t.won} won`, `${t.lost} lost`, ...(t.tied ? [`${t.tied} tied`] : [])]
  return `${t.matches} ${t.matches === 1 ? 'match' : 'matches'}: ${parts.slice(0, -1).join(', ')} and ${parts.at(-1)} (${winRate(t).text} won)`
}

/** Every ranked match added up: yours at /stats, another player's at /players/:id/stats. */
export function StatsPage() {
  const { id } = useParams()
  const nav = useNavigate()
  const [query, setQuery] = useSearchParams()
  const opened = useNavigationType()
  const status = useRef<HTMLParagraphElement>(null)
  const filters = readFilters(query)
  const filtered = Object.keys(filters).length > 0
  const me = useQuery({ queryKey: ['me'], queryFn: api.me })
  const own = !id || id === me.data?.user.id
  const tab = readTab(query, own)
  const q = useQuery({
    queryKey: ['splits', id ?? 'me', filterQuery(filters)],
    queryFn: () => api.splits(id ?? null, filters),
    retry: retryUnlessRefused,
    // The old figures stay while a filter loads, but never another player's.
    placeholderData: (old, last) => (last?.queryKey[1] === (id ?? 'me') ? keepPreviousData(old) : undefined),
  })

  // A link halfway down another page opens this one at its top. Back returns to where you were.
  useEffect(() => {
    if (opened === 'PUSH') window.scrollTo({ top: 0 })
    // oxlint-disable-next-line react-hooks/exhaustive-deps -- a filter is a new address too, and must not scroll
  }, [id])

  function change(name: keyof SplitFilters | 'tab' | 'calls', value: string) {
    const next = new URLSearchParams(query)
    if (value) next.set(name, value)
    else next.delete(name)
    setQuery(next, { preventScrollReset: true })
  }
  function clearAll() {
    setQuery(clearFilters(query), { preventScrollReset: true })
    status.current?.focus() // the button is about to go
  }
  const clear = <Button variant="outline" onClick={clearAll}>Clear filters</Button>

  if (q.isPending) return <p className="text-muted">Loading stats…</p>
  // A refresh that fails leaves the figures up.
  if (!q.data) {
    return (
      <EmptyState
        title="Couldn’t load these stats"
        body={q.error?.message ?? ''}
        action={<div className="flex flex-wrap justify-center gap-2"><Button onClick={() => q.refetch()}>Retry</Button>{filtered && clear}</div>}
      />
    )
  }

  const s = q.data
  const whose = own ? 'your' : 'their'
  return (
    <div>
      {id && (
        <Link to={`/players/${id}`} className="mb-3 inline-flex min-h-11 items-center gap-1.5 text-sm text-muted hover:text-fg">
          <ArrowLeft size={15} aria-hidden /> Profile
        </Link>
      )}
      <h1 className="font-display text-3xl font-bold uppercase tracking-tight [overflow-wrap:anywhere] sm:text-5xl">{own ? 'Stats' : `${s.username}: stats`}</h1>
      <p className="mt-1 text-sm text-muted sm:text-base">Ranked matches only. Friendlies, tournaments and Super Over balls aren’t counted.</p>

      {s.played === 0 ? (
        <div className="mt-4">
          <EmptyState
            title="No ranked matches yet"
            body={own ? 'Finish a ranked match and this page shows how you score, where you win and what your cricketers are good at.' : 'Their stats show up here after their first ranked match.'}
            action={own && <Button onClick={() => nav('/play')}>Play a match</Button>}
          />
        </div>
      ) : (
        <>
          <div className="mt-4"><Filters value={filters} seasons={s.seasons} onChange={change} /></div>
          <div className={cn('mt-4 transition-opacity', q.isPlaceholderData && 'opacity-60')} aria-busy={q.isPlaceholderData}>
            <p ref={status} tabIndex={-1} role="status" className="mb-4 text-base outline-none sm:text-lg">
              {(s.total.matches > 0 || filtered) && <b className="tabular">{s.total.matches > 0 ? summary(s.total) : '0 matches'}</b>}
              {s.counted < s.played && <span className="block text-sm text-muted">{s.counted} of {whose} {s.played} matches are counted so far. Older ones are added a few at a time.</span>}
            </p>
            {s.total.matches > 0 ? (
              <Tabs.Root value={tab} onValueChange={(t) => change('tab', t === 'overview' ? '' : t)} activationMode="manual">
                <Tabs.List aria-label="Stats" className="mb-4 flex gap-1 rounded-xl bg-black/5 p-1 dark:bg-white/5 sm:w-fit">
                  {tabsFor(own).map((t) => (
                    <Tabs.Trigger
                      key={t.key} value={t.key}
                      className="min-h-11 flex-1 cursor-pointer rounded-lg px-1 text-sm font-semibold text-muted min-[375px]:text-base focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent data-[state=active]:bg-[var(--card-bg)] data-[state=active]:text-fg data-[state=active]:shadow dark:data-[state=active]:bg-white/15 sm:px-6"
                    >
                      {t.label}
                    </Tabs.Trigger>
                  ))}
                </Tabs.List>
                <Tabs.Content value={tab} className="space-y-4 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent">
                  {tab === 'overview' ? <Overview splits={s} name={own ? 'You' : s.username} />
                    : tab === 'tactics' ? <Tactics filters={filters} total={s.total.matches} counted={s.counted} caller={readCaller(query)} onCaller={(c) => change('calls', c === 'all' ? '' : c)} clear={filtered && clear} />
                    : <Discipline key={tab} splits={s} kind={tab} own={own} />}
                </Tabs.Content>
              </Tabs.Root>
            ) : filtered ? (
              <EmptyState title="No matches like that" body="No ranked match fits these filters." action={clear} />
            ) : (
              <EmptyState title="Nothing counted yet" body="Older matches are added a few at a time. Come back in a few minutes." />
            )}
          </div>
        </>
      )}
    </div>
  )
}

/** The Batting or the Bowling tab: the team, then its cricketers. */
function Discipline({ splits: s, kind, own }: { splits: Splits; kind: 'batting' | 'bowling'; own: boolean }) {
  const batting = kind === 'batting'
  const [team, crew] = own ? ['Your team', 'Your cricketers'] : ['Team', 'Cricketers']
  return (
    <>
      <p className="max-w-prose text-sm text-muted sm:text-base">Grey figures rest on fewer than {MIN_BALLS} balls. Dots and boundaries are shares of the balls.</p>
      <TeamSplits
        title={team} columns={TEAM_COLUMNS}
        rows={batting ? teamRows(s.batting, 'Against pace', 'Against spin') : teamRows(s.bowling, own ? 'Your pace' : 'Pace', own ? 'Your spin' : 'Spin')}
      />
      <CricketerTable
        title={crew}
        lede={`Choose a heading to sort by it, or a name to see that cricketer on each pitch.${batting ? ' “v pace” and “v spin” are strike rates.' : ''}`}
        columns={batting ? BATTING_COLUMNS : BOWLING_COLUMNS} pitchColumns={PITCH_COLUMNS[kind]}
        rows={batting ? battingRows(s.cricketers) : bowlingRows(s.cricketers)}
      />
    </>
  )
}
