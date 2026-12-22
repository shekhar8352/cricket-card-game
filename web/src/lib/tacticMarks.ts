/**
 * The small drawing on each tactic card: a 60x26 field seen from above, the
 * bowler on the left of the pitch and the batter on the right. A line is the
 * ball or a runner, a dot is a fielder.
 */
const dot = (x: number, y: number) => `M${x - 1} ${y}a1 1 0 1 0 2 0a1 1 0 1 0-2 0`
const dots = (...at: [number, number][]) => at.map(([x, y]) => dot(x, y)).join('')

export const TACTIC_MARKS: Record<string, string> = {
  // Hit high and far, back over the bowler.
  pinch_hitter: 'M46 13C38-1 20-2 5 6M10 1.5L5 6L11 7.5',
  // Both batters cross.
  rotate_strike: 'M17 10H43M39.5 7L43 10L39.5 13M43 16H17M20.5 13L17 16L20.5 19',
  // The ball turns, and is hit anyway.
  take_on_spin: 'M13 13Q19 6 25 13T37 13T45 13M46 11L54 2M49 2.5L54 2L53.5 7',
  // Stopped dead, in front of the stumps.
  dig_in: 'M13 13H36M41 5V21M47 8V18',
  // Up and over the near rope.
  short_boundary: 'M12 5Q34 2 57 5M46 13L38 1.5M37 7L38 1.5L43 4',
  // Full and straight, at the base of the stumps.
  yorker_plan: 'M13 13H44M40 10L44 13L40 16M49 8V18',
  // Into the pitch and up at the body.
  bouncer_barrage: 'M12 6L29 21L51 4M45.5 4L51 4L49.5 9.5',
  // It dips, slower and slower.
  slower_balls: 'M12 9L18 7.5M23 7.5L28 8.5M32.5 10L36 12M39.5 14.5L41.5 16.5M44 19L45 20.5',
  // A tight ring around the bat.
  spin_choke: dots([36, 6], [45, 3], [54, 7], [54, 19], [45, 23], [36, 20]),
  // An edge, and three slips waiting.
  slip_cordon: `M13 13H46L51 17${dots([56, 10], [55.5, 16], [53, 21.5])}`,
  // Everyone back on the rope.
  run_saver: dots([4, 6], [4, 20], [19, 2.5], [19, 23.5], [38, 2.5], [38, 23.5], [56, 6], [56, 20]),
}

/** "" for a card without a drawing: it then shows the bare pitch. */
export const tacticMark = (code: string): string => TACTIC_MARKS[code] ?? ''
