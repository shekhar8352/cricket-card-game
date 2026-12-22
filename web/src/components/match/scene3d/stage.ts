import {
  AmbientLight, DirectionalLight, HemisphereLight, Mesh, MeshBasicMaterial, PCFShadowMap, PerspectiveCamera, Scene, SphereGeometry, Vector3, WebGLRenderer,
} from 'three'
import type { BallEvent, FieldPlan, PlayerCard } from '../../../types/engine'
import { DELIVERY_MS, FIELD_ZONES, FOLLOW_MS, RUN_UP, ballScene, ballTiming, resultColor, timesRun, type BallScene, type FieldZone } from '../../../lib/ballScene'
import { ballTarget, fieldSpots, meet, type Point, type Spot } from '../../../lib/fieldShape'
import { SET_MS, chaserPose, cheering, gait, runner } from '../../../lib/fieldMotion'
import { mixPoses } from '../../../lib/figureMotion'
import { METRES, STANDING, type Pose } from '../../../lib/figurePose'
import { DEFAULT_KIT, KITS, type Kit } from '../../../lib/kits'
import { BOWLED_BY, RUN_LENGTH, slump, strokeFor, strokePose } from '../../../lib/matchMotion'
import {
  CAMERAS, DOWN_PITCH, PLACES, STUMPING_MS, STUMPS_Z, UP_PITCH, bowlerAt, bowlerCatch, bowlerMove, deliveryAt, facing, fielderAt, flightAt, handsAt, keeperMove,
  rightHandAt, toWorld, type P3, type ViewName,
} from '../../../lib/pitch3d'
import { nextQuality, type Quality } from '../../../lib/quality'
import type { BallPhase } from '../../../lib/caption'
import { Batch } from './batch'
import { CENTRE, buildGround, type Ground } from './ground'
import { drawPlayer, type Player } from './player'

export interface Shot {
  /** The ball on show; none while the field waits. */
  ball?: BallEvent
  phase: BallPhase
  contacted: boolean
  moving: boolean
  view: ViewName
  plan?: FieldPlan
  powerplay: boolean
  left: boolean
  speed: 1 | 2
  /** How far from the centre you aim, in the drawn field's units. */
  aim?: number
  /** Their field isn't known yet. */
  hidden: boolean
  batter?: PlayerCard
  bowler?: PlayerCard
  keeper?: PlayerCard
}

/** The fielders are on no card, so they share a kit of their own that stands out from the grass. */
const FIELDING: Kit = { shirt: '#8fd0f5', trim: '#12344d', helmet: '#12344d', trousers: '#1b4a6d' }
const BALL_RADIUS: Record<ViewName, number> = { close: 0.06, field: 1.05 }
const WOOD = '#fff3d6'
const BROKEN = '#ffd166'
const GLIDE_MS = 300
const GHOSTS = [90, 60, 30]

const kitOf = (card?: PlayerCard) => (card && KITS[card.country]) || DEFAULT_KIT
const clamp = (n: number) => Math.min(1, Math.max(0, n))
const ease = (p: number) => p * p * (3 - 2 * p)
const mix = (a: P3, b: P3, p: number): P3 => ({ x: a.x + (b.x - a.x) * p, y: a.y + (b.y - a.y) * p, z: a.z + (b.z - a.z) * p })
/** Part of the way round from one way of facing to another, by the shorter side. */
const turned = (a: number, b: number, p: number) => a + (b - a - Math.PI * 2 * Math.round((b - a) / (Math.PI * 2))) * p

/** The sharpest picture and shadows for each quality. */
const PIXELS: Record<Quality, number> = { 0: 2, 1: 1.5, 2: 1 }
const SHADOWS: Record<Quality, number> = { 0: 2048, 1: 1024, 2: 0 }
/** What this device can keep up with, kept from match to match. Phones start in the middle. */
let quality: Quality = window.matchMedia?.('(pointer: coarse)').matches ? 1 : 0

export function cameraOf(view: ViewName): PerspectiveCamera {
  const { from, to, fov } = CAMERAS[view]
  const camera = new PerspectiveCamera(fov, 1, 1, 500)
  camera.position.set(from.x, from.y, from.z)
  camera.lookAt(to.x, to.y, to.z)
  camera.updateMatrixWorld()
  return camera
}

