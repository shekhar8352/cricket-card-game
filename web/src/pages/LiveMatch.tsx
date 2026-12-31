import { useNavigate, useParams } from 'react-router-dom'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useReducedMotion } from 'framer-motion'
import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { FastForward, Flame, Gauge, Link2, ShieldAlert, SkipForward, Sparkles, Target, TrendingDown, TrendingUp } from 'lucide-react'
import { BreakPanel, ConditionsCard, SuperOverPanel } from '../components/match/PausePanels'
import { bestCaptain, captainTendency } from '../lib/captaincy'
import { api } from '../api/client'
import { MatchMissing } from '../components/match/MatchMissing'
import { isMissing, useMatch } from '../components/match/useMatch'
import { useMatchPlayback } from '../components/match/useMatchPlayback'
import { BallView } from '../components/match/BallView'
import { PlayerAvatar } from '../components/card/PlayerAvatar'
import { PlanBadge } from '../components/match/MatchPlan'
import { CallPanel } from '../components/match/CallPanel'
import { FLY_MS, RevealCard } from '../components/match/RevealCard'
import { Scoreboard } from '../components/match/Scoreboard'
import { usePitchRoom } from '../components/match/usePitchRoom'
import { AppealMoment } from '../components/match/AppealMoment'
import { MomentCard } from '../components/match/MomentCard'
import { RESULT_CARD_MS, ballMoment, inningsMoment, lastBallHold, momentShows, replayMoment, resultMoment, tieMoment, type Moment } from '../lib/moments'
import { ReviewResult } from '../components/match/ReviewResult'
import { reviewResult } from '../lib/reviews'
import { canStillPlay, cardName, chargeHolder, counteredLine, momentumAt, momentumWords, overWinner } from '../lib/tactics'
import { INNINGS_CHANGE_MS, REVIEW_REPLAY_MS, callBadges, callCue, cardsOnPitch, opponentTendency, previewFor, type SentCall, ownCallTimed, panelMode, plainChance, revealSummary, shownPercent, usesCalls, winChanceAt } from '../lib/calls'
import { APPROACH, FIELD } from '../lib/strategy'
import { ballScene } from '../lib/ballScene'
import { endsLow } from '../lib/fieldShape'
import { Panel } from '../components/ui/chrome'
import { useUI } from '../store/ui'
import type { Approach, BallEvent, FieldPlan, MatchDTO, PlayerCard as Card } from '../types/engine'
import { shortName } from '../lib/cardStats'
import { cn } from '../lib/cn'
import {
  BALLS_PER_OVER, OVERS, ballChip, batLine, battedFirstBats, bowlLine, chaseLine, cleanCommentary, computeLive, lastOverLine, oversText, pressureOn, rate, situation, strikeRate, toneForYou,
  type BatLine, type BowlLine, type InningsState, type Situation,
} from '../lib/matchState'

const toneStyles: Record<Situation['tone'], { cls: string; Icon: typeof Flame }> = {
  neutral: { cls: 'border-border', Icon: Gauge },
  good: { cls: 'border-boundary/60 bg-boundary/10', Icon: TrendingUp },
  bad: { cls: 'border-wicket/60 bg-wicket/10', Icon: TrendingDown },
  hot: { cls: 'border-cta/70 bg-cta/10', Icon: Flame },
}

