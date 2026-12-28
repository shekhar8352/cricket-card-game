import { ratingsNoticeDue, skipRatingsNotice } from './ratingsNotice'

function eq(actual: unknown, expected: unknown, what: string) {
  if (actual !== expected) throw new Error(`${what}: expected ${expected}, got ${actual}`)
}
function browser() {
  const kept = new Map<string, string>()
  return { getItem: (k: string) => kept.get(k) ?? null, setItem: (k: string, v: string) => void kept.set(k, v) }
}

// Players who had an account before the change see the notice until they close
// it. New accounts skip it: their ratings never changed.
const b = browser()
eq(ratingsNoticeDue(b), true, 'an existing player')
skipRatingsNotice(b)
eq(ratingsNoticeDue(b), false, 'after closing it or signing up')

console.log('ratingsNotice ok')
