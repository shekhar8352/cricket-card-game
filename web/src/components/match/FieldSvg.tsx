import type { CSSProperties } from 'react'
import type { BallEvent, FieldPlan } from '../../types/engine'
import { DELIVERY_MS, FIELD_ZONES, RUN_UP, ballScene, ballTiming, resultColor, walkOff, type BallScene, type FieldZone } from '../../lib/ballScene'
import { BAT, DEEP, FAR_STUMPS, KEEPER, RELEASE, ROPE, STUMPS, ballTarget, fieldSpots, mirrorX, type Point } from '../../lib/fieldShape'

/** idle: no ball on show. live: being bowled or in the air. review: with the umpire. settled: it counts. */
export type BallPhase = 'idle' | 'live' | 'review' | 'settled'

const LABEL: Record<string, string> = {
  fine_leg: 'fine leg', square_leg: 'square leg', midwicket: 'midwicket', long_on: 'long on', long_off: 'long off',
  cover: 'cover', point: 'point', third_man: 'third man', keeper: 'the keeper', pitch: 'the pitch',
}

function caption(ball: BallEvent | undefined, phase: BallPhase) {
  if (!ball || phase === 'idle') return 'The field, waiting for the next ball'
  if (phase === 'live') return 'The ball is in play'
  if (phase === 'review') return 'A close call, waiting for the decision'
  const zone = LABEL[ball.shot.zone] ?? 'the field'
  if (ball.outcome === 'wicket') return `Wicket. The ball went to ${zone}`
  if (ball.outcome === 'four') return `Four. The ball went to ${zone}`
  if (ball.outcome === 'six') return `Six. The ball went to ${zone}`
  if (ball.chance && !ball.chance.converted) return `Chance dropped at ${zone}`
  if (ball.fieldingSave) return `Runs saved at ${zone}`
  return `${ball.runs} run${ball.runs === 1 ? '' : 's'} to ${zone}`
}

const WHITE = '#ffffff'
/** Navy with a pale rim, so the ball is the only bright thing that moves. */
const FIELDER = { fill: '#12344d', stroke: '#eaffef', strokeWidth: 1.2 }

const at = (p: Point): CSSProperties => ({ transform: `translate(${p.x}px, ${p.y}px)` })
const dist = (a: Point, b: Point) => Math.hypot(a.x - b.x, a.y - b.y)

/** Where a fielder stops to meet the ball: just beyond it, so the ball stays in view. */
function meet(target: Point, scene: BallScene): Point {
  const d = dist(BAT, target) || 1
  const by = scene.end === 'rope' ? -9 : scene.end === 'over_rope' ? -17 : 4
  return { x: target.x + ((target.x - BAT.x) / d) * by, y: target.y + ((target.y - BAT.y) / d) * by }
}

function Stumps({ at: p, broken }: { at: Point; broken: boolean }) {
  return (
    <g transform={`translate(${p.x} ${p.y})`} stroke={broken ? '#ffd166' : '#fff8e1'} strokeWidth="1.1" strokeLinecap="round">
      {[-1, 0, 1].map((i) => <line key={i} x1={i * 2} x2={i * 2} y1="-3" y2="2" transform={broken ? `translate(${i * 2.5} 0) rotate(${i * 32})` : undefined} />)}
    </g>
  )
}

/**
 * A batter, seen from above. It runs down while the ball is hit, then back up for the next run, and so on.
 * out: walks off, fading once the wicket has counted (at once when nothing moves).
 */
function Batter({ x, y, run, crossings, ms, out = false, moving = false }: { x: number; y: number; run: number; crossings: number; ms: number; out?: boolean; moving?: boolean }) {
  return (
    <g transform={`translate(${x} ${y})`} style={walkOff(out, moving)}>
      <g
        className={crossings ? 'field-run' : undefined}
        style={{ '--run': `${run}px`, animationDuration: `${ms / Math.max(1, crossings)}ms`, animationIterationCount: crossings } as CSSProperties}
      >
        <line x1="0" y1="0" x2={run > 0 ? -4 : 4} y2={run > 0 ? 3 : -3} stroke="#e3bd7d" strokeWidth="1.6" strokeLinecap="round" />
        <circle r="2.7" fill="#fff" stroke="#0d3b24" strokeWidth="0.9" />
      </g>
    </g>
  )
}

