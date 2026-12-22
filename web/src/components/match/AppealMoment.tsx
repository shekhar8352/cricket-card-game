import { useEffect, useState } from 'react'
import { APPEAL_MS } from '../../lib/calls'
import { appealMoments } from '../../lib/moments'
import { MomentCard } from './MomentCard'

/** The shout, then the umpire's decision, over the ball on the field. Read out with the prompt that follows. */
export function AppealMoment({ kind, out, ball, speed, still }: { kind: 'lbw' | 'caught_behind'; out: boolean; ball: string; speed: 1 | 2; still: boolean }) {
  const half = APPEAL_MS / 2 / speed
  const [decided, setDecided] = useState(false)
  useEffect(() => {
    const t = setTimeout(() => setDecided(true), half)
    return () => clearTimeout(t)
  }, [half])
  const [shout, call] = appealMoments(kind, out, ball)
  const moment = decided ? call : shout
  return <MomentCard key={moment.key} moment={moment} at="low" still={still} />
}
