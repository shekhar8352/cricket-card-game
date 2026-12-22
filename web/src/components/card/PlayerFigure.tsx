import { useId, type ReactNode, type SVGProps } from 'react'
import type { PlayerCard } from '../../types/engine'
import { actionBall, poseAt } from '../../lib/figureMotion'
import { limbShape, type Girth } from '../../lib/figureShape'
import { DEFAULT_KIT, KITS, shade } from '../../lib/kits'
import { lookOf } from '../../lib/looks'
import { BONES, POSES, jointsOf, poseFor, type Limb, type Point, type Pose, type PoseName } from '../../lib/figurePose'
import { FigureHead } from './FigureHead'

/**
 * A cricketer in the team's kit, posed by role so the card reads at a glance:
 * batting stance, keeper's crouch, pace or spin release, or an all-rounder's
 * drive. The skeleton is lib/figurePose; this dresses it, in the looks lib/looks
 * makes up for them, the same as in the match. Left-handed batters are mirrored.
 * The match view gives its own pose and side, and carries the ball itself.
 */

const PAD = '#f3f5f8'
const WOOD = '#e2bf86'

/** Trousers hang loose over a thigh, a knee and a calf. */
const LEG: Girth[] = [[0, 6.8, 5.6], [0.3, 6.6, 6.1], [0.7, 4.9, 5.1], [1, 4.1, 4.5], [1.3, 4.8, 3.7], [1.65, 3.7, 3.2], [1.94, 3.3, 3.5]]
/** Shoulder, upper arm, elbow, the thick of the forearm, wrist. */
const ARM: Girth[] = [[0.3, 3, 3.1], [0.6, 2.8, 3.1], [1, 2.3, 2.5], [1.28, 2.6, 2.9], [1.6, 2, 2.2], [1.84, 1.5, 1.7], [1.92, 1.5, 1.7]]
const SLEEVE: Girth[] = [[0, 4.3, 4.3], [0.3, 4.3, 4.4], [0.72, 4, 4.3]]
const CUFF: Girth[] = [[0.63, 4.1, 4.35], [0.73, 4.05, 4.35]]

/** The way a bone points, as an SVG rotation: along it is +y, its front +x. */
const turn = (a: Point, b: Point) => (-Math.atan2(b.x - a.x, b.y - a.y) * 180) / Math.PI
const n = (v: number) => Math.round(v * 100) / 100
const place = (p: Point, deg = 0) => `translate(${n(p.x)} ${n(p.y)})${deg ? ` rotate(${n(deg)})` : ''}`

/** From the grip back to the wrist. */
const WRIST = 3.2

