import { useEffect, useState } from 'react'
import type { BallEvent, PlayerCard } from '../../types/engine'
import type { CallPreview } from '../../lib/calls'
import { AIM } from '../../lib/fieldShape'
import { APPROACH, FIELD } from '../../lib/strategy'
import { DELIVERY_MS, FOLLOW_MS, ballScene, cameraFor } from '../../lib/ballScene'
import { cn } from '../../lib/cn'
import { CloseUp } from './CloseUp'
import type { BallPhase } from '../../lib/caption'
import { FieldSvg } from './FieldSvg'
import { useScene3D } from './scene3d/useScene3D'

/** The ball on show: bowled, played and fielded while live, and then what it came to. */
export function BallView({ ball: played0, phase: phase0, upNext, preview, cards, keeper, speed, still, foot }: {
  ball?: BallEvent
  phase: BallPhase
  /** While an over's calls are revealed: its first ball, so the field already stands for them. */
  upNext?: BallEvent
  /** While you make an over's call: the field from above, with your side of the call on it and no ball. */
  preview?: CallPreview | null
  cards: Map<string, PlayerCard>
  /** The fielding side's wicketkeeper. */
  keeper?: PlayerCard
  speed: 1 | 2
  /** Reduced motion: nothing moves. */
  still: boolean
  /** The last over's line, where the powerplay's goes (there's no powerplay then), over either camera. Read out on the scoreboard. */
  foot?: string
}) {
  const ball = preview ? undefined : played0
  const phase = preview ? 'idle' : phase0
  const key = ball ? `${ball.innings}-${ball.seq}` : ''
  // The last ball watched as far as the bat, and the speed it was bowled at.
  const [played, setPlayed] = useState<{ key: string; speed: 1 | 2 }>({ key: '', speed: 1 })
  // The last ball whose shot has been seen.
  const [followed, setFollowed] = useState('')
  const live = phase === 'live'
  useEffect(() => {
    if (!live) return
    const t = setTimeout(() => setPlayed({ key, speed }), DELIVERY_MS / speed)
    const f = setTimeout(() => setFollowed(key), (DELIVERY_MS + FOLLOW_MS) / speed)
    return () => { clearTimeout(t); clearTimeout(f) }
  }, [live, key, speed])
  const watched = !!key && played.key === key

  // The field stands for the ball about to be bowled: its call, and its batter's hand.
  const setFor = upNext ?? ball
  const setForLeft = cards.get((preview ? preview.strikerId : setFor?.strikerId) ?? '')?.batHand === 'left'
  const says = preview && (preview.youBat
    ? preview.approach ? `You bat: ${APPROACH[preview.approach].label}. Their field is hidden until both calls are in.` : 'The field. Their call is hidden until both calls are in.'
    : `Your field: ${FIELD[preview.field ?? 'balanced'].label}${preview.field ? '' : ', until you pick one'}`)
  const contacted = !live || watched
  const moving = !still && (live || watched)
  const pace = watched ? played.speed : speed
  const shown = phase === 'idle' ? undefined : ball
  const { Scene3D, on: in3D, onReady, onSlow, onFail } = useScene3D(still, live)
  const camera = cameraFor({ scene: shown ? ballScene(shown) : null, playing: live, contacted, speed: pace, still, reveal: !!upNext, following: in3D && followed !== key })
  return (
    <div data-ball={key} data-phase={upNext ? 'idle' : phase} data-camera={camera} className="relative aspect-square">
      {Scene3D && (
        <Scene3D
          shown={in3D}
          onReady={onReady}
          ball={shown}
          phase={upNext ? 'idle' : phase}
          contacted={contacted}
          moving={moving}
          view={camera}
          plan={preview ? preview.field : setFor?.field}
          powerplay={!!(preview ? preview.powerplay : setFor?.powerplay)}
          left={setForLeft}
          speed={pace}
          aim={preview?.youBat && preview.approach ? AIM[preview.approach] : undefined}
          hidden={!!preview?.youBat}
          batter={cards.get((preview ? preview.strikerId : setFor?.strikerId) ?? '')}
          bowler={cards.get(setFor?.bowlerId ?? '')}
          keeper={keeper}
          says={says || undefined}
          onSlow={onSlow}
          onFail={onFail}
        />
      )}
      {!in3D && <FieldSvg
        ball={ball}
        phase={upNext ? 'idle' : phase}
        contacted={contacted}
        moving={moving}
        plan={preview ? preview.field : setFor?.field}
        powerplay={preview ? preview.powerplay : setFor?.powerplay}
        leftHanded={setForLeft}
        speed={pace}
        aim={preview?.youBat && preview.approach ? AIM[preview.approach] : undefined}
        hidden={!!preview?.youBat}
        caption={says || undefined}
      />}
      {preview?.youBat && (
        <p className="pointer-events-none absolute inset-x-[16%] bottom-[12%] rounded-md bg-black/60 px-2 py-0.5 text-center text-xs font-semibold leading-tight text-white" aria-hidden>
          Their field is hidden until both calls are in.
        </p>
      )}
      {/* Kept in place over the field at 1x, so the cut between them is a quick fade. */}
      {!in3D && shown && (still ? camera === 'close' : pace === 1) && (
        <div className={cn('absolute inset-0 transition-opacity duration-[120ms]', camera === 'close' ? 'opacity-100' : 'opacity-0 pointer-events-none')}>
          <CloseUp
            ball={shown}
            phase={phase}
            contacted={contacted}
            moving={moving}
            batter={cards.get(shown.strikerId)}
            bowler={cards.get(shown.bowlerId)}
            keeper={keeper}
            speed={pace}
          />
        </div>
      )}
      {foot && !preview && (
        <svg viewBox="0 0 200 200" className="pointer-events-none absolute inset-x-0 top-0 mx-auto w-full max-w-md" aria-hidden>
          <text x="100" y="196" textAnchor="middle" fontSize="7" fontWeight="700" fill="#ffd166" stroke="#0d3b24" strokeWidth="2" paintOrder="stroke">{foot}</text>
        </svg>
      )}
    </div>
  )
}
