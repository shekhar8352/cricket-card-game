import { useId, type ReactNode, type SVGProps } from 'react'
import type { PlayerCard } from '../../types/engine'
import { actionBall, poseAt } from '../../lib/figureMotion'
import { DEFAULT_KIT, KITS, SKIN, shade, type Kit } from '../../lib/kits'
import { BONES, POSES, jointsOf, poseFor, type Limb, type Point, type Pose, type PoseName } from '../../lib/figurePose'

/**
 * A cricketer in the team's kit, posed by role so the card reads at a glance:
 * batting stance, keeper's crouch, pace or spin release, or an all-rounder's
 * drive. The skeleton is lib/figurePose; this dresses it. Every face is the
 * same made-up one, never a real player's. Left-handed batters are mirrored.
 * The match view gives its own pose and side, and carries the ball itself.
 */

const HAIR = '#241a14'
const PAD = '#f3f5f8'
const WOOD = '#e2bf86'
const STEEL = '#c9d1db'

/** The way a bone points, as an SVG rotation: along it is +y, its front +x. */
const turn = (a: Point, b: Point) => (-Math.atan2(b.x - a.x, b.y - a.y) * 180) / Math.PI
const n = (v: number) => Math.round(v * 100) / 100
const place = (p: Point, deg = 0) => `translate(${n(p.x)} ${n(p.y)})${deg ? ` rotate(${n(deg)})` : ''}`

/** A rounded limb down +y, from radius a to radius b, swelling at the back by calf. */
const taper = (a: number, b: number, len: number, calf = 0) =>
  `M${-a} 0A${a} ${a} 0 0 1 ${a} 0Q${n((a + b) / 2 + 0.3)} ${n(len * 0.4)} ${b} ${len}A${b} ${b} 0 0 1 ${-b} ${len}Q${n(-(a + b) / 2 - 0.3 - calf)} ${n(len * 0.4)} ${-a} 0Z`