export function PlayerFigure({ card, pose, at, mirror: flip, noBall, ...svg }: {
  card: Pick<PlayerCard, 'id' | 'role' | 'bowlType' | 'batHand' | 'country'>
  pose?: PoseName
  /** How far through their action they are, 0 to 1. Without it they hold the pose. */
  at?: number
  /** Face left. Without it, left-handed batters do. */
  mirror?: boolean
  /** The bowler's hand is empty. */
  noBall?: boolean
} & Pick<SVGProps<SVGSVGElement>, 'className' | 'x' | 'y' | 'width' | 'height'>) {
  const id = useId()
  const kind = pose ?? poseFor(card)
  const p: Pose = at === undefined ? POSES[kind] : poseAt(kind, at)
  const j = jointsOf(p)
  const kit = KITS[card.country] ?? DEFAULT_KIT
  const look = lookOf(card.id)
  /** Slight or heavy. */
  const fat = 1 + look.build * 0.08
  const ball = noBall ? undefined : at === undefined ? j.ball && { at: j.ball, opacity: 1 } : actionBall(kind, at)
  const batting = !!p.bat
  const pads = !!p.pads
  const mirror = flip ?? (card.batHand === 'left' && batting)
  const round = `url(#${id}round)`

  /** A shape in its colour, then the light on it. */
  const solid = (d: string, fill: string) => (
    <>
      <path d={d} fill={fill} />
      <path d={d} fill={round} />
    </>
  )

  /** An arm or a leg: its shadow falls along the back of it and the light on its front. */
  const flesh = (strip: ReturnType<typeof limbShape>, fill: string) => (
    <>
      <path d={strip()} fill={fill} />
      <path d={strip(-1, -0.15)} fill="#000" opacity="0.13" />
      <path d={strip(-1, -0.55)} fill="#000" opacity="0.14" />
      <path d={strip(0.15, 0.7)} fill="#fff" opacity="0.08" />
    </>
  )

  const leg = (l: Limb, far: boolean, heel = 0) => {
    const cloth = far ? shade(kit.trousers, -0.28) : kit.trousers
    const shape = limbShape(l, LEG, fat)
    return (
      <g>
        <g transform={place(l.end, heel)}>
          <Shoe short={!!p.sideOn} trim={kit.trim} far={far} />
        </g>
        {flesh(shape, cloth)}
        <path d={shape(0.62, 0.8)} fill={kit.trim} opacity="0.8" />
        {/* Creases behind the knee, over it, and where the hem meets the shoe. */}
        <g transform={place(l.mid, turn(l.root, l.end))} stroke="#000" strokeOpacity="0.24" strokeWidth="0.7" fill="none" strokeLinecap="round">
          <path d="M-3.6 -1.4Q-1.4 -0.6 0.8 -1.8M-3.8 1.2Q-1.6 1.2 0.2 2.6M-3.4 -4.4Q-2 -3.4 -0.4 -4" />
        </g>
        {!pads && <path transform={place(l.end, turn(l.mid, l.end))} d="M-2.6 -5Q0 -3.8 2.4 -5.4M-2.4 -2.6Q0.4 -1.4 2.8 -2.8" stroke="#000" strokeOpacity="0.22" strokeWidth="0.6" fill="none" strokeLinecap="round" />}
        {pads && (
          <g transform={place(l.mid, turn(l.mid, l.end))}>
            <Pad far={far} light={round} />
          </g>
        )}
      </g>
    )
  }

  const arm = (l: Limb, far: boolean) => (
    <g>
      {flesh(limbShape(l, ARM, fat), far ? shade(look.skin, -0.22) : look.skin)}
      {flesh(limbShape(l, SLEEVE, fat), far ? shade(kit.shirt, -0.28) : kit.shirt)}
      <path d={limbShape(l, CUFF, fat)()} fill={kit.trim} />
      <path transform={place(l.root, turn(l.root, l.mid))} d="M-2.8 3.2Q-0.6 5 -1.4 8M3 5Q1.4 6.4 1.9 8.6" stroke="#000" strokeOpacity="0.2" strokeWidth="0.7" fill="none" strokeLinecap="round" />
    </g>
  )

  const hand = (l: Limb, far: boolean, bowls = false): ReactNode => {
    if (p.gloves === 'keeping') {
      return <g transform={place(l.end, turn(l.mid, l.end))}><KeepingGlove trim={kit.trim} far={far} light={round} /></g>
    }
    if (p.gloves) {
      return <g transform={place(l.end, j.bat && turn(j.bat.top, j.bat.toe))}><BattingGlove trim={kit.trim} far={far} /></g>
    }
    return (
      <g transform={`${place(l.end, turn(l.mid, l.end))}${bowls && p.wrist ? ` rotate(${n(p.wrist)} 0 ${-WRIST})` : ''}`}>
        <Hand skin={far ? shade(look.skin, -0.22) : look.skin} bowls={bowls} />
      </g>
    )
  }

  const chestOn = Math.abs(p.shoulder.x) > 4
  const s = chestOn ? 6.8 : 4.4 // half the chest, before the shoulders round off
  const hem = BONES.torso + 3
  const shirt = chestOn
    ? `M-3 -3Q0 -1.6 3 -3C${s - 1} -2.4 ${s + 2.2} -0.8 ${s + 2.4} 4C${s + 1.8} 11 6.8 14 6.6 20Q6.8 26 7.4 ${hem}Q0 ${hem + 1.8} -7.4 ${hem}Q-6.8 26 -6.6 20C-6.8 14 ${-s - 1.8} 11 ${-s - 2.4} 4C${-s - 2.2} -0.8 ${1 - s} -2.4 -3 -3Z`
    // From the side: a chest in front, the back hollow above the belt.
    : `M-3.2 -3Q0 -1.4 3.2 -2.8C5.2 -1.4 6.8 2.8 7 7.6C7 12 5.8 16 5.8 20C5.9 25 6.4 28 6.7 ${hem}Q0 ${hem + 1.8} -7.6 ${hem - 0.4}C-6.9 26.5 -5 23.5 -5.1 19.5C-5.3 15 -7.2 11.5 -7.2 6.5C-7 1.5 -5.6 -1.6 -3.2 -3Z`

  const torso = (
    <g>
      <g transform={place(j.hip, turn(j.neck, j.hip) * 0.6)}>{solid('M-4.6 -5H5.4Q7 1 5 5.4H-5Q-7 3 -4.6 -5Z', kit.trousers)}</g>
      <g transform={`${place(j.neck, turn(j.neck, j.hip))} scale(${n(fat)} 1)`}>
        {solid(shirt, kit.shirt)}
        {/* Side panels and badge in the trim colour, then the folds. */}
        <path d={`M${s + 1.8} 8C${s + 1.4} 12 5.4 15 5.3 20Q5.4 26 5.9 ${hem}L7.4 ${hem}Q6.8 26 6.7 20C6.9 14 ${s + 2.2} 11 ${s + 2.4} 5Z`} fill={kit.trim} opacity="0.9" />
        {chestOn && <path d={`M${-s - 1.8} 8C${-s - 1.4} 12 -5.4 15 -5.3 20Q-5.4 26 -5.9 ${hem}L-7.4 ${hem}Q-6.8 26 -6.7 20C-6.9 14 ${-s - 2.2} 11 ${-s - 2.4} 5Z`} fill={kit.trim} opacity="0.9" />}
        <circle cx={chestOn ? 3.6 : 2.4} cy="6" r="1.2" fill={kit.trim} />
        <path d="M-5.8 8Q-3.4 11 -3.6 15.4M5 11.6Q2.6 15.4 -0.4 16.4M-4.4 19.6Q-1.8 23.6 1.6 24.2M4.6 21.6Q3 25.6 -0.4 27.2M-5.6 25.6Q-3.6 28.4 -1 29.2" stroke="#000" strokeOpacity="0.2" strokeWidth="0.75" fill="none" strokeLinecap="round" />
        <path d="M4.6 13.6Q2.6 16.6 0.4 17.4M-3.6 19.4Q-1.4 22.2 1.6 22.8" stroke="#fff" strokeOpacity="0.14" strokeWidth="0.7" fill="none" strokeLinecap="round" />
      </g>
    </g>
  )

  const neckTurn = turn(j.head, j.neck)
  const neck = (
    <g transform={place(j.head, neckTurn)}>
      <path d="M-3.9 1C-3.5 4 -3.6 6 -4 8.4Q0 10.6 3.3 9C2.8 7.6 2.5 6 2.7 3.6Z" fill={shade(look.skin, -0.12)} />
      <path d="M-1.6 4Q0.2 6.6 1.6 9.6L3.3 9C2.8 7.6 2.5 6 2.7 3.6Z" fill="#000" opacity="0.16" />
    </g>
  )
  const collar = (
    <g transform={`${place(j.neck, turn(j.neck, j.hip))} scale(${n(fat)} 1)`}>
      {chestOn
        ? <path d="M-3.7 -3.6L-0.2 1.2L-2.6 2.6L-5 -1.8ZM3.7 -3.6L0.6 1.2L3 2.4L5 -1.8Z" fill={kit.trim} />
        : <path d="M-4.2 -3.6Q0 -1.2 3.4 -3.6L4.6 -0.4L2.8 1.4Q-1 0.6 -4.8 -1.4Z" fill={kit.trim} />}
      <path d={chestOn ? 'M0.2 1.2V6.4' : 'M3.6 1V6.2'} stroke="#000" strokeOpacity="0.3" strokeWidth="0.5" />
    </g>
  )
  const head = (
    // The eyes stay level however far the back leans.
    <g transform={place(j.head, neckTurn * 0.25)}>
      <FigureHead look={look} helmeted={p.gear === 'helmet'} kit={kit} light={round} />
    </g>
  )

  const feet = [p.rightFoot.x, p.leftFoot.x]

  return (
    <svg viewBox="0 0 100 120" {...svg} aria-hidden>
      <defs>
        <radialGradient id={`${id}ground`}>
          <stop offset="0" stopColor="#000" stopOpacity="0.42" />
          <stop offset="1" stopColor="#000" stopOpacity="0" />
        </radialGradient>
        {/* Light from the front, a dark back edge and a thin rim. */}
        <linearGradient id={`${id}round`}>
          <stop offset="0" stopColor="#000" stopOpacity="0.36" />
          <stop offset="0.38" stopColor="#000" stopOpacity="0.06" />
          <stop offset="0.68" stopColor="#fff" stopOpacity="0.24" />
          <stop offset="1" stopColor="#000" stopOpacity="0.14" />
        </linearGradient>
      </defs>
      <g transform={mirror ? 'translate(100 0) scale(-1 1)' : undefined}>
        <ellipse cx={(feet[0] + feet[1]) / 2 + 3} cy="111" rx={Math.abs(feet[1] - feet[0]) / 2 + 13} ry="4" fill={`url(#${id}ground)`} />
        {batting ? (
          <>
            {leg(j.right.leg, true, p.rightHeel)}
            {leg(j.left.leg, false, p.leftHeel)}
            {torso}
            {neck}
            {collar}
            {head}
            {arm(j.right.arm, false)}
            {arm(j.left.arm, false)}
            {j.bat && <g transform={place(j.bat.top, turn(j.bat.top, j.bat.toe))}><Bat trim={kit.trim} light={round} /></g>}
            {hand(j.right.arm, false)}
            {hand(j.left.arm, false)}
            {ball && <Ball {...ball} />}
          </>
        ) : (
          <>
            {arm(j.left.arm, true)}
            {hand(j.left.arm, true)}
            {leg(j.left.leg, true, p.leftHeel)}
            {leg(j.right.leg, false, p.rightHeel)}
            {torso}
            {/* The bowling arm goes up past the far side of the face, so you still see it. */}
            {kind === 'keeper' && <>{neck}{collar}{head}</>}
            {ball && <Ball {...ball} />}
            {arm(j.right.arm, false)}
            {hand(j.right.arm, false, kind !== 'keeper')}
            {kind !== 'keeper' && <>{neck}{collar}{head}</>}
          </>
        )}
      </g>
    </svg>
  )
}

