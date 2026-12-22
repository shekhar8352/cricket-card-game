import { useEffect, useLayoutEffect, useRef } from 'react'
import { Vector3 } from 'three'
import { FIELD_ZONES, ballScene } from '../../../lib/ballScene'
import { DEEP, ballTarget, fieldSpots, mirrorX, type Point } from '../../../lib/fieldShape'
import { cn } from '../../../lib/cn'
import { toWorld } from '../../../lib/pitch3d'
import { LABEL, caption } from '../../../lib/caption'
import { Stage, cameraOf, type Shot } from './stage'

const high = cameraOf('field')
/** Where a spot on the ground is in the high picture, on the drawn field's 200x200 box. */
function onPicture(p: Point) {
  const at = toWorld(p)
  const v = new Vector3(at.x, at.y, at.z).project(high)
  return { x: 100 + v.x * 100, y: 100 - v.y * 100 }
}

/** The match in three dimensions: the same ball, field and moments as the drawn views. */
export function Scene3D({ says, shown, onReady, onSlow, onFail, ...shot }: Shot & {
  /** What it shows, when it isn't a ball. */
  says?: string
  /** Not until it is ready and takes over from the drawn view. */
  shown: boolean
  onReady: () => void
  /** This device can't keep up. */
  onSlow: () => void
  /** There is no 3D here, or it was taken away. */
  onFail: () => void
}) {
  const host = useRef<HTMLDivElement>(null)
  const stage = useRef<Stage | null>(null)
  const latest = useRef({ shot, onReady, onSlow, onFail })

  // Every render: the stage keeps its own time and only looks at what changed.
  useLayoutEffect(() => {
    latest.current = { shot, onReady, onSlow, onFail }
    stage.current?.show(shot)
  })

  useEffect(() => {
    const el = host.current!
    let s: Stage
    try {
      s = new Stage(() => latest.current.onSlow(), () => latest.current.onFail())
    } catch {
      latest.current.onFail()
      return
    }
    s.canvas.className = 'absolute inset-0 size-full'
    el.prepend(s.canvas)
    stage.current = s
    s.resize(el.clientWidth)
    s.show(latest.current.shot)
    s.prepare().then(() => { if (stage.current === s) latest.current.onReady() }, () => { if (stage.current === s) latest.current.onFail() })
    const watch = new ResizeObserver(() => s.resize(el.clientWidth))
    watch.observe(el)
    return () => {
      watch.disconnect()
      stage.current = null
      s.dispose()
    }
  }, [])

  const { ball, phase, view, left, plan, powerplay } = shot
  const scene = ball && ballScene(ball)
  const saved = phase === 'settled' && ball?.fieldingSave && scene?.to && !(ball.chance && !ball.chance.converted)
    ? onPicture(ballTarget(scene, fieldSpots(plan, powerplay, left), left, ball.runs))
    : null
  return (
    <div ref={host} className={cn('absolute inset-0 overflow-hidden rounded-2xl bg-[#0a1622]', !shown && 'invisible')} role="img" aria-label={says ?? caption(ball, phase)}>
      {view === 'field' && (
        <svg viewBox="0 0 200 200" className="absolute inset-0 size-full" aria-hidden>
          {FIELD_ZONES.map((z) => {
            const at = onPicture({ x: mirrorX(DEEP[z].x, left), y: DEEP[z].y })
            return <text key={z} x={at.x} y={at.y + 7.5} textAnchor="middle" fontSize="6" fill="#fff" fillOpacity="0.85" stroke="#0d3b24" strokeWidth="1.4" strokeOpacity="0.6" paintOrder="stroke">{LABEL[z]}</text>
          })}
          {powerplay && <text x="100" y="196" textAnchor="middle" fontSize="7" fontWeight="700" fill="#ffd166" stroke="#0d3b24" strokeWidth="2" paintOrder="stroke">POWERPLAY: 2 FIELDERS OUT</text>}
          {saved && <text x={Math.max(26, Math.min(174, saved.x))} y={Math.max(12, saved.y - 14)} textAnchor="middle" fontSize="9" fontWeight="700" fill="#fff" stroke="#0d3b24" strokeWidth="2" paintOrder="stroke">SAVED</text>}
        </svg>
      )}
    </div>
  )
}
