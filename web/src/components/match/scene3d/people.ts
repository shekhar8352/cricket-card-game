import {
  BufferAttribute, BufferGeometry, Color, DataTexture, FloatType, InstancedBufferAttribute, InstancedMesh, Matrix4, MeshDepthMaterial, MeshStandardMaterial, NearestFilter,
  RGBADepthPacking, RGBAFormat, type Material, type Scene,
} from 'three'
import { BONE, BONE_COUNT, REST, SIZES, type Frame3 } from '../../../lib/bodyPose'
import { bodyParts, type Detail, type PartName } from '../../../lib/bodyShape'
import type { Eyes } from '../../../lib/bodyLife'
import type { Look } from '../../../lib/looks'
import type { P3 } from '../../../lib/pitch3d'

/** What each part is painted; a part with no colour isn't worn. trim is the second colour of all of them. */
export type Paint = Partial<Record<PartName, string>> & { trim: string }

const MOST = 24
const PARTS: PartName[] = ['skin', 'shirt', 'collar', 'trousers', 'shoes', 'hair', 'gloves', 'mitts', 'pads', 'helmet', 'cap']
const STYLE: Record<Look['style'], number> = { short: 0, curly: 1, long: 2, shaved: 3 }
const BEARD: Record<Look['beard'], number> = { none: 0, stubble: 1, full: 2 }
const DETAILS: Detail[] = ['near', 'far', 'tiny']
/** Whose shadow each casts: nobody can tell a finger in one, so close up it is the simpler body's. */
const CASTS: Record<Detail, Detail> = { near: 'far', far: 'far', tiny: 'tiny' }

/** Hangs each point on the bones of whoever it belongs to, out of a texture that holds everybody's. */
const HANG = /* glsl */ `
  uniform highp sampler2D bones;
  /** Whose bones, and their beard. */
  attribute vec2 who;
  /** Which way their eyes are turned, and how far shut they are. */
  attribute vec3 sees;
  /** Their build, jaw, nose and hair (a quarter more under a hat): see lib/looks. */
  attribute vec4 looks;
  attribute vec4 boneOf;
  attribute vec4 boneShare;
  mat4 boneAt(float b) {
    int x = int(b + 0.5) * 3, y = int(who.x + 0.5);
    vec4 r0 = texelFetch(bones, ivec2(x, y), 0), r1 = texelFetch(bones, ivec2(x + 1, y), 0), r2 = texelFetch(bones, ivec2(x + 2, y), 0);
    return mat4(r0.x, r1.x, r2.x, 0., r0.y, r1.y, r2.y, 0., r0.z, r1.z, r2.z, 0., r0.w, r1.w, r2.w, 1.);
  }
  mat4 hung() {
    return boneShare.x * boneAt(boneOf.x) + boneShare.y * boneAt(boneOf.y) + boneShare.z * boneAt(boneOf.z) + boneShare.w * boneAt(boneOf.w);
  }
  /** How far this joint is bent, from 0, straight. */
  float bent(float a, float b) { return 1. - dot(normalize(boneAt(a)[1].xyz), normalize(boneAt(b)[1].xyz)); }
`