export function PlayerFigure({ card, pose, at, mirror: flip, noBall, ...svg }: {
  card: Pick<PlayerCard, 'role' | 'bowlType' | 'batHand' | 'country'>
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

  const leg = (l: Limb, far: boolean, heel = 0) => {
    const cloth = far ? shade(kit.trousers, -0.28) : kit.trousers
    return (
      <g>
        <g transform={place(l.end, heel)}>
          <Shoe short={!!p.sideOn} trim={kit.trim} far={far} />
        </g>
        <g transform={place(l.mid, turn(l.mid, l.end))}>
          {solid(taper(4.6, 3.1, BONES.shin, 1.3), cloth)}
        </g>
        <g transform={place(l.root, turn(l.root, l.mid))}>
          {solid(taper(5.9, 4.7, BONES.thigh, 0.5), cloth)}
          <path d={`M4.6 1Q4.9 12 3.6 ${BONES.thigh - 1}`} stroke={kit.trim} strokeWidth="0.9" fill="none" opacity="0.75" />
        </g>
        {pads && (
          <g transform={place(l.mid, turn(l.mid, l.end))}>
            <Pad far={far} light={round} />
          </g>
        )}
      </g>
    )
  }

  const arm = (l: Limb, far: boolean) => {
    const cloth = far ? shade(kit.shirt, -0.28) : kit.shirt
    const skin = far ? shade(SKIN, -0.22) : SKIN
    return (
      <g>
        <g transform={place(l.mid, turn(l.mid, l.end))}>
          {solid(taper(2.7, 1.9, BONES.foreArm - 1.5, 0.3), skin)}
        </g>
        <g transform={place(l.root, turn(l.root, l.mid))}>
          {solid(taper(3, 2.6, BONES.upperArm), skin)}
          {solid(`M-4.3 0A4.3 4.3 0 0 1 4.3 0L4.1 10.6Q0 11.8 -4.1 10.6Z`, cloth)}
          <path d="M-4.1 9.5Q0 10.7 4.1 9.5" stroke={kit.trim} strokeWidth="1.3" fill="none" />
          <path d="M-2.6 3.4Q-0.6 5 -1.2 8M2.9 5Q1.4 6.4 1.9 8.4" stroke="#000" strokeOpacity="0.2" strokeWidth="0.7" fill="none" strokeLinecap="round" />
        </g>
      </g>
    )
  }

  const hand = (l: Limb, far: boolean): ReactNode => {
    if (p.gloves === 'keeping') {
      return <g transform={place(l.end, turn(l.mid, l.end))}><KeepingGlove trim={kit.trim} far={far} light={round} /></g>
    }
    if (p.gloves) {
      return <g transform={place(l.end, j.bat && turn(j.bat.top, j.bat.toe))}><BattingGlove trim={kit.trim} far={far} /></g>
    }
    return (
      <g transform={place(l.end, turn(l.mid, l.end))}>
        <path d="M-2.1 -1.6Q-2.6 2.6 -0.6 3.2Q2.2 3.4 2.3 0.4L1.9 -1.8Z" fill={far ? shade(SKIN, -0.22) : SKIN} />
        <path d="M-0.4 1V3M0.9 0.8V2.8" stroke="#000" strokeOpacity="0.25" strokeWidth="0.4" />
      </g>
    )
  }

  const chestOn = Math.abs(p.shoulder.x) > 4
  const s = chestOn ? 6.8 : 4.4 // half the chest, before the shoulders round off
  const hem = BONES.torso + 3
  const shirt = `M-2.8 -3Q0 -1.6 2.8 -3C${s} -2.6 ${s + 2.4} -0.6 ${s + 2.4} 4C${s + 2.2} 11 6.9 14 6.7 20Q6.8 26 7.4 ${hem}Q0 ${hem + 1.8} -7.4 ${hem}Q-6.8 26 -6.7 20C-6.9 14 ${-s - 2.2} 11 ${-s - 2.4} 4C${-s - 2.4} -0.6 ${-s} -2.6 -2.8 -3Z`

  const torso = (
    <g>
      <g transform={place(j.hip, turn(j.neck, j.hip) * 0.6)}>{solid('M-6.6 -4H6.6Q7.4 2 5 5.4H-5Q-7.4 2 -6.6 -4Z', kit.trousers)}</g>
      <g transform={place(j.neck, turn(j.neck, j.hip))}>
        {solid(shirt, kit.shirt)}
        {/* Side panels, collar and badge in the trim colour, then the folds. */}
        <path d={`M${s + 1.8} 8C${s + 1.4} 12 5.4 15 5.3 20Q5.4 26 5.9 ${hem}L7.4 ${hem}Q6.8 26 6.7 20C6.9 14 ${s + 2.2} 11 ${s + 2.4} 5Z`} fill={kit.trim} opacity="0.9" />
        {chestOn && <path d={`M${-s - 1.8} 8C${-s - 1.4} 12 -5.4 15 -5.3 20Q-5.4 26 -5.9 ${hem}L-7.4 ${hem}Q-6.8 26 -6.7 20C-6.9 14 ${-s - 2.2} 11 ${-s - 2.4} 5Z`} fill={kit.trim} opacity="0.9" />}
        <path d="M-3.2 -3Q0 1.8 3.2 -3" stroke={kit.trim} strokeWidth="1.5" fill="none" />
        <circle cx={chestOn ? 3.6 : 2.4} cy="6" r="1.2" fill={kit.trim} />
        <path d="M-4.6 16Q-0.6 18.6 3.8 17M-5 21.6Q0 24.6 4.6 21.8M-3.6 26.4Q0.4 28 3.4 26.8M-5.6 9Q-3.4 11.6 -3.8 14" stroke="#000" strokeOpacity="0.2" strokeWidth="0.8" fill="none" strokeLinecap="round" />
        <path d="M-3.6 14.8Q0 17 3.4 15.6M-4 20.2Q0 22.8 3.8 20.4" stroke="#fff" strokeOpacity="0.14" strokeWidth="0.7" fill="none" strokeLinecap="round" />
      </g>
    </g>
  )

  const neckTurn = turn(j.head, j.neck)
  const head = (
    <g>
      <g transform={place(j.head, neckTurn)}>
        <path d="M-3 3L-3.2 9.4Q0 11.4 3.2 9.4L3 3Z" fill={shade(SKIN, -0.2)} />
      </g>
      {/* The eyes stay level however far the back leans. */}
      <g transform={place(j.head, neckTurn * 0.25)}>
        <Head gear={p.gear} kit={kit} light={round} />
      </g>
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
            {kind === 'keeper' && head}
            {ball && <Ball {...ball} />}
            {arm(j.right.arm, false)}
            {hand(j.right.arm, false)}
            {kind !== 'keeper' && head}
          </>
        )}
      </g>
    </svg>
  )
}