export function LiveMatchPage() {
  const { id } = useParams()
  const nav = useNavigate()
  const match = useMatch(id!, 4000)
  const me = useQuery({ queryKey: ['me'], queryFn: api.me })
  const model = useQuery({ queryKey: ['engine-model'], queryFn: api.engineModel, staleTime: Infinity })
  const m = match.data
  const qc = useQueryClient()
  const flow2 = usesCalls(m)
  const log = (m?.ballLog?.length ?? 0) >= (m?.result?.balls?.length ?? 0) ? m?.ballLog ?? [] : m?.result?.balls ?? []
  const still = !!useReducedMotion()
  const { balls, shown, current, next, inningsBreak, done, caughtUp, reveal, inPlay, playSpeed, underReview, appealing, decided, skipToEnd } = useMatchPlayback(id!, log, m?.status === 'COMPLETE', {
    reveals: flow2,
    botReads: m?.botReads,
    // Live events say something changed; the open call is per viewer, so fetch it.
    onEvent: () => qc.invalidateQueries({ queryKey: ['match', id] }),
    ready: match.isFetchedAfterMount,
    ownCallOpen: !!m && ownCallTimed(m),
    appeal: m?.pending?.review?.ball,
    still,
  })
  const callDone = (next?: MatchDTO) => (next ? qc.setQueryData(['match', id], next) : qc.invalidateQueries({ queryKey: ['match', id] }))
  const { speed, setSpeed } = useUI()
  const [tab, setTab] = useState<'crease' | 'balls' | 'overs'>('crease')

  // An innings' last ball keeps its own card for its hold. Then the innings', tie's or result's card takes
  // over, the first two until the change-over runs out, as the next ball's linger counts it.
  const curKey = current ? `${current.innings}-${current.seq}` : ''
  const holdMs = lastBallHold(current, speed, still)
  const [heldKey, setHeldKey] = useState('')
  const [changedKey, setChangedKey] = useState('')
  useEffect(() => {
    if (!curKey) return
    const held = setTimeout(() => setHeldKey(curKey), holdMs)
    const changed = setTimeout(() => setChangedKey(curKey), INNINGS_CHANGE_MS / speed)
    return () => {
      clearTimeout(held)
      clearTimeout(changed)
    }
  }, [curKey, holdMs, speed])
  const lastHeld = !!curKey && heldKey === curKey
  // At the end, the result shows over the pitch, then the result page opens.
  const resultUp = done && m?.status === 'COMPLETE' && lastHeld
  useEffect(() => {
    if (!resultUp) return
    const t = setTimeout(() => nav(`/match/${id}/result`), RESULT_CARD_MS / speed)
    return () => clearTimeout(t)
  }, [resultUp, id, nav, speed])

  const cards = useMemo(() => {
    const map = new Map<string, Card>()
    for (const c of [...(m?.homeLineup?.cards ?? []), ...(m?.awayLineup?.cards ?? [])]) map.set(c.id, c)
    return map
  }, [m])
  const names = useMemo(() => [...cards.values()].map((c) => c.name), [cards])
  const name = (cid: string) => shortName(cards.get(cid)?.name ?? 'Player', names)
  const fullName = (cid: string) => cards.get(cid)?.name ?? 'Player'

  const par = m?.pitch?.par
  // Super Over balls are innings 2 and 3; the main match is innings 0 and 1.
  const mainShown = useMemo(() => shown.filter((b) => b.innings < 2), [shown])
  const soShown = useMemo(() => shown.filter((b) => b.innings >= 2).map((b) => ({ ...b, innings: b.innings - 2 })), [shown])
  const state = useMemo(() => computeLive(mainShown, par), [mainShown, par])
  const soState = useMemo(() => (soShown.length ? computeLive(soShown) : null), [soShown])
  const inSuperOver = (current?.innings ?? 0) >= 2

  // Who is batting in which innings.
  const yourSide = m?.youAreHome ? 'home' : 'away'
  const firstBatSide = (() => {
    const fromResult = m?.result?.innings?.[0]?.battingSide
    if (fromResult) return fromResult
    if (m?.toss) {
      const winnerBats = m.toss.decision === 'bat'
      return winnerBats ? m.toss.winnerSide : m.toss.winnerSide === 'home' ? 'away' : 'home'
    }
    return 'home'
  })()
  const secondBatSide = firstBatSide === 'home' ? 'away' : 'home'
  const team = (side: string) => (side === yourSide ? me.data?.user.username ?? 'You' : m?.opponent.name ?? 'Opponent')
  const youBatFirst = firstBatSide === yourSide
  const inn = state.second ? 1 : 0
  const battingSide = inn === 0 ? firstBatSide : secondBatSide
  const bowlingSide = inn === 0 ? secondBatSide : firstBatSide
  const sit = situation(state, mainShown, name, team(battingSide), team(bowlingSide))

  const youWinProb = battingSide === yourSide ? state.battingWinProb : 1 - state.battingWinProb
  // Matches on calls show the server's number after every ball; none before the first ball or in a Super Over.
  const serverWin = flow2 ? winChanceAt(m?.homeWin, shown.length, !!m?.youAreHome) : null
  const winPct = flow2
    ? serverWin == null ? null : shownPercent(serverWin, m?.status === 'COMPLETE' && done, model.data?.winChance?.shownMin, model.data?.winChance?.shownMax)
    : Math.round(youWinProb * 100)
  const showWin = !(flow2 && inSuperOver)
  // One ball earlier, for the bar's swing: the server's number again, held the same way.
  const serverBefore = flow2 && shown.length > 1 ? winChanceAt(m?.homeWin, shown.length - 1, !!m?.youAreHome) : null
  const winBefore = serverBefore == null ? null : shownPercent(serverBefore, false, model.data?.winChance?.shownMin, model.data?.winChance?.shownMax)
  const momentum = inSuperOver ? null : momentumAt(m?.momentum, balls, shown.length, !!m?.youAreHome)
  // An extra use shows only while that side can still play its captain's move.
  const extraUse = (() => {
    if (!m?.momentum || !caughtUp) return ''
    const mine = m.youAreHome ? m.homeLineup : m.awayLineup
    const captain = mine && (mine.cards.find((c) => c.id === mine.captainId) ?? bestCaptain(mine.cards))
    const yourMove = model.data?.masterstrokes.find((s) => s.code === captain?.captaincy?.masterstroke)?.side
    const inningsNow = m.status === 'COMPLETE' || m.status === 'SUPER_OVER' ? 2 : m.status === 'INNINGS_BREAK' ? 1 : m.pending?.innings ?? inn
    const you = canStillPlay(yourMove, youBatFirst, inningsNow)
    const them = canStillPlay(m.opponentCaptain?.masterstroke.side, !youBatFirst, inningsNow)
    return chargeHolder(m.momentum.charged, m.youAreHome ? { home: you, away: them } : { home: them, away: you }, m.youAreHome, m.opponent.name)
  })()
  const tactic = (code?: string) => cardName(model.data, code)
  const momentumMax = model.data?.momentum?.max ?? 3
  const result = decided && m ? reviewResult(decided, yourSide, m.opponent.name, fullName(decided.strikerId)) : null
  // A decided review shows its replay first. Meanwhile the pitch keeps the ball as it was under review
  // (lbw and caught behind draw the same either way), so nothing gives the verdict away before it shows.
  const decidedKey = decided ? `${decided.innings}-${decided.seq}` : ''
  const [replayedKey, setReplayedKey] = useState('')
  const replaying = !!decided && !still && !!replayMoment(decided) && replayedKey !== decidedKey
  useEffect(() => {
    if (!replaying) return
    const t = setTimeout(() => setReplayedKey(decidedKey), REVIEW_REPLAY_MS / speed)
    return () => clearTimeout(t)
  }, [replaying, decidedKey, speed])

  // The open call: who bats in its innings, what the opponent has called so far.
  const callInn = m?.pending?.innings ?? inn
  const youBatInCall = (callInn === 0 ? firstBatSide : secondBatSide) === yourSide
  const mode = m ? panelMode(m, caughtUp) : 'none'
  // What you have tapped in the open over call, for the pitch; it belongs to that call only.
  const [picked, setPicked] = useState<{ seq: number; approach?: Approach; field?: FieldPlan }>({ seq: -1 })
  // Your over call from the moment you lock it in until its over starts; back: it failed to send.
  const [sentState, setSent] = useState<SentCall | null>(null)
  const [sentBack, setSentBack] = useState(false)
  const onSent = useCallback((s: SentCall | null) => {
    if (s) {
      setSentBack(false)
      setSent(s)
      return
    }
    setSentBack(true)
    setTimeout(() => { setSent(null); setSentBack(false) }, FLY_MS)
  }, [])
  // Done with once a ball of its over has played, or the match has ended.
  const sent = sentState && !(done && m?.status === 'COMPLETE') && !shown.some((b) => b.innings === sentState.innings && b.over === sentState.over) ? sentState : null
  const onPitch = m ? cardsOnPitch({ sent, pending: m.pending, reveal, ballInPlay: !!inPlay || !!underReview }) : 'none'
  // While you wait, the pitch shows what you sent; your captain's call isn't known until the reveal.
  const yours = mode === 'waiting'
    ? sent && !sent.captain && sent.innings === m?.pending?.innings && sent.over === m?.pending?.over ? sent : {}
    : picked.seq === m?.pending?.seq ? picked : {}
  const preview = m ? previewFor(m.pending ?? undefined, mode, youBatInCall, yours, model.data?.powerplay?.overs ?? 2) : null
  const tendencyLine = (() => {
    if (mode !== 'over' || !m) return ''
    const opp = m.opponent.name
    const t = opponentTendency(shown, (i) => (i === 0 ? firstBatSide : secondBatSide) !== yourSide, youBatInCall ? 'bowl' : 'bat')
    if (t) {
      const label = youBatInCall ? FIELD[t.value as FieldPlan]?.label : APPROACH[t.value as Approach]?.label
      return `${opp} so far: ${label} in ${t.count} of ${t.overs} ${t.overs === 1 ? 'over' : 'overs'}`
    }
    return m.opponentCaptain ? `${opp}’s captain: ${captainTendency(m.opponentCaptain.captaincy)}` : ''
  })()

  // When play pauses for a call, bring the panel into view: on a phone the
  // player is usually watching the field further down.
  const pauseRef = useRef<HTMLDivElement>(null)
  const isPaused = !!(done && m?.pause && (m.status === 'INNINGS_BREAK' || m.status === 'SUPER_OVER'))
  useEffect(() => {
    if (isPaused) pauseRef.current?.scrollIntoView({ behavior: 'smooth', block: 'start' })
  }, [isPaused])
  const { page, board, pitch, onTray } = usePitchRoom({
    ready: !!m,
    // The break's own panel stands above the pitch, so there is nothing to share the screen with.
    shared: !isPaused,
    callKey: m?.pending?.yourTurn && mode !== 'none' ? `${m.pending.seq}-${mode}` : '',
    still,
  })

  if (isMissing(match)) return <MatchMissing />
  if (!m) return <p className="text-muted">Walking out to the middle…</p>

  const myLineup = m.youAreHome ? m.homeLineup : m.awayLineup
  const paused = done && m.pause && (m.status === 'INNINGS_BREAK' || m.status === 'SUPER_OVER')
  // Conditions are revealed at the break: from the pause while paused, from the result after.
  const condDef = m.pause?.conditions ?? model.data?.conditions.find((c) => c.code === m.result?.conditions && c.code !== 'clear')

  // The ball on the field: the one under review or in play isn't part of shown yet, and may open a new over.
  const onShow = underReview ?? inPlay ?? current
  // Who bats in it: a ball that opens the chase is on show before the scoreboard moves on.
  const batOnShow = battedFirstBats(onShow?.innings ?? 0) ? firstBatSide : secondBatSide
  const keeper = [m.homeLineup, m.awayLineup].find((l) => l?.cards.some((c) => c.id === onShow?.bowlerId))?.cards.find((c) => c.role === 'WK')
  const overBalls = onShow ? shown.filter((b) => b.innings === onShow.innings && b.over === onShow.over) : []
  const dotStreak = (() => {
    let n = 0
    for (let i = shown.length - 1; i >= 0 && shown[i].innings === current?.innings; i--) {
      const b = shown[i]
      if (!b.legal) break
      if (b.runs !== 0 || b.dismissal) break
      n++
    }
    return n
  })()
  const legalInOver = overBalls.filter((b) => b.legal).length
  const live = inSuperOver && soState ? soState : state
  // From the first ball of an innings' last over to its end: what it comes down to, at the foot of the pitch.
  const lastOver = !current || current.innings > 1 ? '' : current.innings === 0 ? lastOverLine(state.first) : lastOverLine(state.second, state.first.runs + 1)
  // The current ball's big moment, if it made one. It lasts the ball's own hold: momentShows decides.
  // The side that batted second bats first in a Super Over (innings 2).
  const youBatNow = !!current && (current.innings === 0 || current.innings === 3 ? firstBatSide : secondBatSide) === yourSide
  const moment = current ? ballMoment(current, { name: fullName, striker: batLine(live.now, current.strikerId), youBat: youBatNow }) : null
  // The end of an innings, said over the pitch in a replay (live, the break and Super Over panels say it), and the result.
  const complete = done && m.status === 'COMPLETE'
  const changeOver = !!current && !!next && next.innings !== current.innings && !inPlay && !reveal && !paused
  const inningsOver = !!paused || complete || changeOver
  const sideName = (you: boolean) => (you ? 'You' : m.opponent.name)
  const inningsEnd = (inn: number): Moment | null => {
    if (inn === 1) return tieMoment(state.first.runs)
    const made = inn === 0 ? state.first : soState && { ...soState.first, innings: 2 }
    const youBat = battedFirstBats(inn) === youBatFirst
    return made ? inningsMoment({ made, batted: sideName(youBat), chasing: sideName(!youBat), superOver: inn >= 2, name }) : null
  }
  const endMoment = !lastHeld || !current ? null
    : complete ? (m.result ? resultMoment(m.result, !!m.youAreHome, m.opponent.name) : null)
    : changeOver && changedKey !== curKey ? inningsEnd(current.innings)
    : null
  // The figures behind the ball on show: none yet when it opens an innings.
  const innOnShow = onShow && current && onShow.innings !== current.innings ? undefined : live.now
  const striker = onShow && batLine(innOnShow, onShow.strikerId)
  const nonStriker = onShow?.nonStrikerId ? batLine(innOnShow, onShow.nonStrikerId) : undefined
  const bowler = onShow && bowlLine(innOnShow, onShow.bowlerId)

  // Under 1024 px the scoreboard is two lines; the rest of its figures open the first tab.
  const facts: [string, string][] = [
    ['Run rate', live.crr.toFixed(2)],
    ...(live.second && live.rrr != null ? [['Required rate', live.rrr.toFixed(2)] as [string, string]] : []),
    ['Partnership', `${live.now.partnership.runs} (${live.now.partnership.balls})`],
    ...(flow2 && showWin && winPct != null ? [['Your chance', plainChance(winPct)] as [string, string]] : []),
    ...(momentum != null ? [['Momentum', momentumWords(momentum, momentumMax, m.opponent.name)] as [string, string]] : []),
    ...(momentum != null && extraUse ? [['Extra masterstroke use', extraUse] as [string, string]] : []),
    ...(m.pitch ? [['Pitch', `${m.pitch.name}, par ${m.pitch.par}`] as [string, string]] : []),
  ]
  const conditions = !paused && condDef && state.second ? <ConditionsCard c={condDef} /> : null

  const crease = (
    <>
      {!onShow && <p className="text-muted">Openers are padding up.</p>}
      {striker && <BatterRow line={striker} card={cards.get(striker.id)} onStrike matchup={onShow.matchup} />}
      {nonStriker && !nonStriker.out && <BatterRow line={nonStriker} card={cards.get(nonStriker.id)} />}
      {onShow?.chemistry != null && onShow.chemistry > 0 && nonStriker && !nonStriker.out && (
        <p className={cn('flex items-center gap-1.5 text-xs font-semibold pb-1', onShow.chemistry >= 2 ? 'text-success' : 'text-muted')}>
          <Link2 size={12} aria-hidden /> Chemistry {onShow.chemistry}/3: {onShow.chemistry >= 2 ? 'known partners, running hard' : 'compatriots, quick singles'}
        </p>
      )}
      {bowler && <BowlerRow line={bowler} card={cards.get(bowler.id)} />}
      {onShow?.rivalry && (
        <p className="flex items-center gap-1.5 text-xs font-semibold text-cta">
          <ShieldAlert size={12} aria-hidden /> {fullName(onShow.bowlerId)} has {fullName(onShow.strikerId)}’s number
        </p>
      )}
      {innOnShow?.lastWicket && (
        <p className="text-sm text-muted mt-3 pt-3 border-t border-border">
          <span className="font-semibold text-wicket">Last wicket:</span> {fullName(innOnShow.lastWicket.batterId)} {innOnShow.lastWicket.runs} ({innOnShow.lastWicket.balls}) · {innOnShow.lastWicket.text} · {innOnShow.lastWicket.score}
        </p>
      )}
    </>
  )
  const commentary = (
    <ol aria-live="polite" className="space-y-1">
      {shown.length === 0 && <li className="text-muted">Commentary starts with the first ball.</li>}
      {[...shown].reverse().slice(0, 24).map((b) => (
        <CommentaryRow key={`${b.innings}-${b.seq}`} b={b} won={{ you: 'You won the over', them: `${m.opponent.name} won the over`, '': '' }[overWinner(m.momentum, b, m.youAreHome)]} />
      ))}
    </ol>
  )

  return (
    <div ref={page} className="live-page space-y-2 md:space-y-4">
      <Scoreboard
        compactRef={board}
        m={m}
        state={state}
        soState={soState}
        // The innings the open call is for: a chase is on the board before its first ball.
        innings={mode !== 'none' ? callInn : current?.innings ?? 0}
        first={{ name: team(firstBatSide), you: youBatFirst }}
        second={{ name: team(secondBatSide), you: !youBatFirst }}
        you={team(yourSide)}
        started={shown.length > 0}
        powerplay={!!current?.powerplay}
        isBreak={inningsBreak}
        paused={!!paused}
        done={done}
        win={showWin ? winPct : undefined}
        winBefore={winBefore}
        swingKey={curKey}
        serverChance={flow2}
        momentum={m.momentum ? momentum : null}
        momentumMax={momentumMax}
        extraUse={extraUse}
      />

      {paused && (
        <div ref={pauseRef} className="scroll-mt-20 md:max-lg:scroll-mt-40">
          {m.pause?.kind === 'break' && <BreakPanel m={m} pause={m.pause} mine={myLineup} moment={inningsEnd(0)!} />}
          {m.pause?.kind === 'super_over' && <SuperOverPanel m={m} pause={m.pause} mine={myLineup} moment={tieMoment(state.first.runs)} />}
        </div>
      )}
      <div className="grid gap-3 sm:gap-4 lg:grid-cols-[1fr_360px]">
        <div className="space-y-3 lg:space-y-4 min-w-0">
          {/* The pitch first, right under the score, then what goes with it. Phones: straight on the page, no card round it. */}
          <section aria-label="The match" className="min-w-0 space-y-2 lg:rounded-2xl lg:border lg:border-border lg:bg-card lg:p-4">
            {/* Sized in CSS to the room the score and your call leave; pop-ups float over it. */}
            <div ref={pitch} className="pitch-room relative">
              <BallView
                ball={onShow}
                phase={underReview || replaying ? 'review' : inPlay ? 'live' : current ? 'settled' : 'idle'}
                upNext={reveal ? next : undefined}
                preview={reveal ? null : preview}
                cards={cards}
                keeper={keeper}
                speed={playSpeed}
                still={still}
                foot={lastOver}
              />
              {onPitch !== 'none' && (
                <RevealCard
                  key={reveal ? `${reveal.innings}-${reveal.over}` : sent ? `${sent.innings}-${sent.over}` : `${m.pending?.innings}-${m.pending?.over}`}
                  state={onPitch}
                  reveal={reveal}
                  sent={sent}
                  youBat={reveal ? (reveal.innings === 0 ? firstBatSide : secondBatSide) === yourSide : sent?.youBat ?? youBatInCall}
                  opponent={m.opponent.name}
                  opponentReady={!!m.pending?.opponentAnswered}
                  isBot={m.isBot}
                  name={fullName}
                  cardName={tactic}
                  countered={reveal ? counteredLine(model.data, reveal.cardCountered) : ''}
                  speed={playSpeed}
                  still={still}
                  back={sentBack}
                />
              )}
              {appealing && underReview && m.pending?.review && (
                <AppealMoment key={underReview.seq} kind={m.pending.review.kind} out={m.pending.review.onFieldOut} ball={`${underReview.innings}-${underReview.seq}`} speed={speed} still={still} />
              )}
              {result && decided && (
                <ReviewResult key={decidedKey} ball={decided} result={result} replaying={replaying} at={endsLow(ballScene(decided)) ? 'high' : 'low'} still={still} />
              )}
              {/* The next ball, a reveal, an appeal and an open call take the field: a ball's own shout gives way to them. */}
              {moment && !(inningsOver && lastHeld) && momentShows({ moment, current, inPlay: !!inPlay, underReview: !!underReview, reveal: !!reveal, mode }) && (
                <MomentCard key={moment.key} moment={moment} at={current && endsLow(ballScene(current)) ? 'high' : 'low'} still={still} />
              )}
              {endMoment && <MomentCard key={endMoment.key} moment={endMoment} at="low" still={still} />}
              {!inPlay && !underReview && !preview && onPitch === 'none' && current?.traitsTriggered && current.traitsTriggered.length > 0 && (
                <div className="absolute inset-x-0 top-1 flex flex-wrap gap-1.5 justify-center pointer-events-none" key={`traits-${current.innings}-${current.seq}`}>
                  {current.traitsTriggered.map((t) => (
                    <span key={t} className="fade-up inline-flex items-center gap-1 rounded-full bg-black/60 backdrop-blur border border-cta/50 px-2.5 py-0.5 text-xs font-semibold text-[#ffd166]">
                      <Sparkles size={12} aria-hidden /> {t}
                    </span>
                  ))}
                </div>
              )}
            </div>
            {/* Header: over and bowler on the left, playback on the right, one line. */}
            <div className="flex items-center justify-between gap-2">
              <h2 className="min-w-0 font-display text-lg sm:text-xl font-bold uppercase tracking-wide truncate">
                Over {onShow ? onShow.over + 1 : 1}
                <span className="text-muted font-sans text-sm normal-case tracking-normal ml-2">
                  {onShow ? `${name(onShow.bowlerId)} · ${oversText(innOnShow?.legalBalls ?? 0)} ov` : 'First ball next'}
                </span>
              </h2>
              <div className="flex shrink-0 gap-1" role="group" aria-label="Playback">
                <SpeedBtn on={speed === 1} onClick={() => setSpeed(1)} label="1×" />
                <SpeedBtn on={speed === 2} onClick={() => setSpeed(2)} label="2×" icon={<FastForward size={14} aria-hidden />} />
                <button type="button" onClick={skipToEnd} aria-label={flow2 && m.status !== 'COMPLETE' ? 'Skip to the next call' : 'Skip to the end'} className="inline-flex items-center gap-1.5 rounded-lg border border-border px-2.5 sm:px-3 min-h-11 text-sm font-semibold cursor-pointer hover:bg-black/5 dark:hover:bg-white/10 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent">
                  <SkipForward size={14} aria-hidden /> <span className="hidden sm:inline">Skip</span>
                </button>
              </div>
            </div>
            <div className="flex flex-nowrap gap-1.5 h-9 sm:h-10 overflow-hidden" aria-label="This over">
              {overBalls.map((b, i) => {
                const c = ballChip(b)
                return <span key={`${b.seq}-${i}`} className={cn('ball-chip shrink-0', c.cls)} aria-label={c.label}>{c.t}</span>
              })}
              {Array.from({ length: Math.max(0, BALLS_PER_OVER - legalInOver) }).map((_, i) => (
                <span key={`e${i}`} className="ball-chip ball-empty shrink-0" aria-hidden>·</span>
              ))}
            </div>
            {/* Tactics: one fixed-height row that swipes sideways, so nothing below moves. */}
            <div className="chip-scroll flex flex-nowrap items-center gap-2 h-7 overflow-x-auto text-sm" aria-label="This over's calls">
              {onShow && (
                <>
                  {callBadges(onShow, batOnShow === yourSide, m.opponent.name, tactic).map((b) => (
                    <PlanBadge key={b.key} badge={b} title={b.key === 'halved' ? counteredLine(model.data, onShow.cardCountered) : undefined} />
                  ))}
                  {onShow.freeHit && <span className="shrink-0 rounded-md bg-six px-2 py-0.5 text-xs font-semibold text-white dark:text-[#1a0b33]">Free hit</span>}
                  <PressureMeter dots={dotStreak} />
                </>
              )}
            </div>
          </section>

          {soState && (
            <section className="rounded-2xl border-2 border-six/60 bg-six/10 px-4 py-3" aria-label="Super Over">
              <p className="text-xs font-bold uppercase tracking-[0.18em] text-six">Super Over</p>
              <div className="flex flex-wrap gap-6 mt-1 font-display font-bold tabular">
                <span className="text-2xl">{team(secondBatSide)} {soState.first.runs}/{soState.first.wickets} <span className="text-base text-muted">({oversText(soState.first.legalBalls)})</span></span>
                {soState.second && <span className="text-2xl">{team(firstBatSide)} {soState.second.runs}/{soState.second.wickets} <span className="text-base text-muted">({oversText(soState.second.legalBalls)})</span></span>}
                {soState.second && <span className="text-lg text-amber-700 dark:text-cta self-center">{chaseLine(soState.first.runs + 1, soState.second, true)}</span>}
              </div>
            </section>
          )}

          <SituationBanner sit={inningsBreak ? {
            tone: 'hot',
            headline: `Innings break: ${team(secondBatSide)} need ${state.first.runs + 1} to win`,
            detail: `${team(firstBatSide)} made ${state.first.runs}/${state.first.wickets}. That’s ${rate(state.first.runs + 1, OVERS * BALLS_PER_OVER).toFixed(2)} an over required.`,
          } : { ...sit, tone: toneForYou(sit.tone, battingSide === yourSide) }} />

          {conditions && <div className="hidden lg:block">{conditions}</div>}
          <div className="hidden lg:block"><OverStrip st={state.now} name={name} /></div>
        </div>

        {/* Your call comes first here: docked at the bottom of the screen on phones and tablets, beside the pitch from 1024 px. */}
        <div className="flex min-w-0 flex-col gap-4">
          {mode !== 'none' && m.pending && (
            <CallPanel
              key={`${m.pending.seq}-${mode}`}
              m={m}
              mode={mode}
              cards={cards}
              model={model.data}
              youBat={youBatInCall}
              opponent={m.opponent.name}
              outBatterId={current?.dismissal ? current.strikerId : undefined}
              tendency={tendencyLine}
              onDone={callDone}
              onHeight={onTray}
          onPick={(p) => setPicked({ seq: m.pending!.seq, ...p })}
          onSent={onSent}
            />
          )}
          <Panel className="hidden lg:block">
            <h2 className="font-display text-lg font-bold uppercase tracking-wide mb-2">At the crease</h2>
            {crease}
          </Panel>
          <Panel className="hidden lg:block max-h-[26rem] overflow-y-auto">
            <h2 className="font-display text-lg font-bold uppercase tracking-wide mb-2">Ball by ball</h2>
            {commentary}
          </Panel>

          {/* Phones: the rest sits in tabs under the field instead of a long page. */}
          <Panel className="lg:hidden !p-3">
            <div role="tablist" aria-label="Match details" className="grid grid-cols-3 gap-1 rounded-xl bg-black/5 dark:bg-white/5 p-1 mb-3">
              {([['crease', 'At the crease'], ['balls', 'Commentary'], ['overs', 'Overs']] as const).map(([k, label]) => (
                <button
                  key={k}
                  type="button"
                  role="tab"
                  aria-selected={tab === k}
                  onClick={() => setTab(k)}
                  className={cn('min-h-11 rounded-lg text-sm font-semibold cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent', tab === k ? 'bg-[var(--card-bg)] shadow text-fg' : 'text-muted')}
                >
                  {label}
                </button>
              ))}
            </div>
            <div role="tabpanel">
              {tab === 'crease' && (
                <>
                  <dl className="mb-2 grid grid-cols-2 gap-x-4 gap-y-1.5 border-b border-border pb-3 text-sm sm:grid-cols-3">
                    {facts.map(([k, v]) => <div key={k}><dt className="text-xs text-muted">{k}</dt><dd className="font-semibold tabular">{v}</dd></div>)}
                  </dl>
                  {conditions}
                  {crease}
                </>
              )}
              {tab === 'balls' && <div className="max-h-[22rem] overflow-y-auto">{commentary}</div>}
              {tab === 'overs' && <OverStrip st={state.now} name={name} bare />}
            </div>
          </Panel>
        </div>
      </div>

      {/* One live region, always mounted, so a call opening or a reveal is announced. */}
      <p className="sr-only" aria-live="polite">
        {reveal
          ? revealSummary(reveal, (reveal.innings === 0 ? firstBatSide : secondBatSide) === yourSide, m.opponent.name, m.isBot, tactic)
          : result
            ? `${result.title}. ${result.detail}`
            : m.pending && mode !== 'none'
              ? callCue(mode, m.pending, m.opponent.name, m.isBot, current?.dismissal ? fullName(current.strikerId) : undefined, underReview && fullName(underReview.strikerId))
              : ''}
      </p>
    </div>
  )
}