const PAINT = /* glsl */ `
  varying vec3 rest;
  varying vec3 paintA;
  varying vec3 paintB;
  varying vec4 mine;
  varying vec3 eyes;
  varying float bend; varying float size;
  float hash(vec3 p) { p = fract(p * .3183099 + .1); p *= 17.; return fract(p.x * p.y * p.z * (p.x + p.y + p.z)); }
  /** Smooth lumps, 0 to 1. */
  float lumps(vec3 x) {
    vec3 i = floor(x), f = fract(x);
    f = f * f * (3. - 2. * f);
    return mix(mix(mix(hash(i), hash(i + vec3(1, 0, 0)), f.x), mix(hash(i + vec3(0, 1, 0)), hash(i + vec3(1, 1, 0)), f.x), f.y),
      mix(mix(hash(i + vec3(0, 0, 1)), hash(i + vec3(1, 0, 1)), f.x), mix(hash(i + vec3(0, 1, 1)), hash(i + vec3(1, 1, 1)), f.x), f.y), f.z);
  }
  /** Cloth creases: narrow ridges with soft valleys between. */
  float crease(vec3 x) { float n = 1. - abs(2. * lumps(x) - 1.); return n * n; }
  /** The surface as if it stood out by high metres. */
  vec3 raised(vec3 at, vec3 n, float high, float front) {
    vec3 sx = dFdx(at), sy = dFdy(at), r1 = cross(sy, n), r2 = cross(n, sx);
    float det = dot(sx, r1) * front;
    return normalize(abs(det) * n - sign(det) * (dFdx(high) * r1 + dFdy(high) * r2));
  }
  /** Down an arm from its shoulder, and out from its palm. */
  vec2 arm(vec3 p) { vec2 d = vec2(p.y - NECK, abs(p.z) - SHOULDER); return vec2(dot(d, vec2(-.7317, .6816)), dot(d, vec2(.6816, .7317))); }
  /** 1 inside, where d is below 0, with a soft edge one pixel wide. */
  float inside(float d) { float w = fwidth(d) + 1e-5; return 1. - smoothstep(-w * .7, w * .7, d); }
`
/** Each part's colours, from where on the body at rest a pixel is. */
const PAINTERS: Record<PartName, string> = {
  skin: /* glsl */ `
    vec3 c = paintA;
    vec3 p = rest - vec3(0., ${SIZES.head.toFixed(4)}, 0.);
    float s = abs(p.z);
    if (p.y > -.16 && p.x > -.02 && s < .085) {
      float blush = smoothstep(1.3, .1, length(vec2((p.y + .03) / .034, (s - .046) / .03)));
      c *= mix(vec3(1.), vec3(1.06, .9, .88), blush * .6);
      // A shaved beard's shadow.
      float beard = smoothstep(-.036, -.054, p.y - .55 * max(0., .062 - p.x)) * smoothstep(-.014, .004, p.x) * step(s, .082) * smoothstep(-.15, -.125, p.y);
      // Clear of the cheeks and just under the lip.
      beard *= smoothstep(.0, .012, abs(p.x - .062) * .4 + max(0., -.05 - p.y) + max(0., .034 - s) * 1.2);
      float grain = .87 + .13 * hash(floor(p * 900.));
      c = mix(c, mine.w > 1.5 ? paintB * 1.15 : paintA * .5, beard * grain * (mine.w > 1.5 ? .93 : mine.w > .5 ? .55 : .14));
      fold = mine.w > 1.5 ? beard * .0012 * hash(floor(p * 500.)) : 0.;
      float half_ = 1. - pow(s / .0235, 2.);
      float line = -.0662 + .0012 * cos(s * 260.);
      float upper = max(line - p.y, p.y - line - (.0062 - .0016 * smoothstep(.006, .0, s)) * half_);
      float lower = max(p.y - line, line - .0088 * half_ - p.y);
      c = mix(c, paintA * vec3(.86, .66, .62), inside(max(min(upper, lower), s - .0235)) * .85);
      c = mix(c, paintA * vec3(.3, .16, .15), inside(max(abs(p.y - line) - .0009, s - .0225)));
      // Eyes: a white almond, a dark ring, and the lashes along the top.
      float u = (s - .0312) / .0162;
      float open_ = max(0., 1. - u * u);
      float y = p.y + .0042 - u * .0012;
      // The upper lid comes down over it, with the lashes.
      float top = y - mix(.0066, -.0044, eyes.z) * open_, low = -.0052 * open_ - y;
      float eye = inside(max(max(top, low), (abs(u) - 1.) * .0162));
      // Both eyes turn the same way, so one goes out as the other comes in.
      vec2 at = vec2(y - .0006 - eyes.y * .0026, p.z - sign(p.z) * .0312 - eyes.x * .0068);
      float ring = length(at);
      vec3 ball = mix(vec3(.78, .76, .73), vec3(.13, .06, .03), inside(ring - .0061));
      ball = mix(ball, vec3(.01), inside(ring - .0028));
      ball = mix(ball, vec3(1.), inside(length(at - vec2(.0022, .002)) - .0011));
      ball *= .62 + .38 * smoothstep(0., -.005, top);
      c = mix(c, paintA * .62, inside(max(abs(top - .0032) - .0006, (abs(u) - .95) * .0162)) * .5);
      c = mix(c, ball, eye);
      c = mix(c, vec3(.02, .012, .01), inside(max(abs(top) - .001, (abs(u) - 1.) * .0162)));
      // Brows, thinning outwards.
      float b = clamp((s - .0125) / .038, 0., 1.);
      float arch = .0155 + .006 * sin(b * 2.3) - .0035 * b;
      c = mix(c, paintB, inside(max(abs(p.y - arch) - mix(.0046, .0021, b), max(.0125 - s, s - .0505))) * .88);
      // Nostrils.
      c = mix(c, paintA * .3, inside(length(vec2((p.x - .1045) / 1.5, s - .0085)) - .0034) * step(p.y, -.0385) * step(-.047, p.y));
    }
    // A shaved head's shadow, where hair would be.
    if (mine.z > 2.5 && p.y > -.06) {
      float line = max(max(p.x - .074 + max(0., .062 - p.y) * .95, -.05 - p.y), .04 - length(vec2(p.x - .002, (p.y + .03) * .85)) - max(0., .055 - s));
      c = mix(c, mix(paintA, paintB, .6), smoothstep(.004, -.012, line) * .6);
    }
    // Nails, and creases at the knuckles.
    vec2 a = arm(rest);
    if (s > .2 && a.x > .55) c *= 1. - .1 * smoothstep(.6, 1., sin(a.x * 330.)) * step(.03, a.y);
  `,
  shirt: /* glsl */ `
    vec3 c = paintA;
    float s = abs(rest.z);
    float down = arm(rest).x;
    float cuff = max(.189 - down, .2 - s);
    float collar = max(1.497 - rest.x * .4 - rest.y, s - .085 - (rest.y - 1.49));
    // The buttoned opening at the throat.
    float placket = max(max(abs(rest.z) - .0125, 1.41 - rest.y), .02 - rest.x);
    float side = max(max(abs(rest.x + .006) - .03 - .02 * smoothstep(1.25, .9, rest.y), rest.y - 1.31 + 6. * abs(rest.x + .006) * abs(rest.x + .006)), .08 - s);
    c = mix(c, paintB, inside(min(min(cuff, collar), min(side, placket))));
    c = mix(c, paintA * .7, inside(max(abs(down - .1835) - .0012, .2 - s)));
    c = mix(c, vec3(.9), inside(min(length(vec2(rest.y - 1.475, rest.z)), length(vec2(rest.y - 1.435, rest.z))) - .0042) * step(.02, rest.x));
    float sleeve = smoothstep(.02, .08, down) * smoothstep(.17, .21, s);
    // It hangs in long folds, bunches where the body bends, and pulls from under the arms.
    float hang = crease(vec3(rest.x * 13., rest.y * 3.2 + rest.x * 4., rest.z * 13.) + 7.) * mix(.35, 1., smoothstep(1.35, 1., rest.y));
    float bunch = crease(vec3(rest.x * 6., rest.y * 17. + s * 14., rest.z * 6.)) * exp(-pow((rest.y - 1.09) / .1, 2.)) * (.35 + min(bend * 5., 1.4));
    vec2 pit = vec2(rest.y - 1.33, s - .16);
    float pull = pow(.5 + .5 * sin(atan(pit.x, -pit.y) * 7. + lumps(rest * 14.) * 7.), 2.) * exp(-length(pit) * 11.) * smoothstep(.02, .08, length(pit));
    float rings = crease(vec3(rest.x * 9., down * 24., arm(rest).y * 9.));
    fold = mix(hang * .0085 + bunch * .007 + pull * .004, rings * .0055, sleeve);
    c *= .87 + .13 * smoothstep(0., .006, fold);
    // The turned-up hem.
    c = mix(c, c * .75, inside(abs(rest.y - .915) - .0011));
  `,
  trousers: /* glsl */ `
    vec3 c = paintA;
    float stripe = abs(rest.x + .004) - .011;
    c = mix(c, paintB, inside(max(stripe, ${SIZES.hips.toFixed(3)} + .02 - abs(rest.z))));
    // Loose down the thigh, creased behind a bent knee, and gathered on the shoe.
    float knee = exp(-pow((rest.y - ${SIZES.knee.toFixed(3)}) / .07, 2.));
    fold = crease(vec3(rest.x * 14., rest.y * 3.5, rest.z * 14.)) * .006 * (1. - knee)
      + crease(vec3(rest.x * 6., rest.y * 30., rest.z * 6.)) * knee * (.0025 + min(bend, 1.) * .008) * smoothstep(.05, -.02, rest.x)
      + crease(vec3(rest.x * 7., rest.y * 27., rest.z * 7.)) * .009 * smoothstep(.24, .1, rest.y);
    c *= .87 + .13 * smoothstep(0., .005, fold);
  `,
  shoes: /* glsl */ `
    vec3 c = paintA;
    c = mix(c, vec3(.05, .06, .08), inside(rest.y - .0135));
    float slash = rest.x + rest.y * .9;
    c = mix(c, paintB, inside(max(abs(mod(slash - .012, .034) - .017) - .0062, max(max(.03 - slash, slash - .13), max(rest.y - .068, .024 - rest.y)))));
  `,
  collar: /* glsl */ `vec3 c = paintA;`,
  hair: /* glsl */ `
    // Strands from the crown, or curls.
    float strand = sin(atan(rest.z, rest.x + .03) * 90. + lumps(rest * 40.) * 5.);
    float curl = lumps(rest * 105.);
    vec3 c = paintA * (mine.z > .5 && mine.z < 1.5 ? .6 + .7 * curl : .88 + .16 * strand);
    fold = mine.z > .5 && mine.z < 1.5 ? curl * .006 : strand * .0005;
  `,
  gloves: /* glsl */ `
    vec3 c = paintA;
    vec2 a = arm(rest);
    // Padded rolls across the back, a plain palm, and a band at the wrist.
    float back = smoothstep(.026, .034, a.y);
    float roll = abs(sin(a.x * 185.));
    float hand = smoothstep(.515, .53, a.x);
    fold = roll * .0045 * back * hand;
    c *= mix(1., .72 + .28 * smoothstep(0., .45, roll), back * hand);
    c = mix(c, vec3(.78, .7, .58), (1. - back) * hand * .55);
    c = mix(c, paintB, inside(abs(a.x - .475) - .0125));
  `,
  mitts: /* glsl */ `
    vec3 c = paintA;
    vec2 a = arm(rest);
    // Rubber on the palm, seams on the back.
    float palm = smoothstep(.028, .02, a.y) * smoothstep(.5, .52, a.x);
    c = mix(c, paintB, palm * .85);
    fold = palm * .0012 * step(.5, fract(a.x * 130.)) + .002 * abs(sin(a.x * 120.)) * (1. - palm) * smoothstep(.53, .55, a.x);
    c = mix(c, paintB, inside(abs(a.x - .455) - .016));
  `,
  pads: /* glsl */ `
    vec3 c = paintA;
    float s = abs(rest.z) - ${SIZES.hips.toFixed(3)}, up = rest.y - ${SIZES.knee.toFixed(3)};
    float round_ = atan(s, rest.x + .004);
    float front = step(0., rest.x);
    // Upright canes on the shin and above the knee, rolls between.
    float canes = abs(sin(round_ * 4.5)), plain = smoothstep(-.06, -.07, up) + smoothstep(.085, .095, up);
    fold = canes * .007 * plain * front;
    c *= mix(1., .7 + .3 * smoothstep(0., .4, canes), plain * front);
    c = mix(c, c * .72, inside(min(min(abs(up + .058), abs(up + .012)), min(abs(up - .035), abs(up - .083))) - .0022) * front);
    c = mix(c, vec3(.16, .18, .22), 1. - smoothstep(-.02, -.012, rest.x));
    c = mix(c, paintB, inside(abs(up - .083 - .012) - .006) * front);
  `,
  helmet: /* glsl */ `
    vec3 c = paintA;
    vec3 p = rest - vec3(0., HEAD, 0.);
    float s = abs(p.z);
    // Padding inside, vents along the top, and an edge in the second colour.
    float deep = length(vec3((p.x + .012) / .129, (p.y - .024) / .126, p.z / .108));
    c = mix(c, vec3(.05), smoothstep(.965, .93, deep) * step(p.x, .1));
    float vent = max(abs(s - .036 - .1 * max(0., p.x)) - .0042, max(abs(p.x + .022) - .036, .09 - p.y));
    c = mix(c, vec3(.02), inside(vent));
    c = mix(c, paintB, inside(max(abs(p.y - .043) - .0028, .02 - p.x)) * step(p.x, .125));
    c = mix(c, paintB, inside(max(length(vec2(p.y - .072, p.z)) - .0135, .06 - p.x)));
  `,
  cap: /* glsl */ `
    vec3 c = paintA;
    vec3 p = rest - vec3(0., HEAD, 0.);
    float crown = step(.04, p.y + max(0., p.x - .06) * .2);
    float seam = abs(sin(atan(p.z, p.x + .0165) * 3.));
    float out_ = length(p.xz + vec2(.0165, 0.));
    c = mix(c, c * .7, inside(seam * out_ - .0024) * crown);
    c = mix(c, paintB, inside(max(length(vec2(p.y - .075, p.z)) - .0145, .05 - p.x)));
    c = mix(c, paintB, inside(out_ - .0105) * step(.13, p.y));
    // Stitching round the peak.
    c = mix(c, c * .75, inside(abs(length(vec2(p.x - .098, p.z)) - .06) - .0009) * step(.105, p.x));
  `,
}
const ROUGH: Record<PartName, number> = { skin: 0.58, shirt: 0.86, collar: 0.86, trousers: 0.88, shoes: 0.55, hair: 0.7, gloves: 0.75, mitts: 0.7, pads: 0.68, helmet: 0.38, cap: 0.85 }

