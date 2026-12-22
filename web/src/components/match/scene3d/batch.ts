import {
  BoxGeometry, Color, CylinderGeometry, InstancedMesh, LatheGeometry, Matrix4, MeshStandardMaterial, Quaternion, SphereGeometry, Vector2, Vector3,
  type BufferGeometry, type Scene,
} from 'three'
import type { P3 } from '../../../lib/pitch3d'

export type Shape = 'limb' | 'ball' | 'dome' | 'box' | 'torso'

const SHAPES: Record<Shape, { make: () => BufferGeometry; most: number }> = {
  /** A bone: along y, narrowing upwards. */
  limb: { make: () => new CylinderGeometry(0.78, 1, 1, 10), most: 520 },
  ball: { make: () => new SphereGeometry(1, 12, 8), most: 420 },
  dome: { make: () => new SphereGeometry(1, 16, 8, 0, Math.PI * 2, 0, Math.PI * 0.56), most: 40 },
  box: { make: () => new BoxGeometry(1, 1, 1), most: 120 },
  /** From the hips, 0, to the neck, 1. */
  torso: { make: () => new LatheGeometry([[0, -0.06], [0.8, -0.06], [0.76, 0.2], [0.88, 0.5], [0.99, 0.76], [1, 0.9], [0.9, 1], [0.6, 1.07], [0.3, 1.11], [0, 1.12]].map(([x, y]) => new Vector2(x, y)), 18), most: 24 },
}

const UP = new Vector3(0, 1, 0)
const vector = (p: P3) => new Vector3(p.x, p.y, p.z)

/**
 * Everything that moves, drawn in one go per shape however many there are, so
 * twelve players cost a phone five drawings and not three hundred.
 */
export class Batch {
  private meshes = {} as Record<Shape, InstancedMesh>
  private used = {} as Record<Shape, number>
  private matrix = new Matrix4()
  private turn = new Quaternion()
  private color = new Color()
  private material = new MeshStandardMaterial({ roughness: 0.72 })

  constructor(scene: Scene) {
    for (const shape of Object.keys(SHAPES) as Shape[]) {
      const { make, most } = SHAPES[shape]
      const mesh = new InstancedMesh(make(), this.material, most)
      mesh.castShadow = true
      mesh.receiveShadow = true
      mesh.frustumCulled = false
      this.meshes[shape] = mesh
      scene.add(mesh)
    }
    this.begin()
  }

  begin() {
    for (const shape of Object.keys(SHAPES) as Shape[]) this.used[shape] = 0
  }

  private put(shape: Shape, color: string) {
    const i = this.used[shape]
    if (i >= SHAPES[shape].most) return
    this.used[shape] = i + 1
    this.meshes[shape].setMatrixAt(i, this.matrix)
    this.meshes[shape].setColorAt(i, this.color.set(color))
  }

  /** From a to b, wide at a. */
  limb(a: P3, b: P3, radius: number, color: string) {
    const from = vector(a)
    const along = vector(b).sub(from)
    const length = along.length() || 1e-4
    this.turn.setFromUnitVectors(UP, along.clone().divideScalar(length))
    this.matrix.compose(from.addScaledVector(along, 0.5), this.turn, new Vector3(radius, length, radius))
    this.put('limb', color)
  }

  ball(at: P3, radius: number, color: string) {
    this.matrix.makeScale(radius, radius, radius).setPosition(at.x, at.y, at.z)
    this.put('ball', color)
  }

  /** Any shape on its own three axes, each as long as the shape is that way. */
  shape(shape: Shape, at: P3, x: Vector3, y: Vector3, z: Vector3, color: string) {
    this.matrix.makeBasis(x, y, z)
    // Left-handed axes would turn it inside out; every shape here is the same both ways along x.
    if (this.matrix.determinant() < 0) this.matrix.makeBasis(x.clone().negate(), y, z)
    this.matrix.setPosition(at.x, at.y, at.z)
    this.put(shape, color)
  }

  end() {
    for (const shape of Object.keys(SHAPES) as Shape[]) {
      const mesh = this.meshes[shape]
      mesh.count = this.used[shape]
      mesh.instanceMatrix.needsUpdate = true
      if (mesh.instanceColor) mesh.instanceColor.needsUpdate = true
    }
  }

  dispose() {
    for (const mesh of Object.values(this.meshes)) {
      mesh.geometry.dispose()
      mesh.dispose()
    }
    this.material.dispose()
  }
}
