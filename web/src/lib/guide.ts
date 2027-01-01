/**
 * Tips for new players: what each one says, when it shows, and the first steps
 * on Home. What a player has closed is kept in their browser.
 */
export const TIPS = {
  lineup: { title: 'Your team is picked', body: 'These seven, the captain and the bowlers are ready to play. Lock in to start, or change anything first.' },
  bowl: { title: 'Pick how to bowl this over', body: 'Tap a call to see the likely runs and wickets. Not sure? Tap “Captain decides”.' },
  bat: { title: 'Pick how to bat this over', body: 'Tap a call to see the likely runs and wickets. Not sure? Tap “Captain decides”.' },
  odds: { title: 'Guess what they’ll do', body: 'Both sides call at once. The odds show how your call does against each of theirs.' },
  cards: { title: 'Play a tactic card', body: 'Each card lasts one over, and you can play it only once. Tap one to see what it does.' },
  bowler: { title: 'Choose who bowls next', body: 'You name each bowler one over ahead. A crown marks what your captain would pick.' },
  captain: { title: 'Your own calls stay secret', body: 'The bot can read some of the calls you leave to your captain. It never reads the ones you make.' },
  break: { title: 'This plan guides your captain', body: 'They follow it in any over you leave to them. You can still make the call every over.' },
  win: { title: 'Make your team stronger', body: 'Turn over your new card, then use your training XP to level up a player.' },
  loss: { title: 'Find out what happened', body: 'The match report shows where the match turned. Each win brings a new card and training XP.' },
  training: { title: 'Start with one player', body: 'Pick someone you play in every match, choose a training path, then spend your XP.' },
} as const

export type TipId = keyof typeof TIPS

export interface Seen {
  closed: (TipId | 'steps')[]
  /** They skipped every tip. */
  off?: boolean
  /** They asked to see the tips again, so they show however many matches they have played. */
  replay?: boolean
}

const NEW_UNTIL = 3 // finished matches

/** How many matches they have finished, of every kind. The server sends null to a player with none; undefined is still loading. */
export const finishedMatches = (matches?: { status: string }[] | null) =>
  matches === undefined ? undefined : (matches ?? []).filter((m) => m.status === 'COMPLETE').length

/** finished: how many matches they have finished; undefined while that loads. */
export const isNew = (finished?: number) => finished != null && finished < NEW_UNTIL

export const tipShows = (id: TipId, seen: Seen, finished?: number) =>
  !seen.off && (!!seen.replay || isNew(finished)) && !seen.closed.includes(id)

export const closeTip = (seen: Seen, id: TipId | 'steps'): Seen =>
  seen.closed.includes(id) ? seen : { ...seen, closed: [...seen.closed, id] }

/** What the open over call offers. */
export interface CallNow { bot: boolean; youBat: boolean; cards: boolean; bowlers: boolean; botReads: boolean }

/** The one tip for an over call, the basics first. None against a person, whose calls are timed. */
export function callTip(call: CallNow, seen: Seen, finished?: number): TipId | null {
  if (!call.bot) return null
  const order: (TipId | false)[] = [call.youBat ? 'bat' : 'bowl', 'odds', call.cards && 'cards', call.bowlers && 'bowler', call.botReads && 'captain']
  return order.find((id): id is TipId => !!id && tipShows(id, seen, finished)) ?? null
}

export type StepId = 'play' | 'train' | 'save'

/** The first steps on Home, or null when there is nothing to show. */
export function firstSteps({ finished, trained, saved, seen }: { finished?: number; trained: boolean; saved: boolean; seen: Seen }): { id: StepId; done: boolean }[] | null {
  if (!isNew(finished) || seen.closed.includes('steps')) return null
  const steps = [{ id: 'play' as const, done: finished! > 0 }, { id: 'train' as const, done: trained }, { id: 'save' as const, done: saved }]
  return steps.every((s) => s.done) ? null : steps
}

const key = (userId: string) => `ccg_tips_${userId}`

export function readSeen(kept: Pick<Storage, 'getItem'>, userId: string): Seen {
  try {
    const seen = JSON.parse(kept.getItem(key(userId)) ?? '') as Seen | null
    if (Array.isArray(seen?.closed)) return seen
  } catch {
    // Nothing kept, or nothing readable.
  }
  return { closed: [] }
}

export function writeSeen(kept: Pick<Storage, 'setItem'>, userId: string, seen: Seen) {
  try {
    kept.setItem(key(userId), JSON.stringify(seen))
  } catch {
    // Storage is full or blocked: it lasts until the page is closed.
  }
}