/** Where a point of the body at rest is on this particular body: p, moved out along n. */
const FULLER = `(looks.x * .012 * (1. + .6 * exp(-pow((p.y - 1.06) / .09, 2.))) * smoothstep(1.49, 1.4, p.y))`
const SHAPERS: Partial<Record<PartName, string>> = {
  skin: /* glsl */ `
    vec3 q = p - vec3(0., HEAD, 0.);
    float headed = smoothstep(-.15, -.115, q.y) * step(abs(p.z), .11);
    float low = smoothstep(-.015, -.07, q.y);
    p.z *= 1. + .11 * looks.y * low * headed;
    p.x += .006 * looks.y * low * headed * smoothstep(.04, .08, q.x);
    p.xy += vec2(.007, -.0035) * looks.z * exp(-dot(q - vec3(.112, -.028, 0.), q - vec3(.112, -.028, 0.)) / .0002);
    // A full beard has some depth.
    if (who.y > 1.5) p += n * .0035 * smoothstep(-.04, -.066, q.y) * smoothstep(.01, .04, q.x) * headed * smoothstep(.02, .034, abs(q.z) + max(0., -.078 - q.y) * 3.);
    vec2 d = vec2(p.y - NECK, abs(p.z) - SHOULDER);
    float down = dot(d, vec2(-.7317, .6816));
    p += n * looks.x * .0055 * smoothstep(.5, .4, down) * step(.17, abs(p.z));
  `,
  shirt: `p += n * ${FULLER} * mix(1., .6, smoothstep(.18, .24, abs(p.z)));`,
  trousers: `p += n * mix(looks.x * .007, ${FULLER}, smoothstep(.75, .95, p.y)) * smoothstep(.1, .3, p.y);`,
  hair: /* glsl */ `
    vec3 q = p - vec3(0., HEAD, 0.);
    // Flat under a hat.
    float free = fract(looks.w) > .1 ? smoothstep(.02, -.015, q.y) : 1.;
    if (looks.w > 1.5) {
      // Down to the collar behind.
      float behind = smoothstep(.0, -.05, q.x) * smoothstep(.03, -.045, q.y);
      p += n * .005 * free + vec3(-.004, -.062, 0.) * behind;
    } else if (looks.w > .5) p += n * (.011 + .003 * sin(p.x * 210.) * sin(p.y * 190.) * sin(p.z * 200.)) * smoothstep(-.05, .0, q.y) * free;
  `,
}
const SIZE = `#define HEAD ${SIZES.head.toFixed(4)}\n#define NECK ${SIZES.neck.toFixed(4)}\n#define SHOULDER ${SIZES.shoulder.toFixed(4)}\n`

