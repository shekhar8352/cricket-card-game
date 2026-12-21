import { useEffect, useMemo, useRef, useState } from 'react'
import type { BallEvent, OverRef } from '../../types/engine'
import { liveUrl } from '../../api/client'
import { useUI } from '../../store/ui'
import { playbackDelay, revealFor, startIndex, type RevealView } from '../../lib/calls'

export interface PlaybackOptions {
  /** Matches on calls: hold before each over's first ball to reveal both calls. */
  reveals?: boolean
  /** Overs where the bot read the player's call, for the reveal's mark. */
  botReads?: OverRef[] | null
  /** Called with the type of every live event (call, reveal, balls, break, super_over, complete). */
  onEvent?: (type: string) => void
  /** The match has been fetched since the page opened; playback waits for it to pick its start. */
  ready?: boolean
  /** Your own call is open and timed (see ownCallTimed): start at it, its timer is running. */
  ownCallOpen?: boolean
}

const ballKey = (b?: BallEvent) => (b ? `${b.innings}-${b.seq}` : '')

export function useMatchPlayback(matchId: string, log: BallEvent[] | undefined, complete: boolean, opts: PlaybackOptions = {}) {
  const speed = useUI((s) => s.speed)
  const [idx, setIdx] = useState(0)
  const [wsLog, setWsLog] = useState<BallEvent[] | null>(null)
  // The ball whose over is being revealed; it plays once the reveal has held.
  const [revealKey, setRevealKey] = useState('')
  const onEvent = useRef(opts.onEvent)
  useEffect(() => {
    onEvent.current = opts.onEvent
  })

  useEffect(() => {
    if (complete || !matchId) return
    const ws = new WebSocket(liveUrl(matchId))
    ws.onmessage = (ev) => {
      try {
        const msg = JSON.parse(ev.data)
        if (msg.ballLog) setWsLog(msg.ballLog)
        if (typeof msg.type === 'string') onEvent.current?.(msg.type)
      } catch { /* ignore */ }
    }
    return () => ws.close()
  }, [matchId, complete])

  // Matches pause at the innings break and Super Over, so the log grows: use whichever copy is longer.
  const balls = useMemo(() => ((wsLog?.length ?? 0) >= (log?.length ?? 0) ? wsLog ?? [] : log ?? []), [wsLog, log])
  // Pick the starting ball once, from fresh match data.
  const [started, setStarted] = useState(false)
  if (!started) {
    const start = startIndex({ ready: opts.ready ?? true, balls, calls: !!opts.reveals, complete, ownCallOpen: !!opts.ownCallOpen })
    if (start != null) {
      setStarted(true)
      setIdx(start)
    }
  }
  const last = idx > 0 ? balls[idx - 1] : undefined
  const next = balls[idx]
  // Linger on the moments that matter so players can take them in, then reveal the next over's calls.
  const { linger, reveal: revealMs } = playbackDelay(last, next, speed, !!opts.reveals)
  const nextKey = ballKey(next)
  const revealing = revealMs > 0 && revealKey === nextKey

  useEffect(() => {
    if (!started || idx >= balls.length) return
    if (revealMs > 0 && !revealing) {
      const t = setTimeout(() => setRevealKey(nextKey), linger)
      return () => clearTimeout(t)
    }
    const t = setTimeout(() => setIdx((i) => i + 1), revealing ? revealMs : linger)
    return () => clearTimeout(t)
  }, [started, idx, balls.length, linger, revealMs, revealing, nextKey])

  const shown = useMemo(() => balls.slice(0, idx), [balls, idx])
  const current = shown[shown.length - 1]
  return {
    shown,
    current,
    next,
    total: balls.length,
    inningsBreak: !!(last && next && last.innings !== next.innings),
    done: idx >= balls.length && balls.length > 0,
    /** Every known ball has played (true before the first ball too). */
    caughtUp: started && idx >= balls.length,
    /** Both calls for the over about to start, while playback holds before its first ball. */
    reveal: (revealing && next ? revealFor(next, opts.botReads) : null) as RevealView | null,
    // Skip jumps to the balls known now, past any reveal; balls that arrive later play normally.
    skipToEnd: () => setIdx(balls.length),
  }
}