/**
 * A bare hand, 0,0 at its grip and the wrist above: half closed, or with the
 * first two fingers along the ball.
 */
function Hand({ skin, bowls }: { skin: string; bowls: boolean }) {
  const line = { stroke: '#000', strokeOpacity: 0.28, strokeWidth: 0.35, fill: 'none', strokeLinecap: 'round' } as const
  if (bowls) {
    return (
      <g>
        <path d="M-1.5 -3.8C-2.4 -2 -2.7 -0.4 -2.5 1.4Q0 2.6 2.5 1.2C2.6 -0.6 2.2 -2.2 1.7 -3.8Z" fill={skin} />
        <path d="M-1.7 0.8Q-2 3.6 -1.1 6M0.5 0.8Q0.9 3.8 0.8 6.2" stroke={shade(skin, -0.25)} strokeWidth="1.75" fill="none" strokeLinecap="round" />
        <path d="M-1.7 0.8Q-2 3.6 -1.1 6M0.5 0.8Q0.9 3.8 0.8 6.2M2 -0.4Q3.3 0.8 3 2.8" stroke={skin} strokeWidth="1.35" fill="none" strokeLinecap="round" />
        <path d="M-2.2 -0.4Q-0.4 0.4 1.4 -0.4" {...line} />
      </g>
    )
  }
  return (
    <g>
      <path d="M-1.5 -3.8C-2.5 -1.8 -2.7 0.2 -2.4 1.8C-2.4 4.2 -1.2 5.6 0.6 5.4C2.2 5.2 2.5 3.8 2.2 2.4C2.5 0.6 2.2 -2 1.7 -3.8Z" fill={skin} />
      <path d="M1.7 -1.6Q3.6 -0.4 3 2.2Q2.6 3.2 1.8 2.6Q1.9 1 1.2 0.2Z" fill={shade(skin, -0.1)} />
      <path d="M-1.2 1.6Q-1.4 3.6 -0.8 5M0 1.7Q0 3.8 0.4 5.2M1.1 2.6Q1.2 4 1.4 5M-1.9 1.5Q-0.4 2.2 1 1.6" {...line} />
    </g>
  )
}

