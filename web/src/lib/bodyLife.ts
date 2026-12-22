import { BONE, add, cross, frame, frontOf, size, solve, sub, unit, type Frame3, type Vec } from './bodyPose'
import { rolls } from './looks'

/**
 * What a body does whatever pose it is in: the head and eyes go to the ball,
 * and someone who is waiting breathes, blinks and shifts their weight.
 */

const RAD = Math.PI / 180
const clamp = (v: number, most: number) => Math.min(most, Math.max(-most, v))
const smooth = (p: number) => { const c = Math.min(1, Math.max(0, p)); return c * c * (3 - 2 * c) }

// ---- Looking ----

/** Radians from where the pose looks: to the right, and up. */
export interface Gaze { yaw: number; pitch: number }
/** How far the eyes are turned in the head, each -1 to 1: to the right, and up. */
export interface Eyes { aside: number; up: number }

export const AHEAD: Gaze = { yaw: 0, pitch: 0 }
const YAW = 65 * RAD
const PITCH = 40 * RAD
/** The head's share of a turn; the eyes do the rest, and get there first. */
const HEAD = 0.8
const EYES = { yaw: 30 * RAD, pitch: 20 * RAD }

const yawOf = (v: Vec) => Math.atan2(v[2], v[0])
const pitchOf = (v: Vec) => Math.asin(clamp(v[1], 1))

/** Which way the ball is, from in front of the drawn head. target is in the figure's own metres, as the bones are. */
export function gazeAt(frames: Frame3[], target: Vec): Gaze {
  const { o, x } = frames[BONE.head]
  const way = unit(sub(target, o))
  const yaw = yawOf(way) - yawOf(x)
  return { yaw: yaw - 2 * Math.PI * Math.round(yaw / (2 * Math.PI)), pitch: pitchOf(way) - pitchOf(x) }
}

/** How far a neck goes towards that. Someone doesn't try to look straight behind them. */
export function headFor({ yaw, pitch }: Gaze): Gaze {
  const behind = 1 - smooth((Math.abs(yaw) - 110 * RAD) / (70 * RAD))
  return { yaw: clamp(yaw * HEAD, YAW) * behind, pitch: clamp(pitch * HEAD, PITCH) }
}

/** Turns the head this far, and the eyes on towards what it wants to see. */
export function turnHead(frames: Frame3[], head: Gaze, want: Gaze): { frames: Frame3[]; eyes: Eyes } {
  const { o, x } = frames[BONE.head]
  const [yaw, pitch] = [yawOf(x) + head.yaw, pitchOf(x) + head.pitch]
  const now = [...frames]
  const front: Vec = [Math.cos(yaw) * Math.cos(pitch), Math.sin(pitch), Math.sin(yaw) * Math.cos(pitch)]
  const right: Vec = [-Math.sin(yaw), 0, Math.cos(yaw)]
  now[BONE.head] = { o, x: front, y: cross(right, front), z: right }
  const near = 1 - smooth((Math.abs(want.yaw) - 110 * RAD) / (70 * RAD))
  return { frames: now, eyes: { aside: clamp((want.yaw * near - head.yaw) / EYES.yaw, 1), up: clamp((want.pitch - head.pitch) / EYES.pitch, 1) } }
}

/** A head takes this long to go most of the way. */
const TURN_MS = 75
/** Where the head has got to, ms later. */
export function follow(was: Gaze, want: Gaze, ms: number): Gaze {
  const p = 1 - Math.exp(-Math.max(0, ms) / TURN_MS)
  return { yaw: was.yaw + (want.yaw - was.yaw) * p, pitch: was.pitch + (want.pitch - was.pitch) * p }
}

// ---- Waiting ----

export interface Life {
  /** In, 1, and out, -1. */
  breath: number
  /** Which foot the weight is on: 1 the right, -1 the left. */
  sway: number
  /** 1 is shut. */
  blink: number
}

/** Numbers from 0 to 1 that are always the same for this person. */
const ways = new Map<string, number[]>()
function wayOf(id: string) {
  let way = ways.get(id)
  if (!way) {
    const roll = rolls(`${id} waiting`)
    ways.set(id, (way = Array.from({ length: 8 }, roll)))
  }
  return way
}
/** 0 to 1, different for each turn of something somebody does over and over. */
const chance = (n: number, seed: number) => { const s = Math.sin(n * 127.1 + seed * 311.7) * 43758.5453; return s - Math.floor(s) }

