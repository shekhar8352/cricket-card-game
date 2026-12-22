import type { CSSProperties } from 'react'
import type { BallEvent, PlayerCard } from '../../types/engine'
import { DELIVERY_MS, RUN_UP, ballScene, ballTiming, resultColor, walkOff, type BallScene, type Contact } from '../../lib/ballScene'
import { DEEP, type Point } from '../../lib/fieldShape'
import { POSES, jointsOf } from '../../lib/figurePose'
import { PlayerFigure } from '../card/PlayerFigure'
import type { BallPhase } from '../../lib/caption'

type FigureCard = Pick<PlayerCard, 'id' | 'role' | 'bowlType' | 'batHand' | 'country'>
/** A player whose card is missing: neutral kit, right-handed, and as the 3D view makes them look. */
const nobody = (id: string): FigureCard => ({ id, role: 'BAT', bowlType: 'pace', batHand: 'right', country: '' })

// The scene from behind the bowler, framed from a 200x200 box, for a right-hander: off
// side on the left, as in ReplayCue. px() turns it round for a left-hander.
const STUMPS_AT: Point = { x: 100, y: 93 }
const GLOVES: Point = { x: 89, y: 74 }
const BOWLER_HANDS: Point = { x: 74, y: 132 }
/** The bowler's figure, 100x120, drawn this size here. */
const BOWLER = { x: 17, y: 96, scale: 0.83 }
/** Where the ball leaves the bowler's hand. */
const releaseFrom = (pose: 'pace' | 'spin'): Point => {
  const at = jointsOf(POSES[pose]).ball ?? { x: 0, y: 0 }
  return { x: BOWLER.x + at.x * BOWLER.scale, y: BOWLER.y + at.y * BOWLER.scale }
}
const RELEASE_AT = { pace: releaseFrom('pace'), spin: releaseFrom('spin') }

/** Where the ball is when it reaches the batter. */
const REACHES: Record<Contact, Point> = {
  hit: { x: 98, y: 90 }, return: { x: 98, y: 90 }, block: { x: 98, y: 92 },
  leave: { x: 88, y: 88 }, gloves: { x: 92, y: 88 }, past: { x: 91, y: 88 }, stumped: { x: 92, y: 88 },
  pad: { x: 107, y: 93 }, bowled: { x: 98, y: 88 }, wide: { x: 128, y: 90 },
}

/** Where it goes from there. */
function goesTo(scene: BallScene): Point {
  switch (scene.contact) {
    case 'bowled': return { x: 101, y: 80 }
    case 'return': return BOWLER_HANDS
    case 'block': return { x: 88, y: 112 }
    case 'pad': return { x: 100, y: 110 }
    case 'wide': return { x: 122, y: 74 }
    case 'past': return { x: 80, y: 58 }
    case 'hit': {
      const deep = DEEP[scene.to ?? 'cover']
      return { x: 100 + (deep.x - 100) * 1.2, y: 90 + (deep.y - 78) * 1.1 }
    }
    default: return GLOVES
  }
}

