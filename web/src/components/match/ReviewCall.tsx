import { Button } from '../ui/button'
import { waitingLine } from '../../lib/calls'
import { closeCallView, reviewOdds, reviewWorks } from '../../lib/reviews'
import type { CallPanelProps } from './CallPanel'
import { Actions, Header } from './callParts'
import { ReplayCue } from './ReplayCue'
import { useSend } from './useSend'

/** The replay's drawing beside what it suggests, and how often a review like this works. */
function Replay({ cue, replay, odds }: { cue: string; replay: string; odds: string }) {
  if (!replay) return null
  return (
    <div className="flex items-center gap-3">
      <ReplayCue cue={cue} />
      <div className="min-w-0 space-y-1">
        <p className="font-semibold leading-snug">{replay}</p>
        {odds && <p className="text-sm text-muted leading-snug">{odds}</p>}
      </div>
    </div>
  )
}

/** A close call. The side that may review it says yes or no; the other side sees the same call and waits. */
export function ReviewCall({ m, cards, model, opponent, onDone }: CallPanelProps) {
  const p = m.pending!
  const r = p.review
  const mine = p.yourTurn
  const { busy, err, send } = useSend(m, onDone)
  const view = r
    ? closeCallView(r, cards.get(r.ball.strikerId)?.name ?? 'The batter', cards.get(r.ball.bowlerId)?.name ?? 'the bowler', mine)
    : { title: 'Review the call?', detail: '', replay: '' }
  return (
    <>
      <Header title={view.title} detail={view.detail} m={m} />
      <Replay cue={r?.cue ?? ''} replay={view.replay} odds={r ? reviewOdds(reviewWorks(model?.reviews, r.onFieldOut, r.cue)) : ''} />
      {mine ? (
        <>
          <div className="grid grid-cols-2 gap-2">
            <Button disabled={busy} onClick={() => send({ review: true })} className="normal-case tracking-normal">Review it</Button>
            <Button variant="outline" disabled={busy} onClick={() => send({ review: false })}>Accept the call</Button>
          </div>
          <Actions busy={busy} err={err} note="You have 1 review this innings. You keep it if the call is overturned." onCaptain={() => send({ captain: true })} />
        </>
      ) : (
        <p className="font-semibold flex items-center gap-2"><span className="live-dot" aria-hidden /> {waitingLine(p, opponent)}</p>
      )}
    </>
  )
}
