import {
  AmbientLight, DirectionalLight, Frustum, HemisphereLight, InstancedMesh, Matrix4, Mesh, MeshBasicMaterial, PCFShadowMap, PerspectiveCamera, Scene, Sphere, SphereGeometry, Vector3, WebGLRenderer,
} from 'three'
import type { BallEvent, FieldPlan, PlayerCard } from '../../../types/engine'
import { DELIVERY_MS, FIELD_ZONES, FOLLOW_MS, RUN_UP, ballScene, ballTiming, resultColor, timesRun, type BallScene, type FieldZone } from '../../../lib/ballScene'
import { ballTarget, fieldSpots, meet, type Point, type Spot } from '../../../lib/fieldShape'
import { AHEAD, follow, glance, lifeOf, type Gaze } from '../../../lib/bodyLife'
import { handShift, bonesFor } from '../../../lib/bodyPose'
import { SET_MS, chaserPose, cheering, gait, runner } from '../../../lib/fieldMotion'
import { mixPoses } from '../../../lib/figureMotion'
import { METRES, STANDING, type Pose } from '../../../lib/figurePose'
import { DEFAULT_KIT, KITS, type Kit } from '../../../lib/kits'
import { lookOf } from '../../../lib/looks'
import { BOWLED_BY, RUN_LENGTH, slump, strokeFor, strokePose } from '../../../lib/matchMotion'
import {
  BOUNCE, CAMERAS, DOWN_PITCH, PLACES, STUMPING_MS, STUMPS_Z, UP_PITCH, bowlerAt, bowlerCatch, bowlerMove, deliveryAt, facing, fielderAt, flightAt, handsAt, keeperMove,
  rightHandAt, toWorld, type P3, type ViewName,
} from '../../../lib/pitch3d'
import { nextQuality, type Quality } from '../../../lib/quality'
import type { BallPhase } from '../../../lib/caption'
import { Batch } from './batch'
import { CENTRE, buildGround, type Ground } from './ground'
import { People } from './people'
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
/** From high up a real shift of weight is less than a dot on the screen, so it is made larger. */
const FROM_AFAR = 3
/** Between pictures while everyone only waits. */
const IDLE_MS = 45
/** Nobody has touched the game for this long, so the players keep still too, and the battery lasts. */
const REST_MS = 30000
/** How long the ball is worth watching once the result has counted. */
const WATCHED_MS = 1500

const kitOf = (card?: PlayerCard) => (card && KITS[card.country]) || DEFAULT_KIT
/** Somebody the page doesn't know yet still looks like someone. */
const looksOf = (card: PlayerCard | undefined, role: string) => lookOf(card?.id ?? role)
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

/** The ground and everyone on it. Draws every frame while something happens, now and then while people wait, and not at all once they rest. */
export class Stage {
  readonly canvas: HTMLCanvasElement
  private renderer: WebGLRenderer
  private scene = new Scene()
  private cameras = { close: cameraOf('close'), field: cameraOf('field') }
  private sun = new DirectionalLight('#fff3dc', 2.6)
  private ground: Ground
  private batch: Batch
  private people: People
  private balls: Mesh<SphereGeometry, MeshBasicMaterial>[]
  private shot: Shot | null = null
  private raf = 0
  /** When this part of the ball, to the bat or from it, began, and when it settled. */
  private began = 0
  private settledAt = 0
  private partKey = ''
  private walks = new Map<FieldZone, { from: P3; to: P3; start: number; ms: number }>()
  private last = 0
  private idle = 0
  /** When the picture last changed for a reason other than waiting. */
  private stirred = 0
  private drawnAt = 0
  /** What the picture being drawn takes in. */
  private inView = new Frustum()
  private lens = new Matrix4()
  private room = new Sphere()
  private view: ViewName = 'close'
  /** 1 while people wait like living ones, 0 once they rest. */
  private lively = 0
  /** How far each head has turned, and how much each body moves of its own accord. */
  private minds = new Map<string, { head: Gaze; amount: number }>()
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
    this.people = new People(this.scene)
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
    await this.warm()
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