/** The delivery, seen from behind the bowler. The field's own label describes the ball, so this one is silent. */
export function CloseUp({ ball, phase, contacted, moving, batter, bowler, keeper, speed }: {
  ball: BallEvent
  phase: BallPhase
  contacted: boolean
  moving: boolean
  batter?: PlayerCard
  bowler?: PlayerCard
  keeper?: PlayerCard
  speed: 1 | 2
}) {
  const scene = ballScene(ball)
  const { contact } = scene
  const settled = phase === 'settled'
  const left = batter?.batHand === 'left'
  const px = (x: number) => (left ? 200 - x : x)
  const spin = bowler?.bowlType === 'spin'

  const runUpMs = moving ? (DELIVERY_MS * RUN_UP) / speed : 0
  const airMs = moving ? (DELIVERY_MS * (1 - RUN_UP)) / speed : 0
  const afterMs = moving ? Math.min(450, ballTiming(ball).stage - DELIVERY_MS) / speed : 0

  const out = settled ? ball.dismissal?.type : undefined
  const dropped = settled && !!ball.chance && !ball.chance.converted
  const broken = contacted && (contact === 'bowled' || out === 'stumped')
  const played = contacted && (contact === 'hit' || contact === 'return' || contact === 'past')

  const hand = RELEASE_AT[spin ? 'spin' : 'pace']
  const reach = REACHES[contact]
  const end = goesTo(scene)
  const bounce: Point = { x: (reach.x + 98) / 2, y: 121 }
  const delivery = `M ${hand.x} ${hand.y} Q ${(hand.x + px(bounce.x)) / 2} ${hand.y - 6} ${px(bounce.x)} ${bounce.y} L ${px(reach.x)} ${reach.y}`
  const lift = contact === 'return' ? 46 : scene.air && contact === 'hit' ? 30 : 0
  const after = `M ${px(reach.x)} ${reach.y} Q ${px((reach.x + end.x) / 2)} ${(reach.y + end.y) / 2 - lift} ${px(end.x)} ${end.y}`
  const nearer = contact === 'return' || (contact === 'hit' && end.y > reach.y)

  /** Where a wicket or a drop happened, ringed once it counts. */
  const mark = contact === 'bowled' || out === 'stumped' ? { x: 100, y: 82 } : contact === 'pad' ? REACHES.pad : end
  const key = `${ball.innings}-${ball.seq}`

  return (
    <svg viewBox="20 30 160 160" className="w-full h-full rounded-2xl" aria-hidden>
      <defs>
        <linearGradient id="cu-grass" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stopColor="#0f6b3b" />
          <stop offset="1" stopColor="#1f9657" />
        </linearGradient>
        <linearGradient id="cu-stand" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stopColor="#07131d" />
          <stop offset="1" stopColor="#133044" />
        </linearGradient>
      </defs>
      {/* Stand, rope, outfield mown in stripes that run away from you, and the pitch. */}
      <rect width="200" height="46" fill="url(#cu-stand)" />
      <rect y="42" width="200" height="158" fill="url(#cu-grass)" />
      {[-3, -1, 1, 3].map((i) => <polygon key={i} points={`${100 + i * 14},42 ${100 + (i + 1) * 14},42 ${100 + (i + 1) * 74},200 ${100 + i * 74},200`} fill="#fff" opacity="0.05" />)}
      <rect y="41" width="200" height="1.8" fill="#eaffef" opacity="0.75" />
      <polygon points="82,82 118,82 154,200 46,200" fill="#c8a978" />
      <polygon points="82,82 118,82 154,200 46,200" fill="none" stroke="#fff" strokeOpacity="0.35" strokeWidth="0.8" />
      <line x1="74" y1="103" x2="126" y2="103" stroke="#fff" strokeWidth="1.2" />
      <line x1="42" y1="184" x2="158" y2="184" stroke="#fff" strokeWidth="2" />

      <g key={key}>
        {/* The keeper, a little to the off side; across to leg for a wide. */}
        <g className="close-slide" style={{ transform: `translateX(${contact === 'wide' && contacted ? (left ? -34 : 34) : 0}px)`, transitionDuration: `${afterMs}ms` }}>
          <PlayerFigure card={keeper ?? nobody('keeper')} pose="keeper" mirror={left} noBall x={px(80) - 16} y={51} width={32} height={38.4} />
        </g>

        <Wicket broken={broken} live={moving} />

        {/* The batter: a stride down the pitch when stumped, away from the ball when leaving it; walks off once out. */}
        <g style={walkOff(!!out, moving)}>
          <g className="close-slide" style={{ transform: stepOf(contact, contacted, left), transitionDuration: `${afterMs}ms` }}>
            <PlayerFigure card={batter ?? nobody('batter')} pose={played ? 'allround' : 'bat'} mirror={!left} x={px(111) - 26} y={45} width={52} height={62.4} />
          </g>
        </g>

        {/* The bowler, who carries the ball until letting it go. */}
        <g className={phase === 'live' && !contacted ? 'close-runup' : undefined} style={{ animationDuration: `${runUpMs}ms` }}>
          <PlayerFigure card={bowler ?? nobody('bowler')} pose={spin ? 'spin' : 'pace'} noBall mirror={false} x={BOWLER.x} y={BOWLER.y} width={100 * BOWLER.scale} height={120 * BOWLER.scale} />
          {phase === 'live' && !contacted && (
            <circle cx={hand.x} cy={hand.y} r="3.4" fill="#fff" stroke="#0d3b24" strokeWidth="0.6" className="close-in-hand" style={{ animationDuration: `${runUpMs}ms` }} />
          )}
        </g>

        {!contacted ? (
          <g className="close-delivery" style={travel(delivery, airMs, runUpMs)}>
            <circle r="3.4" fill="#fff" stroke="#0d3b24" strokeWidth="0.6" className="close-away" style={{ animationDuration: `${airMs}ms`, animationDelay: `${runUpMs}ms` }} />
          </g>
        ) : (
          <>
            {moving && (contact === 'hit' || contact === 'return' || contact === 'block' || contact === 'pad') && (
              <circle cx={px(reach.x)} cy={reach.y} r="9" fill="none" stroke="#fff" strokeWidth="1.6" className="close-impact" />
            )}
            <g className="field-ball" style={travel(after, afterMs)}>
              <g className={dropped ? 'close-drop' : undefined}>
                <circle r={nearer ? 3.4 : 2.4} fill="#fff" stroke="#0d3b24" strokeWidth="0.6" />
              </g>
            </g>
          </>
        )}

        {(out || dropped) && (
          <circle cx={px(mark.x)} cy={mark.y} r="15" fill="none" stroke={resultColor(ball)} strokeWidth="2.4" className="field-trail" />
        )}
      </g>
    </svg>
  )
}

