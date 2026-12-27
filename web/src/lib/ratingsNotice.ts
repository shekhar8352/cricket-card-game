// The Home notice about the 2026-12 ratings change, remembered per browser.
const KEY = 'ccg_ratings_notice'

type Kept = Pick<Storage, 'getItem' | 'setItem'>

export function ratingsNoticeDue(kept: Kept): boolean {
  return kept.getItem(KEY) !== 'seen'
}

/** Called when a player closes the notice, and for a new account, whose ratings never changed. */
export function skipRatingsNotice(kept: Kept) {
  kept.setItem(KEY, 'seen')
}
