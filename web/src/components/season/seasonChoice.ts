import { useMemo } from 'react'
import { useQuery } from '@tanstack/react-query'
import { api } from '../../api/client'
import { stillOwned, type Picks } from '../../lib/season'
import type { PlayerCard as Card, SeasonState } from '../../types/engine'

export const CHOICE_KEY = ['season-choice']

/** Asking about the season can give a player cards they are missing, so the cards are read after it. */
export async function loadChoice() {
  const view = await api.season()
  return { view, cards: view.owes || view.next ? ((await api.cards()) ?? []) : [] }
}

/** Picks in progress, so that a trip to Training and back doesn't lose them. */
let draft: { season: number; picks: Picks } | null = null

export function saveDraft(season: number, picks: Picks) {
  draft = { season, picks }
}
export function clearDraft() {
  draft = null
}
/** The picks in progress for a season, or null if none of their cards are left. */
export function draftFor(season: number, cards: Card[]): Picks | null {
  return draft?.season === season && stillOwned(draft.picks, cards).cards.length > 0 ? draft.picks : null
}

/**
 * The cards in the 14 a player is choosing or planning: their own picks or, before
 * any, the suggested ones. Empty when there is nothing to choose, and undefined
 * while that isn't known, so that nobody uses up a card from it by accident.
 */
export function usePlanned14(season: SeasonState | undefined, known: boolean): Set<string> | undefined {
  const number = season?.owes ? season.now?.number : season?.next?.number
  const q = useQuery({ queryKey: CHOICE_KEY, queryFn: loadChoice, enabled: number !== undefined })
  return useMemo(() => {
    if (!known) return undefined
    if (number === undefined) return new Set()
    if (!q.data) return undefined
    const { view, cards } = q.data
    const picks = draftFor(number, cards) ?? { cards: view.suggestion?.cardIds ?? [], keep: [] }
    return new Set(stillOwned(picks, cards).cards)
  }, [known, number, q.data])
}