/** The ground and everyone on it. Draws only while something moves. */
export class Stage {
  readonly canvas: HTMLCanvasElement
  private renderer: WebGLRenderer
  private scene = new Scene()
  private cameras = { close: cameraOf('close'), field: cameraOf('field') }
  private sun = new DirectionalLight('#fff3dc', 2.6)
  private ground: Ground
  private batch: Batch
  private balls: Mesh<SphereGeometry, MeshBasicMaterial>[]
  private shot: Shot | null = null
  private raf = 0
  /** When this part of the ball, to the bat or from it, began, and when it settled. */
  private began = 0
  private settledAt = 0
  private partKey = ''
  private walks = new Map<FieldZone, { from: P3; to: P3; start: number; ms: number }>()
  private last = 0
  private ready = false
  private frames: number[] = []
  private wanted: Quality = quality
  private onSlow: () => void
  private onLost: () => void

  /** Throws where there is no WebGL. */
  constructor(onSlow: () => void, onLost: () => void) {
    this.onSlow = onSlow
    this.onLost = onLost
    this.renderer = new WebGLRenderer({ antialias: true, powerPreference: 'low-power' })
    this.canvas = this.renderer.domElement
    this.canvas.addEventListener('webglcontextlost', this.onLost)
    this.renderer.shadowMap.enabled = true
    this.renderer.shadowMap.type = PCFShadowMap
    this.ground = buildGround(this.scene)
    this.batch = new Batch(this.scene)
    this.scene.add(new HemisphereLight('#dcecff', '#2c5c3c', 1.5), new AmbientLight('#ffffff', 0.35), this.sun, this.sun.target)
    this.setQuality()
    this.sun.shadow.normalBias = 0.05
    const geometry = new SphereGeometry(1, 16, 12)
    this.balls = [...GHOSTS, 0].map((_, i) => {
      const last = i === GHOSTS.length
      const mesh = new Mesh(geometry, new MeshBasicMaterial({ color: '#ffffff', transparent: !last, opacity: last ? 1 : 0.14 + i * 0.12, depthWrite: last }))
      mesh.castShadow = last
      this.scene.add(mesh)
      return mesh
    })
  }

  private setQuality() {
    quality = this.wanted
    const size = SHADOWS[quality]
    this.sun.castShadow = size > 0
    if (!size) return
    this.sun.shadow.mapSize.set(size, size)
    this.sun.shadow.map?.dispose()
    this.sun.shadow.map = null
  }