interface Someone { who: number; look: Look }

/** Smooth, jointed people. Everybody is drawn in one go for each part of the body, however many there are. */
export class People {
  private data = new Float32Array(MOST * BONE_COUNT * 3 * 4)
  private bones = new DataTexture(this.data, BONE_COUNT * 3, MOST, RGBAFormat, FloatType)
  private meshes: { part: PartName; detail: Detail; mesh: InstancedMesh; who: InstancedBufferAttribute; sees: InstancedBufferAttribute; looks: InstancedBufferAttribute; a: InstancedBufferAttribute; b: InstancedBufferAttribute; shades: Someone[] }[] = []
  private materials: Material[] = []
  private count = 0
  private color = new Color()

  constructor(scene: Scene) {
    this.bones.minFilter = this.bones.magFilter = NearestFilter
    const hang = (material: Material, part: PartName, shadow = false) => {
      material.onBeforeCompile = (shader) => {
        shader.uniforms.bones = { value: this.bones }
        const shape = SHAPERS[part] ?? ''
        const bend = part === 'shirt' ? `bent(${BONE.pelvis}., ${BONE.chest}.)`
          : part === 'trousers' ? `position.z > 0. ? bent(${BONE.thigh}., ${BONE.shin}.) : bent(${BONE.thigh + BONE.left}., ${BONE.shin + BONE.left}.)` : '0.'
        shader.vertexShader = shader.vertexShader
          .replace('#include <common>', `#include <common>\n${SIZE}${HANG}vec3 shaped(vec3 p, vec3 n) { ${shape} return p; }\n${shadow ? '' : 'attribute vec3 colorA; attribute vec3 colorB; varying vec3 rest; varying vec3 paintA; varying vec3 paintB; varying vec4 mine; varying vec3 eyes; varying float bend; varying float size;'}`)
          .replace('#include <beginnormal_vertex>', '#include <beginnormal_vertex>\nobjectNormal = mat3(hung()) * objectNormal;')
          .replace('#include <begin_vertex>', `vec3 transformed = (hung() * vec4(shaped(position, normal), 1.)).xyz;${shadow ? '' : `rest = position; paintA = colorA; paintB = colorB; mine = vec4(looks.xy, looks.w, who.y); eyes = sees; bend = ${bend}; size = length(boneAt(0.)[1].xyz);`}`)
        if (shadow) return
        shader.fragmentShader = shader.fragmentShader
          .replace('#include <common>', `#include <common>\n${SIZE}${PAINT}`)
          .replace('#include <color_fragment>', `float fold = 0.; { ${PAINTERS[part]} diffuseColor.rgb = c; }`)
          // Too far away to see a crease, it would only shimmer.
          .replace('#include <normal_fragment_maps>', 'normal = raised(-vViewPosition, normal, fold * size * smoothstep(.012, .003, length(fwidth(rest))), faceDirection);')
      }
      material.customProgramCacheKey = () => `people-${part}-${shadow}`
      this.materials.push(material)
      return material
    }
    const still = new Matrix4()
    for (const part of PARTS) {
      const material = hang(new MeshStandardMaterial({ roughness: ROUGH[part] }), part)
      const shadow = hang(new MeshDepthMaterial({ depthPacking: RGBADepthPacking }), part, true)
      for (const detail of DETAILS) {
        const p = bodyParts(detail)[part]
        if (!p) continue
        const g = new BufferGeometry()
        g.setAttribute('position', new BufferAttribute(p.position, 3))
        g.setAttribute('normal', new BufferAttribute(p.normal, 3))
        g.setAttribute('boneOf', new BufferAttribute(p.bones, 4))
        g.setAttribute('boneShare', new BufferAttribute(p.weights, 4))
        g.setIndex(new BufferAttribute(p.index, 1))
        const [who, sees, looks, a, b] = [2, 3, 4, 3, 3].map((n) => new InstancedBufferAttribute(new Float32Array(MOST * n), n))
        g.setAttribute('who', who)
        g.setAttribute('sees', sees)
        g.setAttribute('looks', looks)
        g.setAttribute('colorA', a)
        g.setAttribute('colorB', b)
        const mesh = new InstancedMesh(g, material, MOST)
        for (let i = 0; i < MOST; i++) mesh.setMatrixAt(i, still)
        mesh.customDepthMaterial = shadow
        mesh.castShadow = CASTS[detail] === detail
        mesh.receiveShadow = true
        mesh.frustumCulled = false
        const shades: Someone[] = []
        // After those it draws come those it only casts a shadow for.
        let drawn = 0
        mesh.onBeforeShadow = () => { drawn = mesh.count; mesh.count += shades.length }
        mesh.onAfterShadow = () => { mesh.count = drawn }
        this.meshes.push({ part, detail, mesh, who, sees, looks, a, b, shades })
        scene.add(mesh)
      }
    }
    this.begin()
  }