/** A batting or keeping pad on the shin: straps behind, knee roll, ridges down the front. */
function Pad({ far, light }: { far: boolean; light: string }) {
  const shape = 'M-3.6 -8Q0.8 -10.4 5 -8L6 1L5.4 19Q4.8 23 0.8 23Q-3.2 23 -3.8 19L-4.6 1Z'
  return (
    <g>
      <path d="M-5.4 6.4H-3M-5 13H-3M-4.5 18.6H-3" stroke="#6b7686" strokeWidth="1.5" strokeLinecap="round" />
      <path d={shape} fill={far ? shade(PAD, -0.2) : PAD} stroke="#5d6878" strokeOpacity="0.55" strokeWidth="0.5" />
      <path d={shape} fill={light} opacity="0.85" />
      <path d="M-4.2 -3Q0.8 -1.4 5.7 -3M-4.5 0.4Q0.8 2 6 0.4M-4.5 3.8Q0.8 5.4 5.9 3.8" stroke="#8b96a6" strokeWidth="0.7" fill="none" />
      <path d="M-1.7 5.6V21.6M1.1 5.8V22.2M3.7 5.4V21.4" stroke="#9aa5b4" strokeWidth="0.6" />
    </g>
  )
}

/** Held on the handle: rolls of padding over the fingers, a thumb and a cuff. */
function BattingGlove({ trim, far }: { trim: string; far: boolean }) {
  const white = far ? shade(PAD, -0.15) : PAD
  return (
    <g stroke="#5d6878" strokeOpacity="0.6" strokeWidth="0.4">
      <rect x="-3.6" y="-3.3" width="7.4" height="6.8" rx="2.4" fill={white} />
      {[-2.9, -0.95, 1].map((y) => <rect key={y} x="-1" y={y} width="5.4" height="1.9" rx="0.95" fill="#fff" />)}
      <rect x="-3.7" y="-2.6" width="1.9" height="5.2" rx="0.9" fill={trim} stroke="none" />
    </g>
  )
}