function SituationBanner({ sit }: { sit: Situation }) {
  const { cls, Icon } = toneStyles[sit.tone]
  return (
    // Fixed height: one line each for the headline and the detail, so the field
    // below never moves when the wording changes.
    <div className={cn('glass flex items-center gap-3 rounded-2xl border-2 px-3 sm:px-4 h-[60px] sm:h-[72px] transition-colors duration-300', cls)} role="status">
      <Icon className="shrink-0" size={22} aria-hidden />
      <div className="min-w-0">
        <p className="font-display text-lg sm:text-2xl font-bold leading-tight truncate">{sit.headline}</p>
        <p className="text-[13px] sm:text-base text-muted truncate">{sit.detail ?? '\u00a0'}</p>
      </div>
    </div>
  )
}

function SpeedBtn({ on, onClick, label, icon }: { on: boolean; onClick: () => void; label: string; icon?: ReactNode }) {
  return (
    <button
      type="button"
      aria-pressed={on}
      onClick={onClick}
      className={cn(
        'inline-flex items-center gap-1 rounded-lg px-3 min-h-11 text-sm font-bold cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent',
        on ? 'bg-accent text-accent-fg' : 'border border-border hover:bg-black/5 dark:hover:bg-white/10',
      )}
    >
      {icon}{label}
    </button>
  )
}

