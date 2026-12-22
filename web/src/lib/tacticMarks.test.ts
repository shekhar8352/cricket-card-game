import { TACTIC_MARKS, tacticMark } from './tacticMarks'

function eq(actual: unknown, expected: unknown, what: string) {
  if (JSON.stringify(actual) !== JSON.stringify(expected)) throw new Error(`${what}: expected ${JSON.stringify(expected)}, got ${JSON.stringify(actual)}`)
}

// Every tactic card the engine has (server/internal/engine/tactics.go) has its own drawing.
{
  const codes = ['pinch_hitter', 'rotate_strike', 'take_on_spin', 'dig_in', 'short_boundary', 'yorker_plan', 'bouncer_barrage', 'slower_balls', 'spin_choke', 'slip_cordon', 'run_saver']
  for (const c of codes) eq(tacticMark(c).startsWith('M'), true, `${c} is drawn`)
  eq(new Set(codes.map(tacticMark)).size, codes.length, 'no two look the same')
  eq(Object.keys(TACTIC_MARKS).sort(), [...codes].sort(), 'nothing drawn for a card that does not exist')
  eq([tacticMark('new_card'), tacticMark('')], ['', ''], 'a card without a drawing shows the bare pitch')
}

console.log('tactic marks ok')