/** A keeper's glove, webbed between thumb and finger. */
function KeepingGlove({ trim, far, light }: { trim: string; far: boolean; light: string }) {
  const shape = 'M-3 -3.6L3 -3.6Q5.6 -1 5.4 3Q5.2 7.4 1.4 8Q-3.8 8 -4.8 3.4Q-5 -0.6 -3 -3.6Z'
  return (
    <g>
      <path d={shape} fill={far ? shade(PAD, -0.22) : PAD} stroke="#4b5563" strokeOpacity="0.6" strokeWidth="0.5" />
      <path d={shape} fill={light} opacity="0.7" />
      <path d="M-3 -3.6L3 -3.6L3.8 -1.4L-3.9 -1.4Z" fill={trim} />
      <path d="M-1.8 1.4V7M0.6 1.2V7.4M2.9 1.2V6.4" stroke="#7c8797" strokeWidth="0.6" strokeLinecap="round" />
    </g>
  )
}

/** Handle at the top, 46 long: grip, splice, spine and a maker's band. */
function Bat({ trim, light }: { trim: string; light: string }) {
  const blade = 'M-1.3 13.4C-1.5 16 -4.1 16 -4.2 19L-4.5 42.6Q-4.3 45.8 0 46Q4.3 45.8 4.5 42.6L4.2 19C4.1 16 1.5 16 1.3 13.4Z'
  return (
    <g>
      <path d={blade} fill={WOOD} stroke="#6e4d22" strokeOpacity="0.65" strokeWidth="0.5" />
      <path d={blade} fill={light} opacity="0.8" />
      <path d="M-2.4 20V43.6M2.2 21V43.8M0.9 34V44.4" stroke="#a9803f" strokeOpacity="0.5" strokeWidth="0.35" />
      <path d="M-4.2 21L4.2 21L4.3 27.4L-4.3 27.4Z" fill={trim} opacity="0.92" />
      <path d="M-3 25.6L0 22.6L3 25.6" stroke="#fff" strokeWidth="0.9" fill="none" />
      <path d="M0 14.6L-1.5 19H1.5Z" fill="#b98d4c" />
      <rect x="-1.45" y="0" width="2.9" height="14" rx="1.3" fill="#262d38" />
      <path d="M-1.4 2.6L1.4 1.8M-1.4 5L1.4 4.2M-1.4 7.4L1.4 6.6M-1.4 9.8L1.4 9M-1.4 12.2L1.4 11.4" stroke="#fff" strokeOpacity="0.28" strokeWidth="0.45" />
    </g>
  )
}