function BatterRow({ line, card, onStrike, matchup }: { line: BatLine; card?: Card; onStrike?: boolean; matchup?: string }) {
  return (
    <div className="flex items-center gap-3 py-2">
      <PlayerAvatar name={card?.name} rarity={card?.rarity} />
      <div className="min-w-0 flex-1">
        <p className="font-semibold truncate">
          {card?.name ?? 'Batter'}{onStrike && <span className="text-cta ml-1" aria-label="on strike">*</span>}
          {matchup && (
            <span className={cn('ml-2 rounded-md px-1.5 py-0.5 text-[11px] font-bold uppercase', matchup.startsWith('weak') ? 'bg-wicket/15 text-wicket' : 'bg-success/15 text-success')}>{matchup}</span>
          )}
        </p>
        <p className="text-sm text-muted tabular">
          {line.fours}×4 · {line.sixes}×6 · SR {strikeRate(line.runs, line.balls).toFixed(0)}
        </p>
      </div>
      <p className="font-display text-2xl font-bold tabular">
        {line.runs}<span className="text-base text-muted ml-1">({line.balls})</span>
      </p>
    </div>
  )
}

function BowlerRow({ line, card }: { line: BowlLine; card?: Card }) {
  return (
    <div className="flex items-center gap-3 py-2 mt-1 border-t border-border">
      <PlayerAvatar name={card?.name} rarity={card?.rarity} />
      <div className="min-w-0 flex-1">
        <p className="font-semibold truncate">{card?.name ?? 'Bowler'} <span className="text-sm text-muted font-normal">bowling</span></p>
        <p className="text-sm text-muted tabular">Econ {rate(line.runs, line.balls).toFixed(2)} · {line.dots} dots</p>
      </div>
      <p className="font-display text-2xl font-bold tabular">
        {line.wickets}-{line.runs}<span className="text-base text-muted ml-1">({oversText(line.balls)})</span>
      </p>
    </div>
  )
}