const BLINK_MS = 150

export function lifeOf(id: string, ms: number): Life {
  const [a, b, c, d, e, f] = wayOf(id)
  const wave = (every: number, from: number) => Math.sin((ms / every + from) * 2 * Math.PI)
  // Onto one foot, stay there a while, and onto the other.
  const lean = wave(6500 + 4000 * a, b) + 0.35 * wave(3100 + 900 * c, d)
  const every = 2800 + 2000 * e
  const turn = Math.floor(ms / every + f)
  const since = (ms / every + f - turn) * every - chance(turn, e) * (every - BLINK_MS)
  return {
    breath: wave(3300 + 1100 * c, a),
    sway: Math.tanh(lean * 1.4),
    blink: since > 0 && since < BLINK_MS ? Math.sin((since / BLINK_MS) * Math.PI) : 0,
  }
}

/** A look round the field while nothing is happening. */
export function glance(id: string, ms: number): Gaze {
  const [, b, , d, , , g] = wayOf(id)
  const every = 5200 + 3600 * g
  const turn = Math.floor(ms / every + b)
  const part = ms / every + b - turn
  if (part > 0.16 + 0.12 * chance(turn, b)) return AHEAD
  return { yaw: (chance(turn, d) - 0.5) * 1.6, pitch: (chance(turn, g) - 0.6) * 0.3 }
}

/** Metres. */
const SWAY = 0.034
const RISE = 0.006

/**
 * Someone breathing, with their weight on one foot or the other, and both feet
 * where they were. amount: 0 while they play, 1 waiting. shift is how far what
 * they hold has moved.
 */
export function alive(frames: Frame3[], { breath, sway }: Life, amount: number): { frames: Frame3[]; shift: Vec } {
  if (amount <= 0) return { frames, shift: [0, 0, 0] }
  const pelvis = frames[BONE.pelvis]
  const aside = unit([pelvis.z[0], 0, pelvis.z[2]])
  const legs = [0, BONE.left].map((side) => ({
    side, hip: frames[BONE.thigh + side].o, knee: frames[BONE.shin + side].o, foot: frames[BONE.foot + side],
    thigh: size(sub(frames[BONE.shin + side].o, frames[BONE.thigh + side].o)), shin: size(sub(frames[BONE.foot + side].o, frames[BONE.shin + side].o)),
  }))
  let move: Vec = [aside[0] * sway * SWAY * amount, 0, aside[2] * sway * SWAY * amount]
  // No lower than it takes for both feet to stay down.
  for (const l of legs) {
    const way = sub(add(l.hip, move), l.foot.o)
    const longest = (l.thigh + l.shin) * 0.999
    const flat = way[0] ** 2 + way[2] ** 2
    move = [move[0], move[1] - Math.max(0, way[1] - Math.sqrt(Math.max(0, longest ** 2 - flat))), move[2]]
  }
  const shift = add(move, [0, 1, 0], breath * RISE * amount)
  const now = frames.map((f): Frame3 => ({ ...f, o: add(f.o, shift) }))
  now[BONE.pelvis] = { ...pelvis, o: add(pelvis.o, move) }
  // The chest fills as well as rises.
  const { x } = frames[BONE.chest]
  const full = 1 + 0.022 * breath * amount
  now[BONE.chest].x = [x[0] * full, x[1] * full, x[2] * full]
  for (const { side, hip, knee, foot, thigh, shin } of legs) {
    const from = add(hip, move)
    const across = foot.z
    const toes = cross([0, 1, 0], across)
    const [bend] = solve(from, add(knee, move, 0.5), foot.o, thigh, shin)
    const [t, s] = [unit(sub(bend, from)), unit(sub(foot.o, bend))]
    now[BONE.thigh + side] = frame(from, [-t[0], -t[1], -t[2]], frontOf(t, across, toes))
    now[BONE.shin + side] = frame(bend, [-s[0], -s[1], -s[2]], frontOf(s, across, toes))
    now[BONE.foot + side] = foot
  }
  return { frames: now, shift }
}
