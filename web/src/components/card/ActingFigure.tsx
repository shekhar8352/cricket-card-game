import { useEffect, useState } from 'react'
import { useReducedMotion } from 'framer-motion'
import type { PlayerCard } from '../../types/engine'
import { ACTIONS } from '../../lib/figureMotion'
import { poseFor } from '../../lib/figurePose'
import { PlayerFigure } from './PlayerFigure'

/** A card's player, who goes through their action once each time play goes up. With reduced motion they stay as they are. */
export function ActingFigure({ card, play, className }: {
  card: Pick<PlayerCard, 'id' | 'role' | 'bowlType' | 'batHand' | 'country'>
  play: number
  className?: string
}) {
  const still = useReducedMotion()
  const [at, setAt] = useState<number>()
  const { ms } = ACTIONS[poseFor(card)]
  useEffect(() => {
    if (!play || still) return
    let frame = 0
    let start: number | undefined
    const step = (now: number) => {
      start ??= now
      const t = (now - start) / ms
      setAt(t < 1 ? t : undefined)
      if (t < 1) frame = requestAnimationFrame(step)
    }
    frame = requestAnimationFrame(step)
    return () => {
      cancelAnimationFrame(frame)
      setAt(undefined)
    }
  }, [play, still, ms])
  return <PlayerFigure card={card} at={at} className={className} />
}
