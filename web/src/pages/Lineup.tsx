import { useEffect, useMemo, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Clock, Handshake, RotateCcw, Save, Sparkles, Trophy } from 'lucide-react'
import { STAGE_LABEL } from '../lib/labels'
import { api } from '../api/client'
import { PlayerCard } from '../components/card/PlayerCard'
import { Button } from '../components/ui/button'
import { PageHeader, Panel } from '../components/ui/chrome'
import { MatchMissing } from '../components/match/MatchMissing'
import { isMissing, useMatch } from '../components/match/useMatch'
import { Tip } from '../components/guide/Tip'
import { useTips } from '../components/guide/useTips'
import { ScoutingPanel } from '../components/match/MatchPlan'
import { PlanEditor, type PlanSection } from '../components/match/PlanEditor'
import { SwapNotice } from '../components/match/SwapNotice'
import { PlanSummary } from '../components/match/PlanSummary'
import { MobileTabs } from '../components/ui/MobileTabs'
import { cn } from '../lib/cn'
import { SeasonPanel } from '../components/season/SeasonPanel'
import { useSeasonGate } from '../components/season/useSeasonGate'
import { Stakes } from '../components/trophy/Stakes'
import { WaitingRoom } from '../components/match/WaitingRoom'
import { compareForm } from '../lib/ratings'
import { pickValue } from '../lib/strategy'
import { bestTeam, placeInSlots, planErrors, planFromDefault, samePlan, suggestedPlan, toRequest, withTeam, type MatchPlan } from '../lib/plan'

/** Past the lineup stage: the match is being played, paused for a call, or finished. */
const isUnderway = (status: string) => ['SIMULATING', 'AWAITING_CALL', 'INNINGS_BREAK', 'SUPER_OVER', 'COMPLETE'].includes(status)

function useCountdown(deadline?: string | null) {
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    if (!deadline) return
    const t = setInterval(() => setNow(Date.now()), 1000)
    return () => clearInterval(t)
  }, [deadline])
  if (!deadline) return null
  return Math.max(0, Math.round((new Date(deadline).getTime() - now) / 1000))
}

