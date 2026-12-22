import { BAT_LENGTH, BONES, POSES, jointsOf, poseFor, type Point, type PoseName } from './figurePose'

function ok(cond: boolean, what: string) {
  if (!cond) throw new Error(what)
}
const near = (a: number, b: number, within: number) => Math.abs(a - b) <= within
const dist = (a: Point, b: Point) => Math.hypot(a.x - b.x, a.y - b.y)
/** The angle at a joint, 180 when the limb is straight. */
const bendAt = (a: Point, joint: Point, b: Point) =>
  (Math.acos(((a.x - joint.x) * (b.x - joint.x) + (a.y - joint.y) * (b.y - joint.y)) / (dist(a, joint) * dist(b, joint))) * 180) / Math.PI

const names = Object.keys(POSES) as PoseName[]

// Bones never stretch, whatever the pose.
for (const name of names) {
  const j = jointsOf(POSES[name])
  ok(near(dist(j.hip, j.neck), BONES.torso, 0.01), `${name}: torso length`)
  for (const side of ['right', 'left'] as const) {
    const arm = j[side].arm
    const leg = j[side].leg
    ok(near(dist(arm.root, arm.mid), BONES.upperArm, 0.01), `${name}: ${side} upper arm length`)
    ok(near(dist(arm.mid, arm.end), BONES.foreArm, 0.01), `${name}: ${side} forearm length`)
    ok(near(dist(leg.root, leg.mid), BONES.thigh, 0.01), `${name}: ${side} thigh length`)
    ok(near(dist(leg.mid, leg.end), BONES.shin, 0.01), `${name}: ${side} shin length`)
  }
}

// Everything is inside the 100x120 drawing, the bat's toe and the ball included.
for (const name of names) {
  const j = jointsOf(POSES[name])
  const points = [j.head, ...(['right', 'left'] as const).flatMap((s) => [j[s].arm.mid, j[s].arm.end, j[s].leg.mid, j[s].leg.end]), ...(j.bat ? [j.bat.top, j.bat.toe] : []), ...(j.ball ? [j.ball] : [])]
  for (const p of points) ok(p.x >= 2 && p.x <= 98 && p.y >= 2 && p.y <= 112, `${name}: ${JSON.stringify(p)} is outside the drawing`)
}

// A batter holds the bat with both hands on its handle, the top hand above the bottom one.
for (const name of ['bat', 'allround'] as const) {
  const j = jointsOf(POSES[name])
  if (!j.bat) throw new Error(`${name}: no bat`)
  ok(near(dist(j.bat.top, j.bat.toe), BAT_LENGTH, 0.01), `${name}: bat length`)
  const top = dist(j.bat.top, j.left.arm.end)
  const bottom = dist(j.bat.top, j.right.arm.end)
  ok(top < bottom && bottom < BAT_LENGTH / 3, `${name}: hands on the handle, at ${top} and ${bottom}`)
  for (const hand of [j.left.arm.end, j.right.arm.end]) {
    ok(near(dist(j.bat.top, hand) + dist(hand, j.bat.toe), BAT_LENGTH, 0.01), `${name}: a hand is off the bat`)
  }
}

// The bowling arm is straight as the ball leaves it, above the shoulder.
for (const name of ['pace', 'spin'] as const) {
  const j = jointsOf(POSES[name])
  const arm = j.right.arm
  ok(bendAt(arm.root, arm.mid, arm.end) >= 165, `${name}: bent bowling arm`)
  ok(arm.end.y < j.head.y - 8, `${name}: the ball is let go above the head`)
  ok(!!j.ball && dist(j.ball, arm.end) < 5, `${name}: the ball is in the hand`)
}

// Knees bend the way the player faces, never backwards.
for (const name of names) {
  const j = jointsOf(POSES[name])
  for (const side of ['right', 'left'] as const) {
    const { root, mid, end } = j[side].leg
    const along = root.x + ((end.x - root.x) * (mid.y - root.y)) / (end.y - root.y)
    ok(mid.x >= along - 0.01, `${name}: ${side} knee bends backwards`)
  }
}

// The keeper is down, gloves together in front.
{
  const j = jointsOf(POSES.keeper)
  ok(j.hip.y > jointsOf(POSES.bat).hip.y + 10, 'keeper crouches')
  ok(dist(j.right.arm.end, j.left.arm.end) < 8, 'gloves together')
}

// Each role has its own pose.
{
  const p = (role: 'BAT' | 'WK' | 'AR' | 'BOWL', bowlType: 'pace' | 'spin') => poseFor({ role, bowlType })
  ok([p('BAT', 'spin'), p('WK', 'pace'), p('AR', 'pace'), p('BOWL', 'pace'), p('BOWL', 'spin')].join() === 'bat,keeper,allround,pace,spin', 'pose for each role')
}

console.log('figurePose ok')
