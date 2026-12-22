import { BAT_LENGTH, BONES, POSES, jointsOf, type Joints, type Point, type PoseName } from './figurePose'
import { ACTIONS, actionBall, poseAt } from './figureMotion'

function ok(cond: boolean, what: string) {
  if (!cond) throw new Error(what)
}
const dist = (a: Point, b: Point) => Math.hypot(a.x - b.x, a.y - b.y)
const near = (a: number, b: number, within: number) => Math.abs(a - b) <= within
const names = Object.keys(POSES) as PoseName[]
const STEPS = 200
const times = Array.from({ length: STEPS + 1 }, (_, i) => i / STEPS)
const points = (j: Joints): Record<string, Point> => ({
  hip: j.hip, head: j.head, rightElbow: j.right.arm.mid, rightHand: j.right.arm.end, leftElbow: j.left.arm.mid, leftHand: j.left.arm.end,
  rightKnee: j.right.leg.mid, rightFoot: j.right.leg.end, leftKnee: j.left.leg.mid, leftFoot: j.left.leg.end, ...(j.bat ? { toe: j.bat.toe } : {}),
})
const bendAt = (a: Point, joint: Point, b: Point) =>
  (Math.acos(Math.max(-1, Math.min(1, ((a.x - joint.x) * (b.x - joint.x) + (a.y - joint.y) * (b.y - joint.y)) / (dist(a, joint) * dist(b, joint))))) * 180) / Math.PI

for (const name of names) {
  const rest = points(jointsOf(POSES[name]))
  // Starts and ends in the card's still pose.
  for (const t of [0, 1]) {
    const p = points(jointsOf(poseAt(name, t)))
    for (const k of Object.keys(rest)) ok(dist(p[k], rest[k]) < 0.3, `${name} at ${t}: ${k} is ${dist(p[k], rest[k])} from the still pose`)
  }

  let before: Record<string, Point> | undefined
  for (const t of times) {
    const j = jointsOf(poseAt(name, t))
    // Bones never stretch.
    for (const s of ['right', 'left'] as const) {
      ok(near(dist(j[s].arm.root, j[s].arm.mid), BONES.upperArm, 0.01) && near(dist(j[s].arm.mid, j[s].arm.end), BONES.foreArm, 0.01), `${name} at ${t}: ${s} arm stretches`)
      ok(near(dist(j[s].leg.root, j[s].leg.mid), BONES.thigh, 0.01) && near(dist(j[s].leg.mid, j[s].leg.end), BONES.shin, 0.01), `${name} at ${t}: ${s} leg stretches`)
      // A batter never lets go.
      if (j.bat) ok(near(dist(j.bat.top, j[s].arm.end) + dist(j[s].arm.end, j.bat.toe), BAT_LENGTH, 0.02), `${name} at ${t}: ${s} hand is off the bat`)
    }
    const p = points(j)
    for (const k of Object.keys(p)) {
      // Nothing jumps, and nobody leaves the picture (the swinging bat may, for a moment).
      if (before) ok(dist(p[k], before[k]) < 9, `${name} at ${t}: ${k} jumps ${dist(p[k], before[k])}`)
      if (k !== 'toe') ok(p[k].x > -6 && p[k].x < 106 && p[k].y > 1 && p[k].y < 112, `${name} at ${t}: ${k} is out of the picture at ${JSON.stringify(p[k])}`)
    }
    before = p
  }
  ok(ACTIONS[name].ms <= 1800, `${name}: too long to watch on every hover`)
}

// Bowlers let go in the still pose, with a straight arm on the way over, and the ball leaves from the hand.
for (const name of ['pace', 'spin'] as const) {
  const { key } = ACTIONS[name]
  for (let t = key - 0.06; t <= key; t += 0.01) {
    const { root, mid, end } = jointsOf(poseAt(name, t)).right.arm
    ok(bendAt(root, mid, end) >= 160, `${name} at ${t}: throws it, elbow at ${bendAt(root, mid, end)}`)
  }
  const still = jointsOf(POSES[name]).ball!
  ok(dist(actionBall(name, key)!.at, still) < 0.5, `${name}: lets go from the still pose`)
  ok(dist(actionBall(name, key - 0.001)!.at, actionBall(name, key + 0.001)!.at) < 3, `${name}: the ball leaves the hand it was in`)
}

// The ball meets the blade, and the gloves.
for (const name of ['bat', 'allround'] as const) {
  const { key } = ACTIONS[name]
  const { bat } = jointsOf(poseAt(name, key))
  const { at } = actionBall(name, key)!
  ok(near(dist(bat!.top, at) + dist(at, bat!.toe), BAT_LENGTH, 0.4) && dist(bat!.top, at) > BAT_LENGTH / 2, `${name}: misses it`)
}
{
  const j = jointsOf(poseAt('keeper', ACTIONS.keeper.key))
  ok(dist(actionBall('keeper', ACTIONS.keeper.key)!.at, j.right.arm.end) < 7, 'keeper: drops it')
}

// The front foot stays where it lands until the action is over.
for (const [name, from, to] of [['pace', 0.42, 0.7], ['spin', 0.42, 0.7], ['bat', 0.4, 0.7], ['allround', 0.44, 1]] as const) {
  const landed = jointsOf(poseAt(name, from)).left.leg.end
  for (const t of times.filter((x) => x >= from && x <= to)) {
    ok(dist(jointsOf(poseAt(name, t)).left.leg.end, landed) < 1.5, `${name} at ${t}: the front foot slides`)
  }
}

console.log('figureMotion ok')
