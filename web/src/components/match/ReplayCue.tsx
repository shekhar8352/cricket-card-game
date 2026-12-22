import type { ReactNode } from 'react'
import { motion, useReducedMotion } from 'framer-motion'
import { cn } from '../../lib/cn'

const Pad = ({ faded }: { faded?: boolean }) => (
  <rect x="75" y="36" width="12" height="28" rx="4" fill="#f4f1e6" stroke="#1a1205" strokeOpacity="0.45" opacity={faded ? 0.5 : 1} />
)
/** The bat outside off stump, its edges at 56 and 67. */
const Bat = () => (
  <g fill="#e9bd74" stroke="#1a1205" strokeOpacity="0.6">
    <rect x="60" y="12" width="3" height="16" rx="1.5" />
    <rect x="56" y="26" width="11" height="38" rx="3" />
  </g>
)

/**
 * What the replay seems to show, seen from the bowler's end with the leg side
 * on the right: the ball's path, and a ring round the point that matters.
 */
const DRAWING: Record<string, { path: string; ring: [number, number]; batter: ReactNode }> = {
  // Pitches right of the pale strip between the wickets, then hits the pad.
  outside_leg: { path: 'M 96 112 Q 105 98 110 86 L 88 50', ring: [110, 86], batter: <Pad /> },
  // Clips the inside of the bat on the way to the pad.
  inside_edge: { path: 'M 58 112 Q 68 98 75 88 L 67.5 54 L 77 48', ring: [67.5, 54], batter: <><Pad /><Bat /></> },
  // Goes on past the pad into middle stump.
  hitting_stumps: { path: 'M 66 112 Q 73 98 78 86 L 80 24', ring: [80, 24], batter: <Pad faded /> },
  // Brushes the outside of the bat on the way to the keeper.
  faint_edge: { path: 'M 84 112 Q 70 98 62 88 L 55.5 46 L 50 12', ring: [55.5, 46], batter: <Bat /> },
  // Goes past the bat with daylight between them.
  no_edge: { path: 'M 80 112 Q 62 98 52 88 L 42 46 L 36 12', ring: [49, 46], batter: <Bat /> },
}

/** The ring grows from its own centre. */
const RING = { transformBox: 'fill-box', transformOrigin: 'center' } as const

/** A drawing of the replay's hint. The words beside it say the same thing. className: its size, small by default. */
export function ReplayCue({ cue, className }: { cue: string; className?: string }) {
  const reduce = useReducedMotion()
  const d = DRAWING[cue]
  if (!d) return null
  return (
    <svg viewBox="20 4 120 108" className={cn(className ?? 'w-28 sm:w-36', 'shrink-0 rounded-xl')} aria-hidden>
      <rect x="20" y="4" width="120" height="108" fill="#0d5c33" />
      <polygon points="60,40 100,40 128,112 32,112" fill="#c8a978" />
      <polygon points="72,40 88,40 100,112 60,112" fill="#fff" opacity="0.28" />
      <line x1="56" y1="58" x2="104" y2="58" stroke="#fff" strokeWidth="1" />
      {[74, 80, 86].map((x) => <line key={x} x1={x} y1="16" x2={x} y2="42" stroke="#fff8e1" strokeWidth="2.2" strokeLinecap="round" />)}
      {d.batter}
      <motion.path
        d={d.path} fill="none" stroke="#b91c1c" strokeWidth="2.6" strokeLinecap="round" strokeLinejoin="round"
        initial={reduce ? false : { pathLength: 0 }}
        animate={{ pathLength: 1 }}
        transition={{ duration: 0.7, ease: 'easeOut' }}
      />
      <motion.circle
        cx={d.ring[0]} cy={d.ring[1]} r="7" fill="none" stroke="#1a1205" strokeWidth="4.5" style={RING}
        initial={reduce ? false : { opacity: 0, scale: 0.6 }} animate={{ opacity: 0.55, scale: 1 }} transition={{ delay: 0.6, duration: 0.2 }}
      />
      <motion.circle
        cx={d.ring[0]} cy={d.ring[1]} r="7" fill="none" stroke="#ffc23d" strokeWidth="2.4" style={RING}
        initial={reduce ? false : { opacity: 0, scale: 0.6 }} animate={{ opacity: 1, scale: 1 }} transition={{ delay: 0.6, duration: 0.2 }}
      />
    </svg>
  )
}