function OverStrip({ st, name, bare }: { st: InningsState; name: (id: string) => string; bare?: boolean }) {
  const max = Math.max(12, ...st.overs.filter(Boolean).map((o) => o.runs))
  const Wrap = bare ? 'div' : Panel
  return (
    <Wrap>
      <div className="flex items-center justify-between mb-3">
        <h2 className="font-display text-lg font-bold uppercase tracking-wide flex items-center gap-2">
          <Target size={18} aria-hidden /> Over by over
        </h2>
        <span className="text-sm text-muted">Extras {st.extras}</span>
      </div>
      <ol className="grid grid-cols-5 gap-2 items-end h-36">
        {Array.from({ length: OVERS }).map((_, i) => {
          const o = st.overs[i]
          return (
            <li key={i} className="flex flex-col items-center justify-end h-full gap-1">
              {o && <span className="font-display text-lg font-bold tabular">{o.runs}</span>}
              <div
                className={cn('w-full rounded-t-lg transition-[height] duration-500', o ? (o.runs >= 12 ? 'bg-gradient-to-t from-cta-2 to-cta' : 'bg-gradient-to-t from-accent-bright/70 to-accent-bright') : 'bg-border/50')}
                style={{ height: o ? `${Math.max(8, (o.runs / max) * 72)}%` : '6%' }}
              />
              <div className="flex gap-0.5 h-2" aria-label={o ? `${o.wickets} wickets` : undefined}>
                {o && Array.from({ length: o.wickets }).map((_, w) => <span key={w} className="w-2 h-2 rounded-full bg-wicket" />)}
              </div>
              <span className="text-xs text-muted text-center leading-tight">
                Ov {i + 1}
                <span className="block min-h-[2.5em] font-display font-semibold tracking-tight [overflow-wrap:anywhere]">{o && name(o.bowlerId)}</span>
              </span>
            </li>
          )
        })}
      </ol>
    </Wrap>
  )
}