  resize(width: number) {
    if (width < 1) return
    this.renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, PIXELS[quality]))
    this.renderer.setSize(width, width, false)
    // Resizing wipes the picture, so draw it again before anyone sees that.
    if (this.ready && this.shot) this.draw(this.shot, performance.now())
    this.wake()
  }

  /** Gets the first picture ready without holding up the page, and draws it. */
  async prepare() {
    if (this.shot) this.draw(this.shot, performance.now(), false)
    await this.renderer.compileAsync(this.scene, this.cameras.field)
    if (!this.shot) return
    // Both views, so the first cut doesn't stutter.
    for (const view of ['close', 'field'] as const) {
      this.light(view)
      this.draw({ ...this.shot, view }, performance.now())
    }
    this.light(this.shot.view)
    this.ready = true
    this.wake()
  }

  show(shot: Shot) {
    const now = performance.now()
    const part = shot.ball ? `${shot.ball.innings}-${shot.ball.seq}-${shot.contacted}` : ''
    if (part !== this.partKey) this.began = now
    if (shot.phase === 'settled' && (part !== this.partKey || this.shot?.phase !== 'settled')) this.settledAt = now
    this.partKey = part
    if (shot.view !== this.shot?.view) this.light(shot.view)
    this.shot = shot
    this.sendFielders(shot, now)
    this.wake()
  }

  private light(view: ViewName) {
    const { sun } = this
    const close = view === 'close'
    const at = close ? new Vector3(0, 0, 0) : new Vector3(CENTRE.x, 0, CENTRE.z)
    sun.target.position.copy(at)
    sun.position.copy(at).add(new Vector3(-46, 90, 34))
    const reach = close ? 17 : 76
    Object.assign(sun.shadow.camera, { left: -reach, right: reach, top: reach, bottom: -reach, near: 10, far: 220 })
    sun.shadow.camera.updateProjectionMatrix()
    this.ground.showFor(view)
  }

  /** Each fielder's spot, or where they meet the ball; they go there from wherever they are. */
  private sendFielders(shot: Shot, now: number) {
    const spots = fieldSpots(shot.plan, shot.powerplay, shot.left)
    const scene = shot.ball && shot.contacted ? ballScene(shot.ball) : null
    for (const z of FIELD_ZONES) {
      const chasing = scene?.to === z
      const goal: Point = chasing ? meet(ballTarget(scene, spots, shot.left, shot.ball!.runs), scene) : spots[z]
      const to = toWorld(goal)
      const walk = this.walks.get(z)
      if (walk && Math.hypot(walk.to.x - to.x, walk.to.z - to.z) < 0.01) continue
      const ms = !walk ? 0 : chasing ? (shot.moving ? this.flightMs(shot) * (scene.end === 'run_out' ? 0.5 : 1) : 0) : GLIDE_MS
      this.walks.set(z, { from: walk ? this.walkAt(z, now) : to, to, start: now, ms })
    }
  }

  /** Someone on the field, with a patch of shade under them when shadows aren't cast. */
  private person(player: Player) {
    drawPlayer(this.batch, player)
    if (quality < 2) return
    const wide = 0.42 * player.scale
    this.batch.shape('ball', { ...player.at, y: 0.025 }, new Vector3(wide, 0, 0), new Vector3(0, 0.02, 0), new Vector3(0, 0, wide), '#2b4a2c')
  }

  private walkAt(z: FieldZone, now: number): P3 {
    const w = this.walks.get(z)!
    return w.ms ? mix(w.from, w.to, ease(clamp((now - w.start) / w.ms))) : w.to
  }

  private flightMs(shot: Shot) {
    return shot.ball ? (ballTiming(shot.ball).stage - DELIVERY_MS) / shot.speed : 0
  }

  private wake() {
    if (this.ready && !this.raf && this.shot) this.raf = requestAnimationFrame(this.frame)
  }

  private frame = (now: number) => {
    this.raf = 0
    if (!this.shot) return
    if (this.last) this.frames.push(now - this.last)
    if (this.frames.length > 90) this.frames.shift()
    const moving = this.draw(this.shot, now)
    this.last = moving ? now : 0
    // A lighter picture is judged only once it is being drawn.
    const next = this.wanted === quality ? nextQuality(this.frames, quality) : this.wanted
    if (next !== this.wanted) {
      this.frames = []
      if (next === 'drawn') this.onSlow()
      else this.wanted = next
    }
    // Changing it takes a moment, so between balls.
    if (this.wanted !== quality && this.shot.phase !== 'live') {
      this.setQuality()
      this.frames = []
      this.last = 0
      this.resize(this.canvas.clientWidth)
    }
    if (moving) this.wake()
  }

  /** One picture. True while there is more to come. */
  private draw(shot: Shot, now: number, render = true): boolean {
    const { batch } = this
    const { ball, view, left } = shot
    const { scale } = CAMERAS[view]
    const scene = ball ? ballScene(ball) : null
    const spots = fieldSpots(shot.plan, shot.powerplay, left)
    const settled = shot.phase === 'settled'
    const partMs = shot.contacted ? this.flightMs(shot) : DELIVERY_MS / shot.speed
    const p = ball && shot.moving ? clamp((now - this.began) / partMs) : 1
    // Milliseconds since the run-up began, as at 1x: what the bowler and batter go by.
    const clock = !ball ? 0 : shot.moving ? (shot.contacted ? DELIVERY_MS : 0) + (now - this.began) * shot.speed : shot.contacted ? BOWLED_BY : 0
    const since = settled ? (shot.moving ? now - this.settledAt : 1e6) : 0
    const color = settled && ball ? resultColor(ball) : '#ffffff'
    const out = settled ? ball?.dismissal?.type : undefined
    const spin = shot.bowler?.bowlType === 'spin'
    const pose = spin ? 'spin' : 'pace'

    batch.begin()
    const { batter, nonStriker } = PLACES(left)
    const middle: P3 = { x: 0, y: 0, z: -9 }

    // How long the result has counted, as at 1x; null until it does, and nobody acts on it before.
    const counted = settled && ball ? since * shot.speed : null
    const boundary = settled && (ball?.outcome === 'four' || ball?.outcome === 'six')
    const joy = (who: Pose, after: number) => (out && counted !== null ? cheering(who, counted - after) : who)
    /** Off the ground with it, for a moment. */
    const hop = (at: P3, after: number): P3 => {
      const ms = out && counted !== null ? counted - after : 0
      return ms > 0 && ms < 1100 ? { ...at, y: Math.abs(Math.sin((ms / 550) * Math.PI)) * 0.16 * scale } : at
    }
    /** Where the ball is once somebody has it. */
    let held: P3 | null = null

    FIELD_ZONES.forEach((z, i) => {
      const walk = this.walks.get(z)!
      const q = walk.ms ? clamp((now - walk.start) / walk.ms) : 1
      const at = this.walkAt(z, now)
      const chasing = !!scene && shot.contacted && scene.to === z
      const after = 160 + i * 45
      let who: Pose = STANDING.ready
      let turn = facing(at, middle)
      if (chasing) {
        const arrives = partMs * shot.speed * (scene.end === 'run_out' ? 0.5 : 1)
        who = chaserPose(scene.end, shot.moving ? clock - DELIVERY_MS - arrives : 1e6, counted)
        turn = fielderAt(scene, spots, left, ball!.runs).turn
      }
      if (!chasing || scene.end === 'run_out') who = joy(who, after)
      // On the way: running, until it is time to get ready for the ball.
      const way = Math.hypot(walk.to.x - walk.from.x, walk.to.z - walk.from.z) / (METRES * scale)
      const running = q < 1 ? Math.min(1, way / 40) * ease(clamp(((1 - q) * walk.ms * shot.speed) / SET_MS)) : 0
      if (running) {
        who = mixPoses(who, gait(way * ease(q), 'run'), running)
        turn = turned(turn, facing(walk.from, walk.to), running)
      }
      const spot = chasing && scene.end !== 'caught' ? at : hop(at, after)
      this.person({ pose: who, at: spot, turn, scale, kit: FIELDING, dim: shot.hidden ? 0.55 : 0 })
      if (chasing && counted !== null && (scene.end === 'caught' || scene.end === 'stopped' || scene.end === 'runs')) {
        const hand = mix(handsAt(who, spot, turn, scale), rightHandAt(who, spot, turn, scale), ease(clamp(counted / 300)))
        held = mix(flightAt({ scene, runs: ball!.runs, spots, left, scale }, 1), hand, ease(clamp(counted / 200)))
      }
    })

    const taking = keeperMove(scene, left, spin, clock, out === 'stumped' ? counted : null, scale)
    const takes = joy(taking.pose, out === 'stumped' ? 420 : 220)
    const keeperSpot = hop(taking.at, out === 'stumped' ? 420 : 220)
    this.person({ pose: takes, at: keeperSpot, turn: UP_PITCH, scale, kit: kitOf(shot.keeper) })
    const bowling = !ball ? { pose: STANDING.ready, at: { ...bowlerAt, z: bowlerAt.z + RUN_LENGTH[pose] * scale } }
      : scene!.contact === 'return' && shot.contacted ? bowlerCatch(pose, clock, scale) : bowlerMove(pose, clock, scale)
    const bowls = joy(bowling.pose, 120)
    const bowlerSpot = hop(bowling.at, 120)
    this.person({ pose: bowls, at: bowlerSpot, turn: DOWN_PITCH, scale, kit: kitOf(shot.bowler) })
    if (scene && p === 1 && shot.contacted) {
      if (scene.contact === 'return') held = handsAt(bowls, bowlerSpot, DOWN_PITCH, scale)
      else if (['gloves', 'leave', 'stumped', 'wide'].includes(scene.contact)) held = handsAt(takes, keeperSpot, UP_PITCH, scale)
    }

    // The batters cross once for each run, once the shot is played.
    const crossings = scene && shot.contacted ? timesRun(scene, ball!.runs) : 0
    const shotOver = DELIVERY_MS + FOLLOW_MS
    const run = p < 1 ? clamp((clock - shotOver) / (partMs * shot.speed - FOLLOW_MS)) : 1
    const legs = crossings * run
    const whole = Math.min(crossings, Math.floor(legs))
    const part = legs - whole
    const across = whole % 2 ? 1 - part : part
    // They turn at each end, over the end of one run and the start of the next.
    const halfTurns = whole > 0 && part < 0.1 && run < 1 ? whole - 0.5 + part * 5 : part > 0.9 && whole < crossings - 1 ? whole + (part - 0.9) * 5 : whole
    const runs: Pose | null = crossings && run > 0 && run < 1
      ? runner((legs * (nonStriker.z - batter.z)) / (METRES * scale), ease(clamp((part - 0.75) / 0.25))) : null
    const dim = out && counted !== null ? 0.35 * clamp((counted - 400) / 300) : 0
    const played = scene ? strokePose(strokeFor(scene), clock) : strokePose('defend', 0)
    const strikes: Pose = runs ?? (crossings && run === 1 ? { ...STANDING.backingUp, headLean: out ? 40 : STANDING.backingUp.headLean } : out && counted !== null ? slump(played, counted - 200) : played)
    this.person({ pose: strikes, at: mix(batter, { ...batter, z: nonStriker.z }, across), turn: UP_PITCH + Math.PI * halfTurns, scale, kit: kitOf(shot.batter), left, dim })
    this.person({ pose: runs ?? STANDING.backingUp, at: mix(nonStriker, { ...nonStriker, z: batter.z }, across), turn: DOWN_PITCH + Math.PI * halfTurns, scale, kit: kitOf(shot.batter) })

    const bowled = shot.contacted && scene?.contact === 'bowled' ? (shot.moving ? clamp(p * 1.6) : 1) : 0
    const stumped = out === 'stumped' && counted !== null ? clamp((counted - STUMPING_MS + 60) / 140) : 0
    this.stumps(-STUMPS_Z, scale, Math.max(bowled, stumped))
    this.stumps(STUMPS_Z, scale, out === 'run_out' && counted !== null ? clamp(counted / 140) : 0)

    const ballAt = scene && this.path(scene, ball!, spots, shot, pose)
    if (ballAt) this.placeBall(ballAt, p, shot, scene, partMs, color, since, held)
    for (const mesh of this.balls) if (!ballAt) mesh.visible = false
    if (settled && ballAt && scene) this.result(ballAt, scene, ball!, color)
    if (shot.aim != null) this.ring(CENTRE, shot.aim * 0.7, '#ffb020', 0.45, true)

    this.ground.rope.color.set(boundary ? color : '#ffffff')
    // The crowd is up for a boundary or a wicket, and sits down again.
    const big = shot.moving && (boundary || !!out)
    this.ground.cheer(big ? ease(clamp(since / 150)) * (1 - ease(clamp((since - 1100) / 700))) * (0.75 + 0.25 * Math.sin(since / 55)) : 0)
    batch.end()
    if (render) this.renderer.render(this.scene, this.cameras[view])

    const walking = [...this.walks.values()].some((w) => w.ms && now - w.start < w.ms)
    return walking || (!!ball && shot.moving && (p < 1 || clock < BOWLED_BY || (settled && since < (big ? 1900 : 800))))
  }

  /** Where the ball is, 0 to 1 through this part of it. */
  private path(scene: BallScene, ball: BallEvent, spots: Record<FieldZone, Spot>, shot: Shot, pose: 'pace' | 'spin'): (p: number) => P3 {
    const { scale } = CAMERAS[shot.view]
    if (shot.contacted) return (p) => flightAt({ scene, runs: ball.runs, spots, left: shot.left, scale, up: pose === 'spin', bowler: pose }, p)
    return (p) => (p <= RUN_UP ? bowlerMove(pose, p * DELIVERY_MS, scale).ball : deliveryAt({ scene, left: shot.left, pose, scale }, (p - RUN_UP) / (1 - RUN_UP)))
  }

  private placeBall(at: (p: number) => P3, p: number, shot: Shot, scene: BallScene, partMs: number, color: string, since: number, held: P3 | null) {
    const radius = BALL_RADIUS[shot.view]
    this.balls.forEach((mesh, i) => {
      const behind = GHOSTS[i] ?? 0
      const q = p - behind / shot.speed / partMs
      mesh.visible = !behind || (shot.moving && shot.phase === 'live' && p < 1 && q > (shot.contacted ? 0 : RUN_UP))
      if (!mesh.visible) return
      const spot = !behind && held ? held : at(Math.max(0, q))
      // A dropped catch falls out of the hands once it counts.
      const y = shot.phase === 'settled' && scene.end === 'dropped' ? spot.y * (1 - clamp(since / 350) ** 2) : spot.y
      mesh.position.set(spot.x, Math.max(radius, y), spot.z)
      mesh.scale.setScalar(radius * (behind ? 0.8 : 1))
      mesh.material.color.set(behind ? '#ffffff' : color)
    })
  }

  /** The way it went, and a ring where a wicket, a drop or a save happened. */
  private result(at: (p: number) => P3, scene: BallScene, ball: BallEvent, color: string) {
    const dropped = !!ball.chance && !ball.chance.converted
    if (scene.to && scene.end !== 'run_out') {
      const steps = 36
      for (let i = 0; i < steps; i++) {
        if (scene.air && i % 2) continue
        this.batch.limb(at(i / steps), at((i + 1) / steps), 0.32, color)
      }
    }
    if (!ball.dismissal && !dropped && !ball.fieldingSave) return
    const end = ball.dismissal?.type === 'bowled' || ball.dismissal?.type === 'stumped' ? { x: 0, y: 0, z: -STUMPS_Z } : at(1)
    if (scene.to) this.ring(end, 5, color, 0.35)
    else this.ring(end, 0.8, color, 0.03)
  }

  private ring(c: P3, radius: number, color: string, thick: number, dashed = false) {
    const n = dashed ? 56 : 28
    const point = (i: number): P3 => ({ x: c.x + radius * Math.cos((i / n) * Math.PI * 2), y: 0.06, z: c.z + radius * Math.sin((i / n) * Math.PI * 2) })
    for (let i = 0; i < n; i += dashed ? 2 : 1) this.batch.limb(point(i), point(i + 1), thick, color)
  }

  /** Three stumps and two bails; broken runs from 0, standing, to 1. */
  private stumps(z: number, scale: number, broken: number) {
    const color = broken ? BROKEN : WOOD
    const back = Math.sign(z)
    for (const i of [-1, 0, 1]) {
      const x = i * 0.1 * scale
      const top: P3 = { x: x + i * 0.32 * broken * scale, y: (0.72 - 0.2 * broken) * scale, z: z + back * (0.3 + 0.12 * i) * broken * scale }
      this.batch.limb({ x, y: 0, z }, top, 0.026 * scale, color)
    }
    for (const i of [-1, 1]) {
      const lift = Math.sin(broken * Math.PI * 0.75) * 0.5
      const mid: P3 = { x: i * (0.05 + 0.4 * broken) * scale, y: (0.735 + lift - 0.5 * broken) * scale, z: z + back * 0.7 * broken * scale }
      this.batch.limb({ ...mid, x: mid.x - 0.05 * scale }, { ...mid, x: mid.x + 0.05 * scale, y: mid.y + 0.06 * broken * scale }, 0.017 * scale, BROKEN)
    }
  }

  dispose() {
    cancelAnimationFrame(this.raf)
    this.shot = null
    this.canvas.removeEventListener('webglcontextlost', this.onLost)
    this.batch.dispose()
    this.ground.dispose()
    this.balls[0].geometry.dispose()
    for (const b of this.balls) b.material.dispose()
    this.sun.dispose()
    this.renderer.dispose()
    this.renderer.forceContextLoss()
    this.canvas.remove()
  }
}
