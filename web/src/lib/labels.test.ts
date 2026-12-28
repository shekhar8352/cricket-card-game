import { boostedCardLabel, matchPath, statusLabel } from './labels'
import { APPROACH, FIELD } from './strategy'

function eq(actual: unknown, expected: unknown, what: string) {
  if (JSON.stringify(actual) !== JSON.stringify(expected)) throw new Error(`${what}: expected ${JSON.stringify(expected)}, got ${JSON.stringify(actual)}`)
}

// A match waiting on a call is live, and opens on the live screen.
eq(statusLabel('AWAITING_CALL'), 'Live now', 'status label')
eq(matchPath({ id: 'x', status: 'AWAITING_CALL' }), '/match/x/live', 'path')

// One name per call, as the spec names them (wire values unchanged).
eq([APPROACH.defend.label, APPROACH.balanced.label, APPROACH.attack.label], ['Play safe', 'Balanced', 'Go big'], 'approaches')
eq([FIELD.defend.label, FIELD.balanced.label, FIELD.attack.label], ['Protect the rope', 'Balanced', 'Attack'], 'fields')

// The streak boost applies to one card. A win pays one, or two with a new
// arena; wins from before training XP paid more, and may have been used up since.
eq(boostedCardLabel(150, 1), 'your new card', 'a normal win')
eq(boostedCardLabel(150, 0), 'your new card', 'a normal win whose card is used up')
eq(boostedCardLabel(150, 2), 'one of your new cards', 'a win with an arena card')
eq([boostedCardLabel(0, 3), boostedCardLabel(0, 1)], ['one of your new cards', 'one of your new cards'], 'an old win')

console.log('labels ok')
