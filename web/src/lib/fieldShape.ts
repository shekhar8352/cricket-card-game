import type { Approach, FieldPlan } from '../types/engine'
import { FIELD_ZONES, type BallScene, type FieldZone } from './ballScene'

/** Field coordinates: a 200x200 box seen from above, the bowler running in from the bottom. */
export interface Point { x: number; y: number }
export interface Spot extends Point { out: boolean }

export const CENTRE = 100
/** The rope's distance from the centre. */
export const ROPE = 94
/** How far from the centre each batting call aims: inside the ring, at it, or at the rope. */
export const AIM: Record<Approach, number> = { defend: 26, balanced: 52, attack: ROPE }

export const STUMPS: Point = { x: 100, y: 73 }
export const BAT: Point = { x: 100, y: 78 }
export const KEEPER: Point = { x: 100, y: 62 }
export const RELEASE: Point = { x: 100, y: 112 }
/** The stumps at the bowler's end, where a run out is thrown. */
export const FAR_STUMPS: Point = { x: 100, y: 111 }

/** Where each part of the field is for a right-hander, at boundary-rider depth. The off side is on the left. */
export const DEEP: Record<FieldZone, Point> = {
  fine_leg: { x: 150, y: 40 },
  square_leg: { x: 178, y: 92 },
  midwicket: { x: 164, y: 140 },
  long_on: { x: 128, y: 172 },
  long_off: { x: 72, y: 172 },
  cover: { x: 36, y: 140 },
  point: { x: 22, y: 92 },
  third_man: { x: 50, y: 40 },
}

const OUT: Record<FieldPlan, FieldZone[]> = {
  attack: ['long_on', 'third_man'],
  balanced: ['long_on', 'third_man', 'long_off', 'square_leg'],
  defend: ['long_on', 'third_man', 'long_off', 'square_leg', 'cover'],
}
/** The only two allowed out in the powerplay. */
const POWERPLAY_OUT: FieldZone[] = ['long_on', 'third_man']

/** How close the inner fielders stand, as a share of the deep position. All inside the ring. */
const INNER: Record<FieldPlan, number> = { attack: 0.45, balanced: 0.55, defend: 0.65 }

/** A left-hander's field is the other way round. */
export const mirrorX = (x: number, leftHanded: boolean) => (leftHanded ? 2 * CENTRE - x : x)

const distance = (p: Point) => Math.hypot(p.x - CENTRE, p.y - CENTRE)

/** The same direction from the centre, turned by deg, at distance r. */
function turned(p: Point, deg: number, r: number): Point {
  const a = Math.atan2(p.y - CENTRE, p.x - CENTRE) + (deg * Math.PI) / 180
  return { x: CENTRE + r * Math.cos(a), y: CENTRE + r * Math.sin(a) }
}

/**
 * Where the fielders stand for a field call. The eight markers are the engine's
 * eight zones, not a count of players.
 */
export function fieldSpots(plan: FieldPlan | undefined, powerplay: boolean, leftHanded: boolean): Record<FieldZone, Spot> {
  const p = plan ?? 'balanced'
  const spots = {} as Record<FieldZone, Spot>
  for (const z of FIELD_ZONES) {
    const out = OUT[p].includes(z) && (!powerplay || POWERPLAY_OUT.includes(z))
    const k = out ? 1 : INNER[p]
    spots[z] = { x: mirrorX(CENTRE + (DEEP[z].x - CENTRE) * k, leftHanded), y: CENTRE + (DEEP[z].y - CENTRE) * k, out }
  }
  return spots
}

/** Where the ball ends up. spots already stand for this batter's hand. */
export function ballTarget(scene: BallScene, spots: Record<FieldZone, Spot>, leftHanded: boolean, runs = 1): Point {
  if (!scene.to) {
    if (scene.contact === 'bowled') return STUMPS
    if (scene.contact === 'return') return RELEASE
    return scene.contact === 'pad' || scene.contact === 'block' ? BAT : KEEPER
  }
  const spot = spots[scene.to]
  const side = leftHanded ? -1 : 1
  switch (scene.end) {
    case 'rope':
    case 'over_rope': {
      const deep = { x: mirrorX(DEEP[scene.to].x, leftHanded), y: DEEP[scene.to].y }
      return turned(deep, 0, scene.end === 'rope' ? ROPE + 1 : ROPE + 11)
    }
    case 'caught':
    case 'dropped': // the same place, so the flight doesn't tell which
      return turned(spot, side * 7, Math.min(distance(spot) + 5, 88))
    case 'runs':
    case 'run_out':
      return turned(spot, side * 14, Math.min(Math.max(distance(spot) + 3, runs >= 3 ? 82 : runs === 2 ? 64 : 0), 90))
    default:
      return { x: spot.x, y: spot.y }
  }
}

/** The ball ended in the lower half of the picture, in front of the batter. The close-up plays out in the upper half. */
export function endsLow(scene: BallScene): boolean {
  return !!scene.to && DEEP[scene.to].y > CENTRE
}

/** Where a fielder stops to meet the ball: just beyond it, so the ball stays in view. */
export function meet(target: Point, scene: BallScene): Point {
  const d = Math.hypot(BAT.x - target.x, BAT.y - target.y) || 1
  const by = scene.end === 'rope' ? -9 : scene.end === 'over_rope' ? -17 : 4
  return { x: target.x + ((target.x - BAT.x) / d) * by, y: target.y + ((target.y - BAT.y) / d) * by }
}
