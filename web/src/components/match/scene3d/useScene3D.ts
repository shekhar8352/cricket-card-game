import { useEffect, useState } from 'react'

type Scene = typeof import('./Scene3D').Scene3D
/** Once 3D has failed or crawled on this device, the drawn view stays until the page is loaded again. */
let given = false

/**
 * The 3D match, fetched only when a match is open. It gets ready out of sight
 * while the drawn view shows; it takes over, or gives way when slow, only between balls.
 */
export function useScene3D(still: boolean, live: boolean) {
  const [scene, setScene] = useState<Scene | null>(null)
  const [ready, setReady] = useState(false)
  const [on, setOn] = useState(false)
  const [slow, setSlow] = useState(false)
  const [failed, setFailed] = useState(given)
  useEffect(() => {
    if (still || given) return
    let here = true
    // The players' bodies take a while to make, so they are made in pieces first, between the page's own work.
    Promise.all([import('./Scene3D'), import('../../../lib/bodyShape').then((b) => b.prepareBodies())]).then(([m]) => { if (here) setScene(() => m.Scene3D) }, () => { if (here) setFailed(true) })
    return () => { here = false }
  }, [still])
  if (!live && ready && !on) setOn(true)
  if (!live && slow && !failed) setFailed(true)
  return {
    Scene3D: failed || still ? null : scene,
    /** The 3D view is the one to look at. */
    on: on && !failed && !still,
    onReady: () => setReady(true),
    onSlow: () => { given = true; setSlow(true) },
    onFail: () => { given = true; setFailed(true) },
  }
}
