import type { BallEvent } from '../../types/engine'
import { replayMoment, verdictMoment } from '../../lib/moments'
import { MomentCard } from './MomentCard'
import { ReplayCue } from './ReplayCue'

/**
 * What a review came to, over the field: the replay while replaying (the page keeps the pitch as it was
 * under review meanwhile), then the verdict. Still, one card says both for the whole time.
 * Read out by the page's live region.
 */
export function ReviewResult({ ball, result, replaying, at, still }: {
  ball: BallEvent
  result: { title: string; detail: string; good: boolean }
  replaying: boolean
  at: 'high' | 'low'
  still: boolean
}) {
  const replay = replayMoment(ball)
  const verdict = verdictMoment(ball, result)
  const drawing = ball.review && <ReplayCue cue={ball.review.cue} className="mb-2 w-44 max-w-full" />
  if (replay && still) {
    return <MomentCard moment={{ ...verdict, line: replay.line, who: verdict.line }} at={at} still>{drawing}</MomentCard>
  }
  if (replay && replaying) return <MomentCard key={replay.key} moment={replay} at={at} still={still}>{drawing}</MomentCard>
  return <MomentCard key={verdict.key} moment={verdict} at={at} still={still} />
}
