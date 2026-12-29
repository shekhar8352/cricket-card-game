import { useCallback } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { useNavigate } from 'react-router-dom'
import { api, ApiError } from '../../api/client'

/**
 * For a match the server refused: takes a player who still has to choose their
 * 14 to the page for it, and says whether it did. The server is asked again, as
 * the season may have started while the page was open.
 */
export function useSeasonGate() {
  const qc = useQueryClient()
  const nav = useNavigate()
  return useCallback(async (refusal: unknown) => {
    if (!(refusal instanceof ApiError) || refusal.status !== 409) return false
    const me = await qc.fetchQuery({ queryKey: ['me'], queryFn: api.me }).catch(() => null)
    if (!me?.season?.owes) return false
    nav('/season')
    return true
  }, [qc, nav])
}
