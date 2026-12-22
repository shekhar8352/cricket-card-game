import {
  BackSide, CanvasTexture, CircleGeometry, Color, CylinderGeometry, DoubleSide, InstancedMesh, LatheGeometry, Matrix4, Mesh, MeshBasicMaterial, MeshStandardMaterial,
  PlaneGeometry, RepeatWrapping, SRGBColorSpace, TorusGeometry, Vector2, type BufferGeometry, type Material, type Object3D, type Scene, type Texture,
} from 'three'
import { ROPE_RADIUS, STUMPS_Z, toWorld, type ViewName } from '../../../lib/pitch3d'

/** The drawn field's ring, in metres. */
const INNER_RING = 52 * 0.7
export const CENTRE = toWorld({ x: 100, y: 100 })

function painted(width: number, height: number, paint: (c: CanvasRenderingContext2D) => void): CanvasTexture {
  const canvas = document.createElement('canvas')
  canvas.width = width
  canvas.height = height
  const c = canvas.getContext('2d')
  if (c) paint(c)
  const texture = new CanvasTexture(canvas)
  texture.colorSpace = SRGBColorSpace
  texture.anisotropy = 8
  return texture
}

/** The same scatter every time, so the crowd doesn't change between matches. */
function scatter(seed: number) {
  let s = seed
  return () => {
    s = (s * 16807) % 2147483647
    return s / 2147483647
  }
}

function grass(c: CanvasRenderingContext2D) {
  const { width: w } = c.canvas
  c.fillStyle = '#1f7a40'
  c.fillRect(0, 0, w, w)
  // Mown up and down, then across.
  const stripe = w / 22
  for (let i = 0; i < 22; i += 2) {
    c.fillStyle = 'rgba(255,255,255,0.06)'
    c.fillRect(i * stripe, 0, stripe, w)
    c.fillStyle = 'rgba(0,0,0,0.05)'
    c.fillRect(0, i * stripe, w, stripe)
  }
  const random = scatter(7)
  for (let i = 0; i < 9000; i++) {
    c.fillStyle = random() > 0.5 ? 'rgba(255,255,255,0.045)' : 'rgba(0,30,10,0.07)'
    c.fillRect(random() * w, random() * w, 2, 3)
  }
}

function strip(c: CanvasRenderingContext2D) {
  const { width: w, height: h } = c.canvas
  c.fillStyle = '#cdb184'
  c.fillRect(0, 0, w, h)
  const random = scatter(11)
  for (let i = 0; i < 2600; i++) {
    c.fillStyle = random() > 0.6 ? 'rgba(120,85,45,0.12)' : 'rgba(255,245,220,0.12)'
    c.fillRect(random() * w, random() * h, 2, 6 + random() * 14)
  }
  // Worn where the bowlers land, both ends.
  for (const y of [0.1, 0.9]) {
    const worn = c.createRadialGradient(w / 2, h * y, 4, w / 2, h * y, w * 0.5)
    worn.addColorStop(0, 'rgba(120,80,40,0.35)')
    worn.addColorStop(1, 'rgba(120,80,40,0)')
    c.fillStyle = worn
    c.fillRect(0, h * y - w, w, w * 2)
  }
}

function crowd(c: CanvasRenderingContext2D) {
  const { width: w, height: h } = c.canvas
  c.fillStyle = '#17263a'
  c.fillRect(0, 0, w, h)
  const random = scatter(23)
  const shirts = ['#e8eef5', '#ffb020', '#1f9657', '#2f6fd0', '#c9d3df', '#d9534f', '#6f7f94']
  for (let row = 0; row < h; row += 8) {
    for (let x = 0; x < w; x += 6) {
      if (random() < 0.16) continue
      c.fillStyle = shirts[Math.floor(random() * shirts.length)]
      c.globalAlpha = 0.5 + random() * 0.4
      c.fillRect(x + random() * 2, row + 3, 4, 5)
      c.fillStyle = '#a97a56'
      c.fillRect(x + 1 + random() * 2, row + 1, 2, 2)
    }
  }
  c.globalAlpha = 1
}

function boards(c: CanvasRenderingContext2D) {
  const { width: w, height: h } = c.canvas
  c.fillStyle = '#0b2a1c'
  c.fillRect(0, 0, w, h)
  c.fillStyle = '#ffb020'
  c.font = `700 ${h * 0.72}px "Barlow Condensed", Barlow, sans-serif`
  c.textAlign = 'center'
  c.textBaseline = 'middle'
  c.fillText('PITCH 7', w / 2, h * 0.54)
}