  /**
   * Draws each thing once by itself, resting in between. A phone finishes a material, and its
   * shadow's, only when it is first drawn; all of them in one go would stop the page for a second.
   */
  private async warm() {
    const things = this.scene.children.filter((o): o is Mesh => o instanceof Mesh).map((mesh) => ({ mesh, seen: mesh.visible, count: mesh instanceof InstancedMesh ? mesh.count : 0 }))
    for (const { mesh } of things) mesh.visible = false
    for (const { mesh, count } of things) {
      if (!this.shot) return
      mesh.visible = true
      // One of what nobody wears yet, too.
      if (mesh instanceof InstancedMesh) mesh.count = Math.max(1, count)
      this.renderer.render(this.scene, this.cameras.close)
      if (mesh instanceof InstancedMesh) mesh.count = count
      mesh.visible = false
      await new Promise((rest) => setTimeout(rest))
    }
    for (const { mesh, seen } of things) mesh.visible = seen
  }

  show(shot: Shot) {
    const now = performance.now()
    const part = shot.ball ? `${shot.ball.innings}-${shot.ball.seq}-${shot.contacted}` : ''
    if (part !== this.partKey) this.began = now
    if (shot.phase === 'settled' && (part !== this.partKey || this.shot?.phase !== 'settled')) this.settledAt = now
    this.partKey = part
    if (shot.view !== this.shot?.view) this.light(shot.view)
    if (!this.shot || (Object.keys(shot) as (keyof Shot)[]).some((k) => shot[k] !== this.shot![k])) this.stirred = now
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
  private person(id: string, { near, ...someone }: Omit<Player, 'detail'> & { near?: boolean }, now: number, waits: boolean) {
    const ms = Math.min(200, Math.max(0, now - this.drawnAt))
    let mind = this.minds.get(id)
    if (!mind) this.minds.set(id, (mind = { head: AHEAD, amount: 0 }))
    const { head } = mind
    // Still again at once for a ball, and back to it slowly.
    const to = waits ? this.lively : 0
    mind.amount += (to - mind.amount) * (1 - Math.exp(-ms / (to < mind.amount ? 60 : 400)))
    if (!waits && mind.amount < 0.01) mind.amount = 0
    const { at, scale } = someone
    // Out of the picture, and so is their shadow.
    this.room.center.set(at.x, at.y + scale, at.z)
    this.room.radius = 2.4 * scale
    if (!this.inView.intersectsSphere(this.room)) return
    drawPlayer(this.batch, this.people, {
      ...someone,
      waiting: quality < 2 ? { life: lifeOf(id, now), amount: mind.amount * (near ? 1 : FROM_AFAR) } : undefined,
      head: (want) => (mind.head = follow(head, want, ms)),
      // Faces and fingers only for those the close view is about, on a device that can draw them.
      detail: this.view === 'field' ? 'tiny' : near && quality < 2 ? 'near' : 'far',
    })
    if (quality < 2) return
    const wide = 0.42 * scale
    this.batch.shape('ball', { ...at, y: 0.025 }, new Vector3(wide, 0, 0), new Vector3(0, 0.02, 0), new Vector3(0, 0, wide), '#2b4a2c')
  }

  private walkAt(z: FieldZone, now: number): P3 {
    const w = this.walks.get(z)!
    return w.ms ? mix(w.from, w.to, ease(clamp((now - w.start) / w.ms))) : w.to
  }

  private flightMs(shot: Shot) {
    return shot.ball ? (ballTiming(shot.ball).stage - DELIVERY_MS) / shot.speed : 0
  }

  private wake() {
    clearTimeout(this.idle)
    this.idle = 0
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
    else if (quality < 2 && (this.lively > 0 || now - this.stirred < REST_MS)) this.idle = window.setTimeout(() => this.wake(), IDLE_MS)
  }

  /** One picture. True while there is more to come. */
  private draw(shot: Shot, now: number, render = true): boolean {
    const { batch } = this
    const { ball, view, left } = shot
    const rests = now - this.stirred > REST_MS
    this.lively = Math.min(1, Math.max(0, this.lively + ((rests ? -1 : 1) * Math.min(200, Math.max(0, now - this.drawnAt))) / 1500))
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

    this.view = view
    const camera = this.cameras[view]
    this.inView.setFromProjectionMatrix(this.lens.multiplyMatrices(camera.projectionMatrix, camera.matrixWorldInverse))
    batch.begin()
    this.people.begin()
    const near = view === 'close'
    const { batter, nonStriker } = PLACES(left)
    const looks = { batter: looksOf(shot.batter, 'batter'), bowler: looksOf(shot.bowler, 'bowler'), keeper: looksOf(shot.keeper, 'keeper') }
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
    const ballAt = scene && this.path(scene, ball!, spots, shot, pose)
    // Everyone's eyes are on the ball while it matters; then they look about.
    const watched = ballAt && (counted === null || counted < WATCHED_MS) ? ballAt(p) : null
    const sees = (id: string) => watched ?? (rests ? AHEAD : glance(id, now))
    const playing = !!scene && (counted === null || counted < 600)
    /** Where the ball is once somebody has it. */
    let held: P3 | null = null

    FIELD_ZONES.forEach((z, i) => {
      const walk = this.walks.get(z)!
      const q = walk.ms ? clamp((now - walk.start) / walk.ms) : 1
      const at = this.walkAt(z, now)
      const chasing = !!scene && shot.contacted && scene.to === z
      // The keeper stays all innings, so the side behind them does too.
      const id = `${shot.keeper?.id ?? ''}-${z}`
      const look = lookOf(id)
      const size = scale * look.height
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
      this.person(id, { pose: who, at: spot, turn, scale, kit: FIELDING, look, dim: shot.hidden ? 0.55 : 0, sees: sees(id) }, now, !chasing && !running)
      if (chasing && counted !== null && (scene.end === 'caught' || scene.end === 'stopped' || scene.end === 'runs')) {
        const hand = mix(handsAt(who, spot, turn, size), rightHandAt(who, spot, turn, size), ease(clamp(counted / 300)))
        held = mix(flightAt({ scene, runs: ball!.runs, spots, left, scale }, 1), hand, ease(clamp(counted / 200)))
      }
    })

    const taking = keeperMove(scene, left, spin, clock, out === 'stumped' ? counted : null, scale)
    const takes = joy(taking.pose, out === 'stumped' ? 420 : 220)
    const keeperSpot = hop(taking.at, out === 'stumped' ? 420 : 220)
    this.person('keeper', { pose: takes, at: keeperSpot, turn: UP_PITCH, scale, kit: kitOf(shot.keeper), look: looks.keeper, near, sees: sees('keeper') }, now, !scene)
    const bowling = !ball ? { pose: STANDING.ready, at: { ...bowlerAt, z: bowlerAt.z + RUN_LENGTH[pose] * scale } }
      : scene!.contact === 'return' && shot.contacted ? bowlerCatch(pose, clock, scale) : bowlerMove(pose, clock, scale)
    const bowls = joy(bowling.pose, 120)
    const bowlerSpot = hop(bowling.at, 120)
    this.person('bowler', { pose: bowls, at: bowlerSpot, turn: DOWN_PITCH, scale, kit: kitOf(shot.bowler), look: looks.bowler, near, sees: scene && !shot.contacted && p < RUN_UP ? batter : sees('bowler') }, now, !playing && scene?.contact !== 'return')
    if (scene && p === 1 && shot.contacted) {
      if (scene.contact === 'return') held = handsAt(bowls, bowlerSpot, DOWN_PITCH, scale * looks.bowler.height)
      else if (['gloves', 'leave', 'stumped', 'wide'].includes(scene.contact)) held = handsAt(takes, keeperSpot, UP_PITCH, scale * looks.keeper.height)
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
    this.person('batter', { pose: strikes, at: mix(batter, { ...batter, z: nonStriker.z }, across), turn: UP_PITCH + Math.PI * halfTurns, scale, kit: kitOf(shot.batter), look: looks.batter, left, dim, near, sees: dim ? undefined : sees('batter') }, now, !playing && !out)
    this.person('partner', { pose: runs ?? STANDING.backingUp, at: mix(nonStriker, { ...nonStriker, z: batter.z }, across), turn: DOWN_PITCH + Math.PI * halfTurns, scale, kit: kitOf(shot.batter), look: lookOf(`${shot.batter?.id ?? ''}-partner`), near, sees: sees('partner') }, now, !runs)

    const bowled = shot.contacted && scene?.contact === 'bowled' ? (shot.moving ? clamp(p * 1.6) : 1) : 0
    const stumped = out === 'stumped' && counted !== null ? clamp((counted - STUMPING_MS + 60) / 140) : 0
    this.stumps(-STUMPS_Z, scale, Math.max(bowled, stumped))
    this.stumps(STUMPS_Z, scale, out === 'run_out' && counted !== null ? clamp(counted / 140) : 0)

    if (ballAt) this.placeBall(ballAt, p, shot, scene, partMs, color, since, held)
    for (const mesh of this.balls) if (!ballAt) mesh.visible = false
    if (settled && ballAt && scene) this.result(ballAt, scene, ball!, color)
    if (shot.aim != null) this.ring(CENTRE, shot.aim * 0.7, '#ffb020', 0.45, true)

    this.ground.rope.color.set(boundary ? color : '#ffffff')
    // The crowd is up for a boundary or a wicket, and sits down again.
    const big = shot.moving && (boundary || !!out)
    this.ground.cheer(big ? ease(clamp(since / 150)) * (1 - ease(clamp((since - 1100) / 700))) * (0.75 + 0.25 * Math.sin(since / 55)) : 0)
    batch.end()
    this.people.end()
    this.drawnAt = now
    if (render) this.renderer.render(this.scene, camera)

    const walking = [...this.walks.values()].some((w) => w.ms && now - w.start < w.ms)
    return walking || (!!ball && shot.moving && (p < 1 || clock < BOWLED_BY || (settled && since < (big ? 1900 : 800))))
  }

  /** Where the ball is, 0 to 1 through this part of it. */
  private path(scene: BallScene, ball: BallEvent, spots: Record<FieldZone, Spot>, shot: Shot, pose: 'pace' | 'spin'): (p: number) => P3 {
    const { scale } = CAMERAS[shot.view]
    if (shot.contacted) return (p) => flightAt({ scene, runs: ball.runs, spots, left: shot.left, scale, up: pose === 'spin', bowler: pose }, p)
    // From this bowler's own hand, taller or shorter than most, and as usual by the time it pitches.
    const { height } = looksOf(shot.bowler, 'bowler')
    return (p) => {
      const { pose: arm, at, ball: usual } = bowlerMove(pose, Math.min(p, RUN_UP) * DELIVERY_MS, scale)
      const flown = clamp((p - RUN_UP) / (1 - RUN_UP))
      const ball = flown ? deliveryAt({ scene, left: shot.left, pose, scale }, flown) : usual
      const by = (height - 1) * (1 - clamp(flown / BOUNCE))
      // Until it goes, it moves with the wrist too; that is straight by then.
      const [f, u, s] = flown ? [0, 0, 0] : handShift(bonesFor(arm, false)).map((v) => v * scale * height)
      return {
        x: ball.x + (usual.x - at.x) * by + f * Math.cos(DOWN_PITCH) + s * Math.sin(DOWN_PITCH),
        y: ball.y + (usual.y - at.y) * by + u,
        z: ball.z + (usual.z - at.z) * by - f * Math.sin(DOWN_PITCH) + s * Math.cos(DOWN_PITCH),
      }
    }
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
    clearTimeout(this.idle)
    this.shot = null
    this.canvas.removeEventListener('webglcontextlost', this.onLost)
    this.batch.dispose()
    this.people.dispose()
    this.ground.dispose()
    this.balls[0].geometry.dispose()
    for (const b of this.balls) b.material.dispose()
    this.sun.dispose()
    this.renderer.dispose()
    this.renderer.forceContextLoss()
    this.canvas.remove()
  }
}
