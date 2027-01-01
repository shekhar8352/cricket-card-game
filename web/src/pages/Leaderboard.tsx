import * as Tabs from '@radix-ui/react-tabs'
import { useOpenAtTop } from '../components/layout/useOpenAtTop'
import { Boards } from '../components/stats/Boards'
import { ArenaBadge } from '../components/trophy/ArenaBadge'
import { useQuery } from '@tanstack/react-query'
import { api } from '../api/client'
import { Button } from '../components/ui/button'
import { Choice, EmptyState, PageHeader, Panel } from '../components/ui/chrome'
import { TabBar } from '../components/ui/TabBar'
import { useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { ChevronRight } from 'lucide-react'
import { joinBoard } from '../lib/season'
import { clearFilters } from '../lib/splits'

/** Division number from a label like "Gold II" (0 for the top arena). */
const divisionOf = (label?: string) => (label?.endsWith(' III') ? 3 : label?.endsWith(' II') ? 2 : label?.endsWith(' I') ? 1 : 0)

const VIEWS = [{ key: 'trophies', label: 'Trophies' }, { key: 'records', label: 'Records' }] as const

/** Players by trophies, or by what they have done in their matches. */
export function LeaderboardPage() {
  const [query, setQuery] = useSearchParams()
  const me = useQuery({ queryKey: ['me'], queryFn: api.me })
  const view = query.get('view') === 'records' ? 'records' : 'trophies'
  useOpenAtTop()

  function open(v: string) {
    const next = clearFilters(query)
    if (v === 'trophies') next.delete('view')
    else next.set('view', v)
    setQuery(next, { preventScrollReset: true })
  }
  return (
    <div>
      <PageHeader title="Leaderboard" />
      <Tabs.Root value={view} onValueChange={open} activationMode="manual">
        <TabBar label="Leaderboard" tabs={VIEWS} />
        <Tabs.Content value={view} className="focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent">
          {view === 'trophies' ? <Trophies />
            : me.data ? <Boards running={me.data.season?.now?.number ?? null} />
            : me.isError ? <EmptyState title="Couldn’t load the records" body={me.error.message} action={<Button onClick={() => me.refetch()}>Retry</Button>} />
            : <p className="text-muted">Loading records…</p>}
        </Tabs.Content>
      </Tabs.Root>
    </div>
  )
}

function Trophies() {
  const me = useQuery({ queryKey: ['me'], queryFn: api.me })
  const [tab, setTab] = useState<'global' | 'arena'>('global')
  const q = useQuery({
    queryKey: ['lb', tab, me.data?.user.arena],
    queryFn: () => api.leaderboard(tab === 'arena' ? me.data?.user.arena : undefined),
    enabled: tab === 'global' || !!me.data,
  })
  const you = (q.data ?? []).find((r) => r.me)
  const season = me.data?.season
  const join = season && joinBoard(season)

  return (
    <div>
      <p className="mb-4 max-w-2xl text-sm leading-relaxed text-muted sm:text-base">{season?.now && `Season ${season.now.number}. `}Trophies decide the order. Arenas group players at a similar level. Tap a player to see their stats and default seven.</p>
      <div className="chip-row mb-4" role="group" aria-label="Leaderboard scope">
        <Choice pressed={tab === 'global'} onClick={() => setTab('global')}>Global</Choice>
        <Choice pressed={tab === 'arena'} onClick={() => setTab('arena')}>My arena{me.data?.user.arena ? ` · ${me.data.user.arena}` : ''}</Choice>
      </div>
      {join && (
        <Panel className="mb-4">
          <p className="font-semibold">You’re not on this leaderboard yet</p>
          <p className="text-muted">{join}</p>
        </Panel>
      )}
      {you && (
        <Panel className="mb-4">
          <p className="text-muted">Your place</p>
          <p className="font-display text-3xl font-semibold">#{you.rank} · {you.trophies} trophies</p>
        </Panel>
      )}
      {q.isPending ? (
        <p className="text-muted">Loading standings…</p>
      ) : (q.data ?? []).length === 0 ? (
        <EmptyState title="No one ranked yet" body={season?.now ? 'Players join once they finish their placement matches.' : 'Play a match and your name will land on this list.'} />
      ) : (
        <div className="overflow-x-auto rounded-xl border border-border bg-card">
          <table className="w-full text-sm sm:text-base">
            <caption className="sr-only">{tab === 'global' ? 'Global' : 'Arena'} leaderboard</caption>
            <thead>
              <tr className="text-left text-muted">
                <th scope="col" className="px-3 sm:px-4 py-3 font-medium w-14">Rank</th>
                <th scope="col" className="px-2 sm:px-4 py-3 font-medium">Player</th>
                <th scope="col" className="hidden sm:table-cell px-4 py-3 font-medium">Arena</th>
                <th scope="col" className="px-3 sm:px-4 py-3 font-medium text-right sm:text-left">Trophies</th>
                <th scope="col" className="hidden md:table-cell px-4 py-3 font-medium">Best</th>
              </tr>
            </thead>
            <tbody>
              {(q.data ?? []).map((r) => (
                <tr key={r.id} className={`border-t border-border ${r.me ? 'bg-accent/10' : ''}`}>
                  <td className="px-3 sm:px-4 py-3 tabular font-semibold">{r.rank}</td>
                  <td className="px-2 sm:px-4 py-3 min-w-0">
                    <Link
                      to={`/players/${r.id}`}
                      className="group inline-flex items-center gap-1 font-semibold break-all hover:text-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent rounded"
                    >
                      {r.username}{r.me ? ' (you)' : ''}
                      <ChevronRight size={15} className="shrink-0 text-muted group-hover:text-accent" aria-hidden />
                    </Link>
                    <span className="sm:hidden mt-0.5 flex items-center gap-1.5 text-xs text-muted"><ArenaBadge arena={r.arena} division={divisionOf(r.division)} size="xs" />{r.division ?? r.arena}</span>
                  </td>
                  <td className="hidden sm:table-cell px-4 py-3">
                    <span className="inline-flex items-center gap-2">
                      <ArenaBadge arena={r.arena} division={divisionOf(r.division)} size="sm" />
                      <span>
                        <span className="block font-semibold leading-tight">{r.division ?? r.arena}</span>
                        <span className="block text-xs text-muted">{r.protected ? 'Protected by buffer' : `${r.arena} arena`}</span>
                      </span>
                    </span>
                  </td>
                  <td className="px-3 sm:px-4 py-3 tabular font-semibold text-right sm:text-left">{r.trophies.toLocaleString()}</td>
                  <td className="hidden md:table-cell px-4 py-3 tabular text-muted">{r.best != null ? r.best.toLocaleString() : '—'}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  )
}
