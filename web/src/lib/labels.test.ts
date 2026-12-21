import { matchPath, statusLabel } from './labels'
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

console.log('labels ok')
