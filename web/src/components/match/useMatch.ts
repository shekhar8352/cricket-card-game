import { useQuery } from '@tanstack/react-query'
import { api, ApiError } from '../../api/client'

const notFound = (e: unknown) => e instanceof ApiError && e.status === 404

/** A match, asked for again every `everyMs` until it is over or turns out to be missing. */
export function useMatch(id: string, everyMs?: number) {
  return useQuery({
    queryKey: ['match', id],
    queryFn: () => api.match(id),
    retry: (failures, e) => !notFound(e) && failures < 3,
    refetchInterval: (q) => (everyMs && q.state.data?.status !== 'COMPLETE' && !notFound(q.state.error) ? everyMs : false),
  })
}

/** There is no such match, or it is between two other players: the server doesn't say which. */
export const isMissing = (match: ReturnType<typeof useMatch>) => !match.data && notFound(match.error)
