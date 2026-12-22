import { useEffect, useMemo, useRef, useState } from 'react'
import type { BallEvent, OverRef } from '../../types/engine'
import { liveUrl } from '../../api/client'
import { useUI } from '../../store/ui'
import { heldMoment, isInningsBreak, playbackDelay, playbackQueue, revealFor, startIndex, type RevealView } from '../../lib/calls'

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
  /** Reduced motion: balls come up settled, in the same total time. */
  still?: boolean
}

const ballKey = (b?: BallEvent) => (b ? `${b.innings}-${b.seq}` : '')

export function useMatchPlayback(matchId: string, log: BallEvent[] | undefined, complete: boolean, opts: PlaybackOptions = {}) {
  const speed = useUI((s) => s.speed)
  const [idx, setIdx] = useState(0)
  const [wsLog, setWsLog] = useState<BallEvent[] | null>(null)
  // The ball whose over is being revealed; it plays once the reveal has held.
  const [revealKey, setRevealKey] = useState('')
  // The ball being bowled, with the speed it set off at: changing speed counts from the next one.
  const [play, setPlay] = useState<{ key: string; speed: 1 | 2 }>({ key: '', speed: 1 })
  const still = !!opts.still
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
  // The last ball, appeal or review result that has had its time (see heldMoment).
  const [passed, setPassed] = useState('')
  // Pick the starting ball once, from fresh match data.
  const [started, setStarted] = useState(false)
  if (!started) {
    const start = startIndex({ ready: opts.ready ?? true, balls: queue, calls: !!opts.reveals, complete, ownCallOpen: !!opts.ownCallOpen })
    if (start != null) {
      setStarted(true)
      setIdx(start)
      setPassed(heldMoment(queue, start, appealOpen, still)?.key ?? '')
    }
  }
  const last = idx > 0 ? queue[idx - 1] : undefined
  const next = queue[idx]
  const moment = started ? heldMoment(queue, idx, appealOpen, still) : null
  const held = moment && moment.key !== passed ? moment : null
  const heldKey = held?.key ?? ''
  const heldMs = (held?.ms ?? 0) / speed
  useEffect(() => {
    if (!heldKey) return
    const t = setTimeout(() => setPassed(heldKey), heldMs)
    return () => clearTimeout(t)
  }, [heldKey, heldMs])
  const nextKey = ballKey(next)
  const playing = !!nextKey && play.key === nextKey
  const pace = playing ? play.speed : speed
  // The last ball lingers, then the next over's calls are revealed, then the next ball is bowled.
  const { linger, reveal: revealMs, stage } = playbackDelay(last, next, pace, !!opts.reveals, appealOpen, still)
  const revealing = !playing && revealMs > 0 && revealKey === nextKey
  const step = playing ? 'play' : revealing ? 'reveal' : 'linger'
  const wait = playing ? stage : revealing ? revealMs : linger
  const shown = useMemo(() => balls.slice(0, idx), [balls, idx])
  // When the last ball came up. Time spent on a call counts towards its linger,
  // so the next over starts as soon as both calls are in.
  const shownAt = useRef(0)
  useEffect(() => {
    shownAt.current = performance.now()
  }, [idx, shown.length]) // a reviewed ball comes up again, with its result, without idx moving

  // Balls that arrive meanwhile change neither the next ball nor its wait, so they restart nothing.
  useEffect(() => {
    if (!started || !nextKey) return
    const settle = () => setIdx((i) => i + 1)
    const bowl = () => (stage > 0 ? setPlay({ key: nextKey, speed: pace }) : settle())
    const then = step === 'play' ? settle : step === 'linger' && revealMs > 0 ? () => setRevealKey(nextKey) : bowl
    const left = step === 'linger' ? Math.max(0, wait - (performance.now() - shownAt.current)) : wait
    const t = setTimeout(then, left)
    return () => clearTimeout(t)
  }, [started, nextKey, step, wait, revealMs, stage, pace])

  const current = shown[shown.length - 1]
  return {
    /** Every known ball, shown or not. */
    balls,
    shown,
    current,
    next,
    /** The ball being bowled. It joins shown, and counts, once it has settled. */
    inPlay: playing ? next : undefined,
    /** The speed the ball on show plays at. */
    playSpeed: pace,
    total: balls.length,
    inningsBreak: isInningsBreak(last, next),
    done: idx >= queue.length && balls.length > 0 && !held,
    /**
     * Every known ball has played and had its time (true before the first ball
     * too), the appeal and a review's result included. Not while the log is
     * ahead of the match data: a review that is still open there has already
     * been decided.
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
      setPassed(heldMoment(queue, queue.length, appealOpen, still)?.key ?? '')
    },
  }
}
