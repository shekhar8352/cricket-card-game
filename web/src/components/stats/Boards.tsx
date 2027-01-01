import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useRef } from 'react'
import { Link, useLocation, useSearchParams } from 'react-router-dom'
import { api, retryUnlessRefused } from '../../api/client'
import { cn } from '../../lib/cn'
import { askRecords, BOARD_GROUPS, boardView, countingNote, hasPlaces, readRecordFilters, type BoardRow, type BoardView, type RecordFilters } from '../../lib/records'
import { clearFilters, filterQuery } from '../../lib/splits'
import { Button } from '../ui/button'
import { EmptyState, Panel } from '../ui/chrome'
import { Filter, VsFilter } from './Filters'

/** All players compared over their ranked matches, on nine boards. `running` is the season on now, if any. */
export function Boards({ running }: { running: number | null }) {
  const [query, setQuery] = useSearchParams()
  const status = useRef<HTMLParagraphElement>(null)
  const filters = readRecordFilters(query)
  const asked = askRecords(filters, running)
  const q = useQuery({
    queryKey: ['records', filterQuery(asked)],
    queryFn: () => api.records(asked),
    retry: retryUnlessRefused,
    placeholderData: keepPreviousData,
  })

  function change(name: keyof RecordFilters, value: string) {
    const next = new URLSearchParams(query)
    if (value) next.set(name, value)
    else next.delete(name)
    setQuery(next, { preventScrollReset: true })
  }
  /** For a button that goes once it has been pressed. */
  function leave(next: () => void) {
    next()
    status.current?.focus()
  }
  const clear = <Button variant="outline" onClick={() => leave(() => setQuery(clearFilters(query), { preventScrollReset: true }))}>Clear filters</Button>

  if (q.isPending) return <p className="text-muted">Loading records…</p>
  // A refresh that fails leaves the figures up.
  if (!q.data) {
    return (
      <EmptyState
        title="Couldn’t load the records"
        body={q.error?.message ?? ''}
        action={<div className="flex flex-wrap justify-center gap-2"><Button onClick={() => q.refetch()}>Retry</Button>{(filters.season || filters.vs) && clear}</div>}
      />
    )
  }

  const r = q.data
  const counting = countingNote(r)
  const views = new Map(r.boards.map((b) => [b.key, boardView(b, r.needed, r.filling)]))
  return (
    <div>
      <div role="group" aria-label="Matches to count" className="grid grid-cols-2 gap-3 lg:max-w-xl">
        {r.seasons.length > 0 && (
          <Filter label="Season" value={filters.season === String(running) ? '' : filters.season} onChange={(v) => change('season', v)}>
            {running && <option value="">Season {running}</option>}
            <option value={running ? 'all' : ''}>All time</option>
            {r.seasons.filter((n) => n !== running).map((n) => <option key={n} value={n}>Season {n}</option>)}
            <option value="before">Before Season 1</option>
          </Filter>
        )}
        <VsFilter value={filters.vs} onChange={(v) => change('vs', v)} />
      </div>
      <p ref={status} tabIndex={-1} role="status" className="mt-4 max-w-prose text-sm text-muted outline-none sm:text-base">
        Ranked matches only. Each player appears once on a board. New matches show up within a minute.
        {counting && <span className="block">{counting}</span>}
      </p>
      <div className={cn('mt-4 transition-opacity', q.isPlaceholderData && 'opacity-60')} aria-busy={q.isPlaceholderData}>
        {hasPlaces(r.boards) ? (
          <div className="space-y-8">
            {BOARD_GROUPS.map((g) => (
              <section key={g.title}>
                <h2 className="font-display text-2xl font-semibold sm:text-3xl">{g.title}</h2>
                <p className="text-sm text-muted sm:text-base">{g.lede(r.needed)}</p>
                <div className={cn('mt-3 grid gap-4 md:grid-cols-2', g.boards.length === 3 && 'lg:grid-cols-3')}>
                  {g.boards.map((key) => {
                    const view = views.get(key)
                    return view && <BoardPanel key={key} view={view} />
                  })}
                </div>
              </section>
            ))}
          </div>
        ) : counting ? (
          <EmptyState title="Nothing counted yet" body="Older matches are added a few at a time. Come back in a few minutes." />
        ) : filters.vs || filters.season ? (
          <EmptyState title="No matches like that" body="No ranked match fits these filters." action={clear} />
        ) : running ? (
          <EmptyState
            title="Nothing yet this season" body="Finish a ranked match and your name goes up here."
            action={<Button variant="outline" onClick={() => leave(() => change('season', 'all'))}>Show all time</Button>}
          />
        ) : (
          <EmptyState title="No ranked matches yet" body="Finish one and your name goes up here." />
        )}
      </div>
    </div>
  )
}

function BoardPanel({ view: { title, order, rows, you, note } }: { view: BoardView }) {
  return (
    <Panel className="flex flex-col">
      <h3 className="flex flex-wrap items-baseline justify-between gap-x-3 font-display text-xl font-semibold">
        {title}
        {order && <span className="font-sans text-sm font-normal text-muted">{order}</span>}
      </h3>
      {rows.length > 0 && (
        <table className="mt-2 w-full tabular">
          <caption className="sr-only">{title}{order && `, ${order.toLowerCase()}`}</caption>
          <thead className="sr-only">
            <tr><th scope="col">Place</th><th scope="col">Player</th><th scope="col">{title}</th></tr>
          </thead>
          <tbody>{rows.map((r) => <Row key={r.id} row={r} />)}</tbody>
          {you && <tbody className="border-t-4 border-double border-border"><Row row={you} /></tbody>}
        </table>
      )}
      {note && <p className="mt-2 text-sm text-muted">{note}</p>}
    </Panel>
  )
}

function Row({ row: { place, id, name, me, figure, detail } }: { row: BoardRow }) {
  const { pathname, search } = useLocation()
  return (
    <tr className={cn('border-t border-border first:border-t-0', me && 'bg-accent/10')}>
      <td className="w-9 py-1 pl-2 align-middle text-muted">{place}</td>
      <td className="py-1">
        <Link
          to={`/players/${id}`} state={{ board: pathname + search }}
          className="flex min-h-9 flex-col justify-center rounded [overflow-wrap:anywhere] hover:text-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent"
        >
          <span className="font-semibold leading-tight">{name}{me && ' (you)'}</span>
          {detail && <span className="text-xs text-muted">{detail}</span>}
        </Link>
      </td>
      <td className="whitespace-nowrap py-1 pl-3 pr-2 text-right align-middle font-bold">{figure}</td>
    </tr>
  )
}
