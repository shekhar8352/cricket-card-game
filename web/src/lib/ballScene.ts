import type { BallEvent } from '../types/engine'

export const FIELD_ZONES = ['fine_leg', 'square_leg', 'midwicket', 'long_on', 'long_off', 'cover', 'point', 'third_man'] as const
export type FieldZone = (typeof FIELD_ZONES)[number]

/** What happens where the ball reaches the batter. */
export type Contact = 'hit' | 'return' | 'block' | 'leave' | 'pad' | 'bowled' | 'gloves' | 'stumped' | 'past' | 'wide'
/** How the ball ends. 'close' means it never leaves the pitch. */
export type BallEnd = 'close' | 'stopped' | 'runs' | 'rope' | 'over_rope' | 'caught' | 'dropped' | 'run_out'

export interface BallScene {
  contact: Contact
  /** The part of the field the ball goes to; null when it stays on the pitch. */
  to: FieldZone | null
  air: boolean
  end: BallEnd
}

const isFieldZone = (z: string): z is FieldZone => (FIELD_ZONES as readonly string[]).includes(z)

/**
 * What a ball looks like, from what the engine recorded and nothing more: a dot
 * on the pads looks like an lbw that wasn't given, so a ball under review never
 * shows more than the umpire's decision.
 */
export function ballScene(b: BallEvent): BallScene {
  const air = b.shot.aerial
  const close = (contact: Contact): BallScene => ({ contact, to: null, air, end: 'close' })
  if (b.outcome === 'wide') return close('wide')
  if (b.outcome === 'noball') return close('block')

  const { zone } = b.shot
  const how = b.dismissal?.type ?? b.chance?.type
  if (how === 'bowled') return close('bowled')
  if (how === 'stumped') return close('stumped')
  if (how === 'caught_and_bowled') return close('return')
  if (zone === 'keeper') return close('gloves')
  if (b.shot.leave) return close('leave')
  if (zone === 'pitch') return close('pad')
  if (!isFieldZone(zone)) return close('block')

  const contact = b.outcome === 'bye' ? 'past' : 'hit'
  return { contact, to: zone, air, end: fieldEnd(b) }
}

function fieldEnd(b: BallEvent): BallEnd {
  if (b.dismissal) return b.dismissal.type === 'run_out' ? 'run_out' : 'caught'
  if (b.chance && !b.chance.converted) return 'dropped'
  if (b.outcome === 'six') return 'over_rope'
  if (b.runs >= 4) return 'rope'
  return b.runs > 0 ? 'runs' : 'stopped'
}

/** How often the batters cross. A run out is one more than counted: the one that didn't make it. */
export function timesRun(scene: BallScene, runs: number): number {
  if (scene.end !== 'runs' && scene.end !== 'run_out' && scene.end !== 'dropped') return 0
  return Math.min(3, runs + (scene.end === 'run_out' ? 1 : 0))
}

/** From the start of the run-up to the bat. The same for every ball, so it never gives one away. */
export const DELIVERY_MS = 600
/** The share of it the bowler runs in for, before letting go. */
export const RUN_UP = 0.55
/** In 3D, how long the close view stays on the batter after the ball is hit, to see the shot. */
export const FOLLOW_MS = 150

/** From the bat to the ball settling. Everything hit in the air takes the same time, whatever becomes of it. */
function afterContact(s: BallScene, runs: number): number {
  if (s.contact === 'return') return 450
  if (s.end === 'close') return 250
  if (s.end === 'run_out') return 1000
  if (s.air) return 900
  if (s.end === 'rope') return 650
  if (s.end === 'stopped') return 450
  return runs >= 3 ? 700 : runs === 2 ? 600 : 500
}

/**
 * How long a ball is in play and how long its result then holds, at 1x. The sum
 * stays at least 400 ms under match.PlaybackSeconds, which sets the timers of
 * two-player calls. still is for reduced motion: the same time, no movement.
 */
export function ballTiming(b: BallEvent, still = false): { stage: number; settle: number } {
  const total = b.dismissal ? 4000 : b.chance && !b.chance.converted ? 3500 : b.outcome === 'six' ? 2600 : b.outcome === 'four' ? 2500 : 1600
  const stage = still ? 0 : DELIVERY_MS + afterContact(ballScene(b), b.runs)
  return { stage, settle: total - stage }
}

/**
 * Which view shows a ball. Every delivery starts in the close-up and cuts to the
 * field once the ball is on its way there, or once the shot is seen (following). At 2x the field shows it all: a
 * close-up for some balls only would give them away. With reduced motion a ball
 * comes up already settled, so there is nothing to give away.
 */
export function cameraFor(o: { scene: BallScene | null; playing: boolean; contacted: boolean; speed: 1 | 2; still: boolean; reveal: boolean; following?: boolean }): 'close' | 'field' {
  if (!o.scene || o.reveal) return 'field'
  if (o.still) return o.scene.to === null ? 'close' : 'field'
  if (o.speed === 2) return 'field'
  if (o.scene.to === null) return 'close'
  return o.playing && (!o.contacted || o.following) ? 'close' : 'field'
}

/** The colour of a settled ball. The field is the same dark green in both themes, so these don't change with them. */
export const RESULT_COLORS = { wicket: '#ff5a5a', six: '#c4a5ff', four: '#5ff0a8', drop: '#ffc23d', plain: '#ffffff' } as const

export function resultColor(ball: BallEvent): string {
  if (ball.outcome === 'wicket') return RESULT_COLORS.wicket
  if (ball.outcome === 'six') return RESULT_COLORS.six
  if (ball.outcome === 'four') return RESULT_COLORS.four
  return ball.chance && !ball.chance.converted ? RESULT_COLORS.drop : RESULT_COLORS.plain
}

/** The out batter walks off: faded to 35%, 400 ms after the wicket counts; drawn faded when nothing moves. */
export function walkOff(out: boolean, moving: boolean): { opacity: number; transition: string } | undefined {
  if (!out) return undefined
  return { opacity: 0.35, transition: moving ? 'opacity 300ms ease-out 400ms' : 'none' }
}