export interface Ground {
  rope: MeshStandardMaterial
  /** From high up, where people are bigger than life, the strip is wider and the ring is marked. */
  showFor: (view: ViewName) => void
  /** The crowd, from 0, watching, to 1, on its feet. */
  cheer: (level: number) => void
  dispose: () => void
}

/** Everything that stays put: grass, strip, rope, ring, boards and stands. */
export function buildGround(scene: Scene): Ground {
  const made: (BufferGeometry | Material | Texture)[] = []
  const keep = <T extends BufferGeometry | Material | Texture>(x: T): T => { made.push(x); return x }
  const add = <T extends Object3D>(o: T, x = CENTRE.x, y = 0, z = CENTRE.z): T => { o.position.set(x, y, z); scene.add(o); return o }
  scene.background = new Color('#0a1622')

  const turf = add(new Mesh(keep(new CircleGeometry(74, 72)), keep(new MeshStandardMaterial({ map: keep(painted(1024, 1024, grass)), roughness: 1 }))))
  turf.rotation.x = -Math.PI / 2
  turf.receiveShadow = true

  const white = keep(new MeshStandardMaterial({ color: '#ffffff', roughness: 0.8 }))
  const pitch = add(new Mesh(keep(new PlaneGeometry(3.05, 22.6)), keep(new MeshStandardMaterial({ map: keep(painted(256, 1024, strip)), roughness: 1 }))), 0, 0.012, 0)
  pitch.rotation.x = -Math.PI / 2
  pitch.receiveShadow = true
  const lines: Mesh[] = []
  const line = (x: number, z: number, width: number, depth: number) => {
    const m = add(new Mesh(keep(new PlaneGeometry(width, depth)), white), x, 0.02, z)
    m.rotation.x = -Math.PI / 2
    m.receiveShadow = true
    lines.push(m)
  }
  for (const end of [-1, 1]) {
    line(0, end * (STUMPS_Z - 1.22), 3.3, 0.07) // popping crease
    line(0, end * STUMPS_Z, 2.64, 0.06) // bowling crease
    for (const side of [-1, 1]) line(side * 1.32, end * (STUMPS_Z - 0.1), 0.06, 2.3) // return creases
  }

  const rope = keep(new MeshStandardMaterial({ color: '#ffffff', roughness: 0.6 }))
  const round = add(new Mesh(keep(new TorusGeometry(ROPE_RADIUS, 0.42, 6, 120)), rope), CENTRE.x, 0.2)
  round.rotation.x = -Math.PI / 2

  // The ring, as the discs that mark it.
  const discs = add(new InstancedMesh(keep(new CylinderGeometry(0.55, 0.55, 0.05, 10)), white, 40))
  const m = new Matrix4()
  for (let i = 0; i < 40; i++) {
    const a = (i / 40) * Math.PI * 2
    discs.setMatrixAt(i, m.makeTranslation(INNER_RING * Math.cos(a), 0.03, INNER_RING * Math.sin(a)))
  }

  const repeated = (t: CanvasTexture, x: number, y: number) => { t.wrapS = t.wrapT = RepeatWrapping; t.repeat.set(x, y); return keep(t) }
  add(new Mesh(keep(new CylinderGeometry(ROPE_RADIUS + 3.4, ROPE_RADIUS + 3.4, 1.3, 96, 1, true)), keep(new MeshBasicMaterial({ map: repeated(painted(256, 32, boards), -54, 1), side: BackSide }))), CENTRE.x, 0.65)

  const tier = (points: [number, number][], material: Material) => add(new Mesh(keep(new LatheGeometry(points.map(([r, y]) => new Vector2(r, y)), 72)), material))
  const watching = new Color('#7d8794')
  const onFeet = new Color('#e6ebf2')
  const people = keep(new MeshStandardMaterial({ map: repeated(painted(256, 128, crowd), 26, 3), side: DoubleSide, roughness: 1, color: watching }))
  const concrete = keep(new MeshStandardMaterial({ color: '#28384a', side: DoubleSide, roughness: 1 }))
  tier([[74, 0], [74, 2.4]], concrete)
  tier([[74, 2.4], [90, 11]], people)
  tier([[90, 11], [90, 14.5]], concrete)
  tier([[89, 14.5], [104, 25]], people)
  tier([[104, 25], [104, 31], [94, 32.5]], concrete)

  return {
    rope,
    showFor: (view) => {
      const close = view === 'close'
      const by = close ? 1 : 2.4
      discs.visible = !close
      round.scale.z = close ? 0.3 : 1
      pitch.scale.x = by
      for (const l of lines) l.scale.set(by, close ? 1 : 3, 1)
    },
    cheer: (level) => { people.color.lerpColors(watching, onFeet, level) },
    dispose: () => {
      discs.dispose()
      for (const x of made) x.dispose()
    },
  }
}
