import { trophyPoints } from './trophyHistory'

function eq(actual: unknown, expected: unknown, what: string) {
  if (JSON.stringify(actual) !== JSON.stringify(expected)) throw new Error(`${what}: got ${JSON.stringify(actual)}, want ${JSON.stringify(expected)}`)
}

const match = (trophies: number, delta: number) => ({ matchId: 'm', at: '2027-01-01T00:00:00Z', delta, trophies, season: 0 })
const reset = (trophies: number, delta: number, season: number) => ({ ...match(trophies, delta), matchId: '', season })
const places = (...history: ReturnType<typeof match>[]) => trophyPoints({ start: 0, history }).map((p) => [p.n, p.trophies, p.season ?? 0])

eq(places(), [[0, 0, 0]], 'no matches')
eq(places(match(30, 30), match(60, 30)), [[0, 0, 0], [1, 30, 0], [2, 60, 0]], 'matches count up')
eq(places(match(5400, 30), reset(3300, -2100, 1), match(3700, 400)), [[0, 0, 0], [1, 5400, 0], [1.5, 3300, 1], [2, 3700, 0]], 'a season start sits between two matches')
eq(places(match(5400, 30), reset(3300, -2100, 1), reset(2250, -1050, 2), reset(1725, -525, 3)).map((p) => p[0]), [0, 1, 1.25, 1.5, 1.75], 'seasons without a match share the space')
console.log('trophyHistory ok')
