import { useQuery } from '@tanstack/react-query'
import { create } from 'zustand'
import { api } from '../../api/client'
import { closeTip, finishedMatches, readSeen, tipShows, writeSeen, type Seen, type TipId } from '../../lib/guide'

/** What each player has closed, shared by every tip on the page. */
const useSeen = create<{ by: Record<string, Seen> }>(() => ({ by: {} }))

/** The tips of whoever is signed in. */
export function useTips() {
  const me = useQuery({ queryKey: ['me'], queryFn: api.me })
  // Only the number of finished matches matters here, so a list a few minutes old will do.
  const matches = useQuery({ queryKey: ['matches'], queryFn: api.matches, staleTime: 5 * 60_000 })
  const user = me.data?.user.id ?? ''
  const here = useSeen((s) => s.by[user])
  const seen: Seen = here ?? (user ? readSeen(localStorage, user) : { closed: [], off: true })
  const finished = finishedMatches(matches.data)

  function save(next: Seen) {
    if (!user) return
    writeSeen(localStorage, user, next)
    useSeen.setState((s) => ({ by: { ...s.by, [user]: next } }))
  }
  return {
    seen,
    finished,
    shows: (id: TipId) => tipShows(id, seen, finished),
    close: (id: TipId | 'steps') => save(closeTip(seen, id)),
    skipAll: () => save({ ...seen, off: true }),
    replay: () => save({ closed: seen.closed.filter((id) => id === 'steps'), replay: true }),
  }
}
