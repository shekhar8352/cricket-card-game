import { useEffect, useMemo, useRef, useState } from 'react'
import type { BallEvent, OverRef } from '../../types/engine'
import { liveUrl } from '../../api/client'
import { useUI } from '../../store/ui'
import { heldMoment, playbackDelay, playbackQueue, revealFor, startIndex, type RevealView } from '../../lib/calls'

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
  /** The ball under review, as the umpire gave it. It plays last, and joins the log once the review is decided. */
  appeal?: BallEvent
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
  const queue = useMemo(() => playbackQueue(balls, opts.appeal), [balls, opts.appeal])
  const appealOpen = queue.length > balls.length
  // The appeal or review result that has had its time (see heldMoment).
  const [passed, setPassed] = useState('')
  // Pick the starting ball once, from fresh match data.
  const [started, setStarted] = useState(false)
  if (!started) {
    const start = startIndex({ ready: opts.ready ?? true, balls: queue, calls: !!opts.reveals, complete, ownCallOpen: !!opts.ownCallOpen })
    if (start != null) {
      setStarted(true)
      setIdx(start)
      setPassed(heldMoment(queue, start, appealOpen)?.key ?? '')
    }
  }
  const last = idx > 0 ? queue[idx - 1] : undefined
  const next = queue[idx]
  const moment = started ? heldMoment(queue, idx, appealOpen) : null
  const held = moment && moment.key !== passed ? moment : null
  const heldKey = held?.key ?? ''
  const heldMs = (held?.ms ?? 0) / speed
  useEffect(() => {
    if (!heldKey) return
    const t = setTimeout(() => setPassed(heldKey), heldMs)
    return () => clearTimeout(t)
  }, [heldKey, heldMs])
  // Linger on the moments that matter so players can take them in, then reveal the next over's calls.
  const { linger, reveal: revealMs } = playbackDelay(last, next, speed, !!opts.reveals, appealOpen)
  const nextKey = ballKey(next)
  const revealing = revealMs > 0 && revealKey === nextKey
  const shown = useMemo(() => balls.slice(0, idx), [balls, idx])
  // When the last ball came up. Time spent on a call counts towards its linger,
  // so the next over starts as soon as both calls are in.
  const shownAt = useRef(0)
  useEffect(() => {
    shownAt.current = performance.now()
  }, [idx, shown.length]) // a reviewed ball comes up again, with its result, without idx moving

  useEffect(() => {
    if (!started || idx >= queue.length) return
    const left = Math.max(0, linger - (performance.now() - shownAt.current))
    if (revealMs > 0 && !revealing) {
      const t = setTimeout(() => setRevealKey(nextKey), left)
      return () => clearTimeout(t)
    }
    const t = setTimeout(() => setIdx((i) => i + 1), revealing ? revealMs : left)
    return () => clearTimeout(t)
  }, [started, idx, queue.length, linger, revealMs, revealing, nextKey])

  const current = shown[shown.length - 1]
  return {
    /** Every known ball, shown or not. */
    balls,
    shown,
    current,
    next,
    total: balls.length,
    inningsBreak: !!(last && next && last.innings !== next.innings),
    done: idx >= queue.length && balls.length > 0 && !held,
    /**
     * Every known ball has played (true before the first ball too), the appeal
     * and a review's result included. Not while the log is ahead of the match
     * data: a review that is still open there has already been decided.
     */
    caughtUp: started && idx >= queue.length && !held && !(opts.appeal && !appealOpen),
    /** The ball under review, from the shout until its result: never part of shown. */
    underReview: appealOpen && idx >= queue.length ? opts.appeal : undefined,
    /** The shout and the umpire's decision are showing. */
    appealing: held?.kind === 'appeal',
    /** The ball whose review has just been decided, while its result shows. */
    decided: held?.kind === 'result' ? last : undefined,
    /** Both calls for the over about to start, while playback holds before its first ball. */
    reveal: (revealing && next ? revealFor(next, opts.botReads) : null) as RevealView | null,
    // Skip jumps to the balls known now, past any reveal or appeal; balls that arrive later play normally.
    skipToEnd: () => {
      setIdx(queue.length)
      setPassed(heldMoment(queue, queue.length, appealOpen)?.key ?? '')
    },
  }
}
