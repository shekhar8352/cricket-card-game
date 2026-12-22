/** How much of the 3D picture a device draws: 0 all of it, 1 softer, 2 no cast shadows. */
export type Quality = 0 | 1 | 2

/**
 * What to draw after these frame times, in milliseconds. Judged on the usual
 * frame, not one hiccup. A browser slows a page nobody is looking at to one
 * frame a second or so; that doesn't count. Phones saving power hold every page
 * to 30 a second, 33 ms, however light it is, so that is as good as full speed.
 */
export function nextQuality(frames: number[], now: Quality): Quality | 'drawn' {
  const seen = frames.filter((ms) => ms < 500)
  if (seen.length < 30) return now
  const usual = seen.sort((a, b) => a - b)[Math.floor(seen.length / 2)]
  if (now === 2) return usual > 50 ? 'drawn' : 2
  if (usual > 80) return 2
  return usual > 36 ? ((now + 1) as Quality) : now
}