function CommentaryRow({ b, won }: { b: BallEvent; won: string }) {
  const c = ballChip(b)
  const big = b.outcome === 'four' || b.outcome === 'six' || b.outcome === 'wicket'
  const endOfOver = b.legal && b.ball === BALLS_PER_OVER - 1
  return (
    <li className="fade-up">
      {endOfOver && (
        <div className="my-2 rounded-lg bg-black/5 dark:bg-white/5 px-3 py-1.5 text-xs font-semibold uppercase tracking-wider text-muted">
          End of over {b.over + 1} · {b.score}/{b.wickets}{won && ` · ${won}`}
        </div>
      )}
      <div className={cn('flex gap-3 rounded-lg px-2 py-2', big && 'bg-black/5 dark:bg-white/5')}>
        <div className="flex flex-col items-center gap-1 shrink-0 w-10">
          <span className="text-xs text-muted tabular">{b.over}.{b.ball + 1}</span>
          <span className={cn('ball-chip !min-w-8 !h-8 !text-sm', c.cls)} aria-label={c.label}>{c.t}</span>
        </div>
        <p className={cn('text-[15px] leading-snug pt-0.5', big && 'font-semibold')}>{cleanCommentary(b.commentary)}</p>
      </div>
    </li>
  )
}


function PressureMeter({ dots }: { dots: number }) {
  const max = 5
  const level = Math.min(dots, max)
  const on = pressureOn(dots)
  return (
    <span className="inline-flex items-center gap-1.5" role="meter" aria-label={`Pressure: ${dots} dot balls in a row`} aria-valuemin={0} aria-valuemax={max} aria-valuenow={level}>
      <span className={cn('text-xs font-bold uppercase tracking-wide', on ? 'text-wicket' : 'text-muted')}>Pressure</span>
      <span className="flex gap-0.5">
        {Array.from({ length: max }).map((_, i) => (
          <span key={i} className={cn('w-2.5 h-3 rounded-sm', i < level ? (on ? 'bg-wicket' : 'bg-muted/60') : 'bg-black/10 dark:bg-white/10')} />
        ))}
      </span>
    </span>
  )
}
