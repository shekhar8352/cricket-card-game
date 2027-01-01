import { TIPS, callTip, closeTip, finishedMatches, firstSteps, isNew, readSeen, tipShows, writeSeen, type Seen, type TipId } from './guide'

function eq(got: unknown, want: unknown, what: string) {
  if (JSON.stringify(got) !== JSON.stringify(want)) throw new Error(`${what}: got ${JSON.stringify(got)}, want ${JSON.stringify(want)}`)
}
function browser() {
  const kept = new Map<string, string>()
  return { getItem: (k: string) => kept.get(k) ?? null, setItem: (k: string, v: string) => void kept.set(k, v) }
}
const none: Seen = { closed: [] }

// New until the third finished match; nobody is new while the matches load.
eq([undefined, 0, 2, 3, 30].map(isNew), [false, true, true, false, false], 'who is new')

// The server sends null, not an empty list, to a player with no matches.
eq([undefined, null, [], [{ status: 'COMPLETE' }, { status: 'AWAITING_CALL' }, { status: 'COMPLETE' }]].map(finishedMatches), [undefined, 0, 0, 2], 'finished matches')

// A tip shows to a new player until they close it or skip them all.
eq(tipShows('lineup', none, 0), true, 'first match')
eq(tipShows('lineup', none, 3), false, 'after three matches')
eq(tipShows('lineup', none, undefined), false, 'matches still loading')
eq(tipShows('lineup', closeTip(none, 'lineup'), 0), false, 'closed')
eq(tipShows('break', closeTip(none, 'lineup'), 0), true, 'closing one keeps the others')
eq(tipShows('lineup', { closed: [], off: true }, 0), false, 'all skipped')
// Asking for them again works for anyone, once each.
eq(tipShows('lineup', { closed: [], replay: true }, 30), true, 'asked for again')
eq(tipShows('lineup', { closed: ['lineup'], replay: true }, 30), false, 'asked for again, then closed')
eq(closeTip(closeTip(none, 'win'), 'win').closed, ['win'], 'closing twice keeps one')

// What was closed is kept per player, and broken or missing storage starts afresh.
const b = browser()
eq(readSeen(b, 'ann'), none, 'nothing kept')
writeSeen(b, 'ann', { closed: ['lineup'], off: true })
eq(readSeen(b, 'ann'), { closed: ['lineup'], off: true }, 'kept')
eq(readSeen(b, 'bob'), none, 'another player on the same browser')
for (const bad of ['{', 'null', '7', '{"closed":4}']) eq(readSeen({ getItem: () => bad }, 'ann'), none, `broken: ${bad}`)
const blocked = { getItem: () => { throw new Error('blocked') }, setItem: () => { throw new Error('full') } }
eq(readSeen(blocked, 'ann'), none, 'storage blocked')
writeSeen(blocked, 'ann', none)

// One tip a call, in this order, skipping what the call doesn't have.
const order = (call: Parameters<typeof callTip>[0]) => {
  let seen = none
  const got: TipId[] = []
  for (let id = callTip(call, seen, 0); id; id = callTip(call, seen, 0)) {
    got.push(id)
    seen = closeTip(seen, id)
  }
  return got
}
const all = { bot: true, youBat: false, cards: true, bowlers: true, botReads: true }
eq(order(all), ['bowl', 'odds', 'cards', 'bowler', 'captain'], 'bowling')
eq(order({ ...all, youBat: true, bowlers: false }), ['bat', 'odds', 'cards', 'captain'], 'batting')
eq(order({ ...all, cards: false, bowlers: false, botReads: false }), ['bowl', 'odds'], 'nothing extra to explain')
eq(order({ ...all, bot: false }), [], 'never against a person: their calls are timed')
eq(callTip({ ...all, youBat: true }, { closed: ['bowl', 'odds'] }, 0), 'bat', 'the first time you bat, after bowling')
eq(callTip(all, none, 3), null, 'not new')

// The checklist: gone once it is all done, hidden, or the player isn't new.
const steps = (x: Partial<Parameters<typeof firstSteps>[0]>) => firstSteps({ finished: 0, trained: false, saved: false, seen: none, ...x })
eq(steps({})?.map((s) => [s.id, s.done]), [['play', false], ['train', false], ['save', false]], 'day one')
eq(steps({ finished: 1, trained: true })?.map((s) => s.done), [true, true, false], 'part way')
eq(steps({ finished: 1, trained: true, saved: true }), null, 'all done')
eq(steps({ finished: 3 }), null, 'after three matches')
eq(steps({ finished: undefined }), null, 'loading')
eq(steps({ seen: closeTip(none, 'steps') }), null, 'hidden')
eq(steps({ seen: { closed: [], off: true } })?.length, 3, 'skipping the tips keeps the list')

// Every tip has to fit the phone's call tray.
for (const [id, t] of Object.entries(TIPS)) {
  if (!t.title || t.title.length > 34) throw new Error(`${id}: title is empty or too long`)
  if (!t.body || t.body.length > 130) throw new Error(`${id}: body is empty or too long (${t.body.length})`)
}
console.log('guide ok')