function travel(path: string, ms: number, delay = 0): CSSProperties {
  return { offsetPath: `path('${path}')`, animationDuration: `${ms}ms`, animationDelay: `${delay}ms` }
}

function stepOf(contact: Contact, contacted: boolean, left: boolean): string {
  if (!contacted) return 'none'
  if (contact === 'stumped') return `translate(${left ? 5 : -5}px, 12px)`
  if (contact === 'leave' || contact === 'wide') return `translateX(${left ? -5 : 5}px)`
  return 'none'
}

/** Three stumps and two bails, flying once broken. */
function Wicket({ broken, live }: { broken: boolean; live: boolean }) {
  const { x, y } = STUMPS_AT
  const move = (transform: string): CSSProperties => ({ transform: broken ? transform : 'none', transition: live ? 'transform 260ms cubic-bezier(0.1, 0.7, 0.3, 1)' : 'none' })
  return (
    <g transform={`translate(${x} ${y})`}>
      {[-1, 0, 1].map((i) => (
        <g key={i} style={move(`translate(${i * 5 + 1}px, ${i === 0 ? -5 : -1}px) rotate(${i * 26 + 9}deg)`)}>
          <line x1={i * 4.6} x2={i * 4.6} y1="0" y2="-23" stroke="#fff3d6" strokeWidth="2.2" strokeLinecap="round" />
        </g>
      ))}
      {[-1, 1].map((i) => (
        <g key={i} style={move(`translate(${i * 14}px, ${-13 - i * 3}px) rotate(${i * 70}deg)`)}>
          <line x1={i * 2.3 - 2} x2={i * 2.3 + 2} y1="-24" y2="-24" stroke="#ffd166" strokeWidth="1.8" strokeLinecap="round" />
        </g>
      ))}
    </g>
  )
}