function Head({ gear, kit, light }: { gear: 'helmet' | 'cap'; kit: Kit; light: string }) {
  const face = 'M-5.4 -2.6C-5.4 -8 5 -8 5.3 -2.4L5.5 -0.4L6.7 1.5Q6.6 2.2 5.6 2.2L5.4 4.2Q4.9 7 2 7.2Q-1.6 7 -3.8 4Z'
  return (
    <g>
      <path d={face} fill={SKIN} />
      <path d={face} fill={light} opacity="0.8" />
      {/* Brow, eye and mouth: enough for a face, not for anyone's. */}
      <path d="M2.6 -1.1L5 -0.9" stroke={HAIR} strokeWidth="0.8" strokeLinecap="round" />
      <circle cx="3.9" cy="0.4" r="0.62" fill="#1a1310" />
      <path d="M3.4 4.3Q4.4 4.7 5.2 4.2" stroke="#6b3f2a" strokeWidth="0.6" fill="none" strokeLinecap="round" />
      {gear === 'helmet' ? (
        <>
          <path d="M-6.9 0.6C-8 -11.4 5.8 -12.2 6.9 -2.6L6.8 -1.7L-0.6 -1.2L-0.9 4.4Q-4.8 5 -5.8 3Z" fill={kit.helmet} />
          <path d="M-6.9 0.6C-8 -11.4 5.8 -12.2 6.9 -2.6L6.8 -1.7L-0.6 -1.2L-0.9 4.4Q-4.8 5 -5.8 3Z" fill={light} />
          <path d="M-4 -6.6Q-0.4 -9.6 3.4 -7" stroke="#fff" strokeOpacity="0.4" strokeWidth="1.1" fill="none" strokeLinecap="round" />
          <path d="M0.4 -2.9L9.6 -1.9Q10.4 -1.1 9.3 -0.8L0 -1Z" fill={shade(kit.helmet, 0.35)} />
          <circle cx="3" cy="-5" r="1.35" fill={kit.trim} />
          <path d="M-0.8 0.9Q5 0.7 8.5 1.4M-0.8 2.9Q5 3 8.2 3.6M-0.8 4.5Q3.6 6.4 7.2 6M8.8 -0.6Q9 3 7.2 6M5.4 -0.8Q6 3 4.6 6.2" stroke={STEEL} strokeWidth="0.7" fill="none" strokeLinecap="round" />
        </>
      ) : (
        <>
          <path d="M-5.6 -3Q-6.6 1.4 -4.4 4L-2.6 3.6L-1.6 -2.4Z" fill={HAIR} />
          <path d="M-6.2 -2.4C-6.8 -10.2 4.8 -10.8 5.9 -3.2Q0 -4.4 -6.2 -2.4Z" fill={kit.helmet} />
          <path d="M-6.2 -2.4C-6.8 -10.2 4.8 -10.8 5.9 -3.2Q0 -4.4 -6.2 -2.4Z" fill={light} />
          <path d="M2.4 -3.8Q8 -4.4 11.2 -1.8Q11 -1 9.8 -1.2Q6 -2.6 2.2 -2.4Z" fill={shade(kit.helmet, 0.3)} />
          <circle cx="2.6" cy="-5.6" r="1.25" fill={kit.trim} />
          <path d="M-1.9 0.6Q-3.4 0 -3.2 2Q-2.8 3.4 -1.7 2.8" fill={shade(SKIN, -0.12)} />
        </>
      )}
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