/** The field from above: the ball is bowled, hit and fielded, and only a settled ball shows what it came to. */
export function FieldSvg({ ball, phase, contacted, moving, plan, powerplay, leftHanded, speed, aim, hidden, caption: says }: {
  ball?: BallEvent
  phase: BallPhase
  /** The ball has reached the batter. */
  contacted: boolean
  /** This ball was watched, so it moves; otherwise it is drawn where it ended. */
  moving: boolean
  plan?: FieldPlan
  powerplay?: boolean
  leftHanded: boolean
  speed: 1 | 2
  /** While you pick how to bat: how far from the centre you aim. */
  aim?: number
  /** While you bat: their field is not known yet, so the fielders are faint. */
  hidden?: boolean
  /** What the drawing shows, when it isn't a ball. */
  caption?: string
}) {
  const spots = fieldSpots(plan, !!powerplay, leftHanded)
  const onField = phase === 'idle' ? undefined : ball
  const scene = onField && contacted ? ballScene(onField) : null
  const settled = phase === 'settled'
  const label = says ?? caption(ball, phase)

  const deliveryMs = moving ? DELIVERY_MS / speed : 0
  const flightMs = moving && onField ? (ballTiming(onField).stage - DELIVERY_MS) / speed : 0
  const runs = onField?.runs ?? 0
  const target = scene && ballTarget(scene, spots, leftHanded, runs)
  const runOut = scene?.end === 'run_out'
  const color = settled && onField ? resultColor(onField) : WHITE
  const boundary = settled && (onField?.outcome === 'four' || onField?.outcome === 'six')
  const wicket = settled ? onField?.dismissal?.type : undefined
  const dropped = settled && !!onField?.chance && !onField.chance.converted
  const ballKey = onField ? `${onField.innings}-${onField.seq}` : ''
  // A run out is one run more than counted: the one that didn't make it.
  const crossings = scene && (scene.end === 'runs' || scene.end === 'run_out' || scene.end === 'dropped') ? Math.min(3, runs + (runOut ? 1 : 0)) : 0

  const ground = target && `M ${BAT.x} ${BAT.y} L ${target.x} ${target.y}`
  const path = target && scene && (scene.air
    ? `M ${BAT.x} ${BAT.y} Q ${(BAT.x + target.x) / 2} ${(BAT.y + target.y) / 2 - (scene.to ? 46 : 8)} ${target.x} ${target.y}`
    : runOut ? `${ground} L ${FAR_STUMPS.x} ${FAR_STUMPS.y}` : ground)
  const travel = (p: string, delay = 0): CSSProperties => ({
    offsetPath: `path('${p}')`,
    animationDuration: `${flightMs}ms`,
    animationDelay: `${moving ? delay / speed : 0}ms`,
    ...(runOut && target ? { '--pickup': `${(100 * dist(BAT, target)) / (dist(BAT, target) + dist(target, FAR_STUMPS))}%` } : {}),
  } as CSSProperties)
  const ballClass = runOut ? 'field-ball field-throw' : scene?.air ? 'field-ball field-lofted' : 'field-ball'
  // Where a wicket fell, when it wasn't caught in the field.
  const fell = !wicket || scene?.end === 'caught' ? undefined : runOut ? FAR_STUMPS : wicket === 'stumped' ? STUMPS : target
  // Who made something of it in the field: a catch, a drop or a save.
  const ringed = settled && (scene?.end === 'caught' || dropped || !!onField?.fieldingSave)
  // A drop is named on its moment card, so only a save is labelled here.
  const note = settled && target && !dropped && onField?.fieldingSave ? 'SAVED' : ''

  const batterX = leftHanded ? 95 : 105

  return (
    <svg viewBox="0 0 200 200" className="w-full max-w-md mx-auto overflow-visible drop-shadow-[0_4px_8px_rgba(0,0,0,0.25)]" role="img" aria-label={label}>
      <title>{label}</title>
      <defs>
        <radialGradient id="grass" cx="50%" cy="45%" r="60%">
          <stop offset="0" stopColor="#23a35f" />
          <stop offset="1" stopColor="#0d5c33" />
        </radialGradient>
        <pattern id="mow" width="20" height="200" patternUnits="userSpaceOnUse">
          <rect width="10" height="200" fill="rgba(255,255,255,0.045)" />
        </pattern>
      </defs>
      <circle cx="100" cy="100" r="96" fill="url(#grass)" />
      <circle cx="100" cy="100" r="96" fill="url(#mow)" />
      <circle cx="100" cy="100" r={ROPE} fill="none" stroke="rgba(255,255,255,0.75)" strokeWidth="1.5" />
      {boundary && <circle key={`rope-${ballKey}`} cx="100" cy="100" r={ROPE} fill="none" stroke={color} strokeWidth="4" className="field-rope" />}
      <circle cx="100" cy="100" r="52" fill="none" stroke="rgba(255,255,255,0.35)" strokeWidth="1" strokeDasharray="3 4" />
      <rect x="93" y="70" width="14" height="44" rx="2" fill="#c8a978" stroke="rgba(255,255,255,0.5)" strokeWidth="0.6" />
      <line x1="92" y1="77" x2="108" y2="77" stroke="#fff" strokeWidth="0.8" />
      <line x1="92" y1="107" x2="108" y2="107" stroke="#fff" strokeWidth="0.8" />

      {FIELD_ZONES.map((z) => (
        <text key={z} x={mirrorX(DEEP[z].x, leftHanded)} y={DEEP[z].y + 10} textAnchor="middle" fontSize="6" fill="rgba(255,255,255,0.6)">{LABEL[z]}</text>
      ))}
      {powerplay && <text x="100" y="196" textAnchor="middle" fontSize="7" fontWeight="700" fill="#ffd166" stroke="#0d3b24" strokeWidth="2" paintOrder="stroke">POWERPLAY: 2 FIELDERS OUT</text>}

      {/* What the ball came to, once it has settled. */}
      {settled && path && !runOut && (
        <path key={`trail-${ballKey}`} d={path} fill="none" stroke={color} strokeWidth="2" strokeLinecap="round" strokeDasharray={scene?.air ? '4 3' : undefined} className="field-trail" />
      )}

      {/* The keeper, the bowler and the eight zones' fielders. */}
      <circle r="3" {...FIELDER} style={at(KEEPER)} />
      <g key={`bowler-${ballKey}`} transform={`translate(${leftHanded ? 104 : 96} 117)`}>
        <circle r="3" {...FIELDER} className={phase === 'live' ? 'field-runup' : undefined} style={{ animationDuration: `${deliveryMs * RUN_UP}ms` }} />
      </g>
      {aim != null && (
        // Your aim: a ring as far out as you mean to hit, grown from the centre.
        <g style={{ transform: `translate(100px, 100px) scale(${aim / 10})`, transition: 'transform 300ms ease-in-out' }} data-aim={aim}>
          <circle r="10" fill="rgba(255,176,32,0.12)" stroke="#ffb020" strokeWidth="2.4" strokeDasharray="6 4" vectorEffect="non-scaling-stroke" />
        </g>
      )}
      {FIELD_ZONES.map((z: FieldZone) => {
        const chasing = !!target && scene?.to === z
        return (
          <g
            key={z}
            data-zone={z}
            opacity={hidden ? 0.35 : undefined}
            style={{
              ...at(chasing ? meet(target, scene) : spots[z]),
              transition: `transform ${chasing ? flightMs * (runOut ? 0.5 : 1) : 300}ms ${chasing ? 'cubic-bezier(0.3, 0.1, 0.4, 1)' : 'ease-in-out'}`,
            }}
          >
            {chasing && ringed && <circle r="7" fill="none" stroke={color} strokeWidth="1.4" className="field-trail" />}
            <circle r={chasing ? 3.8 : 3.2} {...FIELDER} />
          </g>
        )
      })}

      <g key={`batters-${ballKey}`}>
        <Batter x={batterX} y={78} run={29} crossings={crossings} ms={flightMs} out={!!wicket} moving={moving} />
        <Batter x={200 - batterX} y={107} run={-29} crossings={crossings} ms={flightMs} />
      </g>

      {onField && !contacted && (
        <circle
          key={`delivery-${ballKey}`} r="2.4" fill={WHITE} className="field-delivery"
          style={{ offsetPath: `path('M ${RELEASE.x} ${RELEASE.y} L ${BAT.x} ${BAT.y}')`, animationDuration: `${deliveryMs * (1 - RUN_UP)}ms`, animationDelay: `${deliveryMs * RUN_UP}ms` }}
        />
      )}
      {path && ground && scene && (
        <g key={`flight-${ballKey}`}>
          {scene.air && <ellipse rx="2.6" ry="1.6" fill="#000" opacity="0.35" className="field-ball" style={travel(ground)} />}
          {phase === 'live' && [90, 60, 30].map((d, i) => (
            <circle key={d} r="2.2" fill={WHITE} opacity={0.12 + i * 0.12} className={ballClass} style={travel(path, d)} />
          ))}
          <g className={ballClass} style={travel(path)}>
            {/* A dropped catch pops out of the fielder's hands and falls back. */}
            <g className={dropped ? 'field-spill' : undefined}>
              <circle r="3" fill={color} stroke="#0d3b24" strokeWidth="0.6" className={scene.air ? 'field-rise' : undefined} style={{ animationDuration: `${flightMs}ms` }} />
            </g>
          </g>
        </g>
      )}
      {/* Over the ball, so a broken wicket shows. */}
      <Stumps at={STUMPS} broken={wicket === 'bowled' || wicket === 'stumped'} />
      <Stumps at={FAR_STUMPS} broken={wicket === 'run_out'} />
      {fell && <circle key={`fell-${ballKey}`} cx={fell.x} cy={fell.y} r="9" fill="none" stroke={color} strokeWidth="1.6" className="field-trail" />}

      {note && target && (
        <text x={Math.max(26, Math.min(174, target.x))} y={Math.max(12, target.y - 10)} textAnchor="middle" fontSize="9" fontWeight="700" fill="#fff" stroke="#0d3b24" strokeWidth="2" paintOrder="stroke">{note}</text>
      )}
    </svg>
  )
}
