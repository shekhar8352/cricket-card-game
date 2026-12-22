import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { PlayerFigure } from '../components/card/PlayerFigure'
import { ACTIONS, actionBall, poseAt } from './figureMotion'
import { POSES, jointsOf, type Point, type PoseName } from './figurePose'
import { KITS } from './kits'
import { lookOf, type Look } from './looks'

const bad: string[] = []
const check = (cond: boolean, what: string) => { if (!cond) bad.push(what) }
const names = Object.keys(POSES) as PoseName[]
const ids = Array.from({ length: 80 }, (_, i) => `player-${i}`)
const idWith = (what: string, is: (l: Look) => boolean) => {
  const id = ids.find((i) => is(lookOf(i)))
  if (!id) throw new Error(`nobody with ${what}`)
  return id
}
const draw = (id: string, pose: PoseName, more: { country?: string; at?: number } = {}) =>
  renderToStaticMarkup(createElement(PlayerFigure, { card: { id, role: 'BAT', bowlType: 'pace', batHand: 'right', country: more.country ?? 'IND' }, pose, at: more.at }))

// A card's player looks as they do in the match, in every pose, and in the middle of an action.
for (const id of ids.slice(0, 12)) for (const pose of names) {
  const { skin } = lookOf(id)
  for (const at of [undefined, 0.2, 0.5, 0.8]) {
    const svg = draw(id, pose, { at })
    check(svg.includes(`fill="${skin}"`), `${id}, ${pose} at ${at}: not their own skin`)
    check(!/NaN|undefined|Infinity/.test(svg), `${id}, ${pose} at ${at}: broken drawing`)
    // A team sheet draws dozens of these at once.
    const shapes = svg.match(/<(path|circle|ellipse|rect)/g)!.length
    check(shapes <= 110, `${id}, ${pose}: ${shapes} shapes`)
  }
}
// They don't change with the shirt, and no two are bound to be alike.
{
  const face = (svg: string) => svg.match(/<g data-part="face".*?<\/g>/s)?.[0] ?? ''
  const a = face(draw('player-3', 'pace'))
  check(a.length > 0 && a === face(draw('player-3', 'pace', { country: 'AUS' })), 'the face changes with the country')
  const faces = new Set(ids.map((i) => face(draw(i, 'pace'))))
  check(faces.size > 40, `only ${faces.size} faces among ${ids.length}`)
}
// Beards and headwear as in the match; a helmet covers everyone's hair but not a beard.
{
  const has = (id: string, pose: PoseName, part: string) => draw(id, pose).includes(`data-part="${part}"`)
  const [full, stubble, none] = [idWith('a beard', (l) => l.beard === 'full'), idWith('stubble', (l) => l.beard === 'stubble'), idWith('no beard', (l) => l.beard === 'none')]
  for (const pose of ['bat', 'keeper', 'pace'] as const) check(has(full, pose, 'beard') && has(stubble, pose, 'beard') && !has(none, pose, 'beard'), `${pose}: the wrong beards`)
  for (const wear of ['cap', 'hat', 'bare'] as const) {
    const id = idWith(wear, (l) => l.headwear === wear)
    for (const w of ['cap', 'hat', 'helmet'] as const) {
      check(has(id, 'spin', w) === (w === wear), `someone in a ${wear} bowls ${w === wear ? 'without it' : `in a ${w}`}`)
      check(has(id, 'bat', w) === (w === 'helmet'), `bats in a ${w}`)
    }
  }
  const cap = idWith('a cap', (l) => l.headwear === 'cap')
  check(draw(cap, 'pace', { country: 'AUS' }).includes(KITS.AUS.helmet), 'the cap is not the team\'s')
}

// The ball goes round with a bowler's bent wrist until it is let go: always a finger's length from the wrist.
for (const name of ['pace', 'spin'] as const) {
  const { key } = ACTIONS[name]
  let moved = 0
  for (let t = 0; t <= key; t += 0.01) {
    const j = jointsOf(poseAt(name, t))
    const { mid, end } = j.right.arm
    const d = Math.hypot(end.x - mid.x, end.y - mid.y)
    const wrist: Point = { x: end.x - ((end.x - mid.x) / d) * 3.2, y: end.y - ((end.y - mid.y) / d) * 3.2 }
    const { at } = actionBall(name, t)!
    check(Math.abs(Math.hypot(at.x - wrist.x, at.y - wrist.y) - 6.6) < 0.4, `${name} at ${t.toFixed(2)}: the ball is ${Math.hypot(at.x - wrist.x, at.y - wrist.y).toFixed(1)} from the wrist`)
    moved = Math.max(moved, Math.hypot(at.x - j.ball!.x, at.y - j.ball!.y))
  }
  check(moved > 2.5, `${name}: the ball ignores the wrist, ${moved.toFixed(1)}`)
}

if (bad.length) throw new Error(`${bad.length}: ${bad.filter((_, i) => i % Math.ceil(bad.length / 20) === 0).join('\n')}`)
console.log('cardFigure ok')