export function LineupPage() {
  const { id } = useParams()
  const nav = useNavigate()
  const qc = useQueryClient()
  const choosing = useSeasonGate()
  const me = useQuery({ queryKey: ['me'], queryFn: api.me })
  const match = useMatch(id!, 3000)
  const cardsQ = useQuery({ queryKey: ['cards'], queryFn: api.cards })
  const savedQ = useQuery({ queryKey: ['squad'], queryFn: api.squad })
  const [plan, setPlan] = useState<MatchPlan | null>(null)
  const [note, setNote] = useState('')
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState<'lock' | 'save' | null>(null)
  const [tab, setTab] = useState<'summary' | 'scout' | PlanSection>('summary')

  const all = useMemo(() => cardsQ.data ?? [], [cardsQ.data])
  const byId = useMemo(() => Object.fromEntries(all.map((c) => [c.id, c])), [all])
  const saved = useMemo(() => (cardsQ.isSuccess && savedQ.isSuccess ? planFromDefault(savedQ.data, byId) : null), [cardsQ.isSuccess, savedQ.isSuccess, savedQ.data, byId])
  const opp = match.data?.youAreHome ? match.data?.awayLineup : match.data?.homeLineup
  const secondsLeft = useCountdown(match.data?.lineupDeadline)
  const status = match.data?.status

  useEffect(() => {
    if (status && isUnderway(status)) nav(`/match/${id}/live`)
  }, [status, id, nav])

  // Start from the saved default, or the best seven for the pitch, so locking in only needs tweaks; edits replace it.
  const pitch = match.data?.pitch
  const suggested = useMemo(() => suggestedPlan(all, byId, pitch), [all, byId, pitch])
  const ready = cardsQ.isSuccess && savedQ.isSuccess && !!match.data
  const current = plan ?? saved ?? suggested
  const { squadErr, bowlErr, ok } = planErrors(current, byId)
  const changedFromDefault = !!saved && !samePlan(current, saved)
  const youLocked = (match.data?.youAreHome ? match.data?.homeLineup : match.data?.awayLineup)?.locked
  const swaps = savedQ.data?.swaps ?? []
  const tips = useTips()
  const tipUp = ready && ok && !youLocked && tips.shows('lineup')

  function fill(by: 'pitch' | 'form') {
    const rank = by === 'form' ? compareForm : (a: (typeof all)[number], b: (typeof all)[number]) => pickValue(b, pitch) - pickValue(a, pitch)
    setPlan(withTeam(current, placeInSlots(bestTeam(all, rank)), byId))
    setNote('')
  }

  async function lock() {
    setErr('')
    setBusy('lock')
    try {
      const m = await api.lockLineup(id!, toRequest(current))
      if (tipUp) tips.close('lineup')
      if (isUnderway(m.status)) nav(`/match/${id}/live`)
      else setNote('Locked in. Waiting for your opponent.')
    } catch (e) {
      if (await choosing(e)) return
      setErr((e as Error).message)
    } finally {
      setBusy(null)
    }
  }

  async function saveDefault() {
    setErr('')
    setBusy('save')
    try {
      await api.saveSquad(toRequest(current))
      await qc.invalidateQueries({ queryKey: ['squad'] })
      setNote('Saved as your default team and strategy.')
    } catch (e) {
      setErr((e as Error).message)
    } finally {
      setBusy(null)
    }
  }

  if (isMissing(match)) return <MatchMissing />

  if (match.data?.status === 'WAITING_ROOM' || match.data?.status === 'CANCELLED') {
    return <WaitingRoom match={match.data} />
  }

  if (match.data?.status === 'MATCHING') {
    return (
      <div className="max-w-lg mx-auto text-center py-16">
        <h1 className="font-display text-4xl font-semibold">Finding an opponent</h1>
        <p className="text-muted mt-2">Stay on this page. You will set your lineup as soon as someone joins.</p>
      </div>
    )
  }

  const fillTools = (
    <div className="chip-row">
      {saved && <Button variant="outline" disabled={!changedFromDefault} onClick={() => { setPlan(null); setNote('Back to your default.') }}><RotateCcw size={16} aria-hidden /> Load my default</Button>}
      <Button variant="outline" disabled={!match.data?.pitch} onClick={() => fill('pitch')} title="Your best rated seven, with bowlers who suit this pitch rated higher.">Best for this pitch</Button>
      <Button variant="outline" onClick={() => fill('form')} title="Picks by average match rating. Cards that haven't played yet come after, by overall.">Fill in-form 7</Button>
    </div>
  )
  const problem = squadErr ?? bowlErr ?? null
  const planTab: PlanSection | null = tab === 'summary' || tab === 'scout' ? null : tab

  return (
    <div className="space-y-4 lg:space-y-6 pb-24 lg:pb-28">
      <PageHeader
        title="Set your lineup"
        lede={<>vs {match.data?.opponent.name ?? 'opponent'}{match.data?.opponent.trophies != null ? ` · ${match.data.opponent.trophies} trophies` : ''}<span className="hidden sm:inline">. Check the pitch and their captain, pick your captain and orders, then lock in.</span></>}
        action={<div className="hidden lg:block">{fillTools}</div>}
      />

      <Stakes stakes={match.data?.stakes} />

      {me.data?.season?.owes && <SeasonPanel season={me.data.season} />}

      <MobileTabs
        label="Lineup"
        value={tab}
        onChange={setTab}
        tabs={[
          { key: 'summary', label: 'Summary' },
          { key: 'team', label: 'Team', badge: current.picked.filter(Boolean).length < 7 ? `${current.picked.filter(Boolean).length}/7` : null, warn: !!squadErr },
          { key: 'batting', label: 'Batting' },
          { key: 'bowling', label: 'Bowling', badge: bowlErr ? '!' : null, warn: !!bowlErr },
          { key: 'captain', label: 'Captain' },
          { key: 'plan', label: 'Plan' },
          { key: 'scout', label: 'Scout' },
        ]}
      />

      {match.data?.mode === 'tournament' && match.data.tournamentId && (
        <Link to={`/tournaments/${match.data.tournamentId}`} className="flex items-center gap-3 rounded-2xl border border-[#ffd166]/60 bg-[#ffd166]/10 px-4 py-3 hover:bg-[#ffd166]/15">
          <Trophy size={20} className="text-[#b7791f] dark:text-[#ffd166] shrink-0" aria-hidden />
          <p><b>{match.data.tournamentName}</b> · {STAGE_LABEL[match.data.stage ?? ''] ?? 'Tournament'} match. No trophies or cards at stake; the result counts in the tournament. <span className="underline">View table</span></p>
        </Link>
      )}

      {match.data?.mode === 'friendly' && (
        <div className="flex items-center gap-3 rounded-2xl border border-[#38bdf8]/50 bg-[#38bdf8]/10 px-4 py-3">
          <Handshake size={20} className="text-[#38bdf8] shrink-0" aria-hidden />
          <p><b>Friendly match.</b> The result is saved to your history, but no trophies, cards or XP change hands.</p>
        </div>
      )}

      {secondsLeft != null && !youLocked && (
        <div className="flex items-center gap-3 rounded-2xl border-2 border-cta/60 bg-cta/10 px-4 py-3" role="status">
          <Clock size={22} className="text-cta shrink-0" aria-hidden />
          <p><b>Your opponent has locked in.</b> Lock in within <b className="tabular">{Math.floor(secondsLeft / 60)}:{String(secondsLeft % 60).padStart(2, '0')}</b> or your default team and strategy will be used.</p>
        </div>
      )}

      {ready && !plan && <SwapNotice swaps={swaps} byId={byId} />}
      {ready && saved && !changedFromDefault && !swaps.length && (
        <div className="hidden lg:flex items-center gap-3 rounded-2xl border border-accent/50 bg-accent/10 px-4 py-3">
          <Sparkles size={20} className="text-accent shrink-0" aria-hidden />
          <p>Your default team, captain and orders are loaded. Adjust for this pitch and opponent, or lock in as is.</p>
        </div>
      )}
      {tipUp ? (
        <Tip id="lineup" onClose={() => tips.close('lineup')} onSkipAll={tips.skipAll} />
      ) : ready && !saved && (
        <p className="text-sm text-muted">You start with your best seven for this pitch. To start from a team of your own, save one in <Link className="underline" to="/squad">Squad &amp; strategy</Link>.</p>
      )}

      {ready && tab === 'summary' && (
        <div className="lg:hidden">
          <PlanSummary plan={current} byId={byId} pitch={match.data?.pitch} oppCaptain={match.data?.opponentCaptain} problem={problem} onEdit={setTab} />
        </div>
      )}

      <div className={cn(tab !== 'scout' && 'hidden lg:block')}>
        <ScoutingPanel pitch={match.data?.pitch} captain={match.data?.opponentCaptain} oppCards={opp?.cards ?? []} myCards={all} rivalries={match.data?.rivalries} />
      </div>
      {tab === 'scout' && (
        <Panel className="lg:hidden">
          <h2 className="font-display text-2xl font-semibold">Opponent</h2>
          <p className="text-muted text-sm mb-3">Their cards show after they lock in. Batting and bowling orders stay hidden.</p>
          <div className="flex flex-wrap gap-2">
            {(opp?.cards ?? []).map((c) => <PlayerCard key={c.id} card={c} size="sm" />)}
            {!opp?.cards?.length && <p className="text-muted">Waiting for their lineup.</p>}
          </div>
        </Panel>
      )}

      {ready ? (
        <PlanEditor
          cards={all}
          plan={current}
          onChange={(p) => { setPlan(p); setNote('') }}
          pitch={match.data?.pitch}
          section={planTab}
          teamTools={fillTools}
          aside={
            <Panel>
              <h2 className="font-display text-2xl font-semibold">Opponent</h2>
              <p className="text-muted text-sm mb-3">Their cards show after they lock in. Batting and bowling orders stay hidden.</p>
              <div className="flex flex-wrap gap-2">
                {(opp?.cards ?? []).map((c) => <PlayerCard key={c.id} card={c} size="sm" />)}
                {!opp?.cards?.length && <p className="text-muted">Waiting for their lineup.</p>}
              </div>
            </Panel>
          }
        />
      ) : (
        <p className="text-muted">Loading your cards…</p>
      )}

      <div className="fixed bottom-[calc(3.5rem+env(safe-area-inset-bottom))] md:bottom-0 inset-x-0 md:left-60 z-30 glass border-t border-border">
        <div className="max-w-6xl mx-auto flex flex-wrap items-center gap-2 sm:gap-3 px-3 sm:px-4 py-2 sm:py-3">
          <Button className="flex-1 sm:flex-none" disabled={!ok || !!busy || youLocked} onClick={lock}>{busy === 'lock' ? 'Locking in…' : youLocked ? 'Locked in' : 'Lock in lineup'}</Button>
          <Button variant="outline" disabled={!ok || !!busy || (!!saved && !changedFromDefault && !swaps.length)} onClick={saveDefault} aria-label="Save as my default">
            <Save size={16} aria-hidden /> <span className="hidden sm:inline">{busy === 'save' ? 'Saving…' : 'Save as my default'}</span>
          </Button>
          <p className="hidden sm:block text-sm text-muted">
            {squadErr ?? bowlErr ?? (changedFromDefault ? 'Changed from your default.' : saved ? 'Using your default.' : 'Ready to lock in.')}
          </p>
          {note && <p className="text-sm text-success" role="status">{note}</p>}
          {err && <p className="text-sm text-wicket" role="alert">{err}</p>}
        </div>
      </div>
    </div>
  )
}