  begin() {
    this.count = 0
    for (const m of this.meshes) { m.mesh.count = 0; m.shades.length = 0 }
  }

  /** turn and scale are as for worldPoint. */
  add(frames: Frame3[], at: P3, turn: number, scale: number, paint: Paint, look: Look, detail: Detail, eyes: Eyes, blink: number) {
    const who = this.count
    if (who >= MOST) return
    this.count++
    const [c, s] = [Math.cos(turn) * scale, Math.sin(turn) * scale]
    for (let b = 0; b < BONE_COUNT; b++) {
      const { o, x, y, z } = frames[b]
      const r = REST[b]
      // Undo the bone's place at rest, then put it where it is now.
      const m = [0, 1, 2].map((i) => [0, 1, 2].map((k) => x[i] * r.x[k] + y[i] * r.y[k] + z[i] * r.z[k]))
      const t = [0, 1, 2].map((i) => o[i] - m[i][0] * r.o[0] - m[i][1] * r.o[1] - m[i][2] * r.o[2])
      const row = (n: number, f: (k: number) => number, by: number) => {
        const q = (who * BONE_COUNT * 3 + b * 3 + n) * 4
        for (let k = 0; k < 4; k++) this.data[q + k] = f(k)
        this.data[q + 3] += by
      }
      const v = (i: number, k: number) => (k < 3 ? m[i][k] : t[i])
      row(0, (k) => c * v(0, k) + s * v(2, k), at.x)
      row(1, (k) => scale * v(1, k), at.y)
      row(2, (k) => -s * v(0, k) + c * v(2, k), at.z)
    }
    const covered = !!paint.helmet || look.headwear !== 'bare'
    for (const m of this.meshes) {
      const main = paint[m.part]
      if (!main) continue
      if (m.detail !== detail) { if (m.detail === CASTS[detail]) m.shades.push({ who, look }); continue }
      const i = m.mesh.count++
      m.who.setXY(i, who, BEARD[look.beard])
      m.sees.setXYZ(i, eyes.aside, eyes.up, blink)
      m.looks.setXYZW(i, look.build, look.jaw, look.nose, STYLE[look.style] + (covered ? 0.25 : 0))
      this.color.set(main).toArray(m.a.array, i * 3)
      this.color.set(m.part === 'skin' ? look.hair : paint.trim).toArray(m.b.array, i * 3)
    }
  }

  end() {
    this.bones.needsUpdate = true
    for (const { mesh, who, sees, looks, a, b, shades } of this.meshes) {
      shades.forEach((one, k) => {
        who.setXY(mesh.count + k, one.who, 0)
        looks.setXYZW(mesh.count + k, one.look.build, one.look.jaw, one.look.nose, STYLE[one.look.style])
      })
      mesh.visible = mesh.count + shades.length > 0
      who.needsUpdate = sees.needsUpdate = looks.needsUpdate = a.needsUpdate = b.needsUpdate = true
    }
  }

  dispose() {
    for (const { mesh } of this.meshes) { mesh.geometry.dispose(); mesh.dispose() }
    for (const m of this.materials) m.dispose()
    this.bones.dispose()
  }
}