/** The ankle at 0,0 and the ground 4.6 below it. Short when it points at you. */
function Shoe({ short, trim, far }: { short: boolean; trim: string; far: boolean }) {
  const upper = short
    ? 'M-3 -1.6L3 -1.6Q5.2 1.4 5.2 3.6H-4.2Q-4.4 1 -3 -1.6Z'
    : 'M-3.2 -1.8L2.9 -1.8Q5 0.6 8.8 1.4Q10.8 2.2 10.6 3.7H-4Q-4.6 0.6 -3.2 -1.8Z'
  return (
    <g>
      <path d={upper} fill={far ? '#cdd4dd' : '#f4f6f9'} stroke="#4b5563" strokeOpacity="0.5" strokeWidth="0.4" />
      <path d={short ? 'M-4.4 3.4H5.4V4.7H-4.2Z' : 'M-4.2 3.5H10.8Q10.8 4.8 9.6 4.8H-3.6Z'} fill="#2b3340" />
      <path d={short ? 'M-2.4 0.8L3.4 0.8' : 'M-1 2.8L1.6 -0.6M1.8 3L3.8 0.4'} stroke={trim} strokeWidth="1.1" strokeLinecap="round" />
    </g>
  )
}

/** The match's white ball, seam up. */
function Ball({ at, opacity }: { at: Point; opacity: number }) {
  return (
    <g transform={place(at)} opacity={opacity < 1 ? opacity : undefined}>
      <circle r="2.7" fill="#fff" stroke="#3b4450" strokeWidth="0.5" />
      <path d="M-0.7 -2.5Q0.5 0 -0.7 2.5M0.7 -2.5Q1.9 0 0.7 2.5" stroke="#6b7686" strokeWidth="0.4" fill="none" />
    </g>
  )
}
