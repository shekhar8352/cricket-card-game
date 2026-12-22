import type { ReactNode, Ref } from 'react'
import { ChevronLeft, Sparkles, Zap } from 'lucide-react'
import { Link } from 'react-router-dom'
import { cn } from '../../lib/cn'
import { plainChance, winSwing } from '../../lib/calls'
import { momentumWords } from '../../lib/tactics'
import {
  MAX_WICKETS, OVERS, battedFirstBats, chaseLine, oversText, targetLine, type InningsState, type LiveState,
} from '../../lib/matchState'
import type { MatchDTO } from '../../types/engine'
import { MomentumBar, MomentumMarks } from './MomentumBar'

export interface ScoreboardProps {
  m: MatchDTO
  state: LiveState
  /** The Super Over so far, its innings counted from the start again. */
  soState: LiveState | null
  /** The innings being played or called for: 0 and 1, then 2 and 3 in a Super Over. */
  innings: number
  /** The side that batted first, and the other one. */
  first: { name: string; you: boolean }
  second: { name: string; you: boolean }
  you: string
  started: boolean
  powerplay: boolean
  /** Between the innings, before the chase starts. */
  isBreak: boolean
  paused: boolean
  done: boolean
  /** Your chance to win, 0 to 100. null: not known yet. undefined: not shown. */
  win: number | null | undefined
  /** Your chance one ball earlier, and that ball's key: the bar shows how far the last ball moved it. */
  winBefore?: number | null
  swingKey?: string
  /** Matches on calls show the server's chance, in words as well. */
  serverChance: boolean
  momentum: number | null
  momentumMax: number
  extraUse: string
}

/**
 * The scoreboard. Under 1024 px it is two lines that stay at the top while you
 * scroll, so the pitch and your call fit below them; from there it is the full board.
 */
export function Scoreboard(props: ScoreboardProps & { compactRef: Ref<HTMLElement> }) {
  return (
    <>
      <Compact {...props} />
      <Full {...props} />
    </>
  )
}

function Compact({ m, state, soState, innings, first, started, isBreak, paused, win, winBefore, swingKey, momentum, momentumMax, extraUse, compactRef }: ScoreboardProps & { compactRef: Ref<HTMLElement> }) {
  const so = innings >= 2
  const st = [state.first, state.second, soState?.first, soState?.second][innings]
  const youBat = battedFirstBats(innings) === first.you
  const opponent = m.opponent.name
  const line = paused && m.status === 'SUPER_OVER'
    ? 'Tied'
    : innings === 0
      ? isBreak || paused ? `Target ${state.first.runs + 1}` : targetLine({ chasing: false, needed: 0, ballsLeft: 0, ballsBowled: started ? state.first.legalBalls : 0, projected: state.projected ?? 0 })
      : innings === 2
        ? 'Super Over'
        : chaseLine((so ? soState?.first.runs ?? 0 : state.first.runs) + 1, st, so)
  return (
    <section ref={compactRef} aria-label="Scoreboard" className="scorebug sticky top-0 z-20 -mx-3 px-3 pb-2 pt-[env(safe-area-inset-top)] sm:-mx-4 sm:px-4 md:top-16 md:mx-0 md:rounded-2xl lg:hidden">
      <div className="flex h-11 items-center gap-2 whitespace-nowrap">
        <Link to="/" aria-label="Back to Home" className="-ml-3 -mr-1 grid size-11 shrink-0 place-items-center rounded-lg text-white/80 hover:text-white focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-accent-bright">
          <ChevronLeft size={22} aria-hidden />
        </Link>
        <span className={cn('min-w-[2.5ch] truncate font-display text-xl font-bold leading-snug', youBat && 'text-[#ffd166]')}>{youBat ? 'You' : opponent}</span>
        <span className="shrink-0 font-display text-[1.75rem] font-bold leading-none tabular">{st?.runs ?? 0}/{st?.wickets ?? 0}</span>
        <span className="shrink-0 self-end pb-2.5 text-sm font-semibold leading-none tabular text-white/70">{oversText(st?.legalBalls ?? 0)}<span className="sr-only"> overs</span></span>
        <span className="ml-auto min-w-0 truncate pl-1 text-sm font-semibold tabular">{line}</span>
      </div>
      {so ? (
        <p className="truncate text-xs font-semibold leading-4 text-white/75">
          {innings === 3 ? `Super Over: ${youBat ? opponent : 'you'} made ${soState?.first.runs ?? 0}` : `Match tied on ${state.first.runs}. One over each.`}
        </p>
      ) : (
        <div className="flex h-4 items-center gap-2.5 text-xs font-semibold tabular text-white/85">
          {win !== undefined && (
            <>
              <span className="relative shrink-0">
                You {win == null ? '–' : `${win}%`}
                {/* Over the start of the bar, so the bar keeps its width. */}
                <WinDelta before={winBefore} after={win} swingKey={swingKey} className="absolute left-full top-1/2 z-10 ml-1.5 -translate-y-1/2 rounded bg-[#0b1620] px-1" />
              </span>
              <WinBar pct={win} before={winBefore} swingKey={swingKey} className="h-2 min-w-0 flex-1" />
            </>
          )}
          {momentum != null && (
            <span className="flex shrink-0 items-center gap-1">
              {extraUse && <Sparkles size={12} className="text-[#ffd166]" aria-hidden />}
              <MomentumMarks bar={momentum} max={momentumMax} words={momentumWords(momentum, momentumMax, opponent)} extraUse={extraUse} />
            </span>
          )}
        </div>
      )}
    </section>
  )
}

/** How far the last ball moved your chance, for 1.5 s: +12 in green, −12 in red. Only from 5 points. */
function WinDelta({ before, after, swingKey, className }: { before?: number | null; after: number | null; swingKey?: string; className?: string }) {
  const { delta, show } = winSwing(before, after)
  if (!show) return null
  return (
    <span key={swingKey} aria-hidden className={cn('win-delta font-bold tabular', className)} style={{ color: delta > 0 ? '#5ff0a8' : '#ff7a7a' }}>
      {delta > 0 ? `+${delta}` : `−${-delta}`}
    </span>
  )
}

/**
 * Your chance to win: green from the left over red. The green grows or shrinks to the new value, and the
 * part the last ball moved shows in white, fading. Only position, size and opacity move.
 */
function WinBar({ pct, before, swingKey, words, className }: { pct: number | null; before?: number | null; swingKey?: string; words?: string; className?: string }) {
  const p = pct ?? 50
  const { show } = winSwing(before, pct)
  return (
    <div
      className={cn('relative overflow-hidden rounded-full bg-gradient-to-r from-[#ff7a7a] to-[#e04848]', className)}
      role="meter"
      aria-label="Your chance to win"
      aria-valuemin={0}
      aria-valuemax={100}
      aria-valuenow={pct ?? 50}
      aria-valuetext={pct == null ? 'Not known yet' : words ? `${pct}%, ${words}` : `${pct}%`}
    >
      <div className="absolute inset-0 origin-left bg-gradient-to-r from-[#1fc77a] to-[#5ff0a8] transition-transform duration-700" style={{ transform: `scaleX(${p / 100})` }} />
      {show && before != null && pct != null && (
        <div key={swingKey} className="win-swing absolute inset-y-0 bg-white/50" style={{ left: `${Math.min(before, pct)}%`, width: `${Math.abs(pct - before)}%` }} />
      )}
    </div>
  )
}

function Full({ m, state, innings, first, second, you, started, powerplay, isBreak, paused, done, win, winBefore, swingKey, serverChance, momentum, momentumMax, extraUse }: ScoreboardProps) {
  const inn = state.second ? 1 : 0
  const words = serverChance && win != null ? plainChance(win) : undefined
  return (
    <section className="scorebug hidden overflow-hidden rounded-2xl lg:block" aria-label="Scoreboard">
      <div className="flex items-center justify-between gap-3 px-4 pt-3 text-xs font-semibold uppercase tracking-[0.16em] text-white/60">
        <span className="flex min-w-0 items-center gap-2 whitespace-nowrap">
          {done && m.status === 'COMPLETE' ? <span>Full time</span> : paused ? <span>{m.status === 'SUPER_OVER' ? 'Tied' : 'Innings break'}</span> : <><span className="live-dot" aria-hidden /> Live</>}
          <span className="text-white/30">·</span>
          {innings >= 2 ? 'Super Over' : inn === 0 ? '1st innings' : 'Chase'}
          {powerplay && <span className="ml-1 rounded bg-cta px-1.5 py-0.5 text-[10px] font-bold tracking-wide text-cta-fg">POWERPLAY · 2 OUT</span>}
        </span>
        <span>{m.pitch ? `${m.pitch.name} pitch · par ${m.pitch.par}` : `${OVERS} overs · ${MAX_WICKETS} wickets`}</span>
      </div>
      <div className="grid grid-cols-[1fr_auto_1fr] items-center gap-2 px-4 py-3">
        <TeamScore {...first} st={state.first} active={inn === 0} started={started} />
        <span className="font-display text-xl font-bold text-white/40">VS</span>
        <TeamScore {...second} st={state.second} active={inn === 1} started={!!state.second} align="right" pending={isBreak || paused ? `Target ${state.first.runs + 1}` : 'Yet to bat'} />
      </div>
      <div className="grid grid-cols-4 border-t border-white/10 text-center">
        <Stat label="Run rate" value={state.crr.toFixed(2)} />
        {state.second ? (
          <>
            <Stat label="Target" value={String(state.target)} />
            <Stat label="Need" value={chaseLine(state.first.runs + 1, state.second).replace('Need ', '')} hot={state.ballsLeft <= 6} />
            <Stat label="Req. rate" value={state.rrr != null ? state.rrr.toFixed(2) : '—'} />
          </>
        ) : (
          <>
            <Stat label="Projected" value={started ? String(state.projected) : '—'} />
            <Stat label="Partnership" value={`${state.now.partnership.runs} (${state.now.partnership.balls})`} />
            <Stat label="Boundaries" value={`${state.now.fours}×4  ${state.now.sixes}×6`} />
          </>
        )}
      </div>
      {/* Matches on calls: the server's win chance, hidden in a Super Over. */}
      {win !== undefined && (
        <div className="border-t border-white/10 px-4 pb-4 pt-3">
          <div className="mb-1.5 flex justify-between gap-2 text-xs font-semibold uppercase tracking-wider text-white/60">
            <span className="truncate">
              {you} {win == null ? '—' : `${win}%`} <WinDelta before={winBefore} after={win} swingKey={swingKey} className="ml-1 normal-case tracking-normal" />
            </span>
            <span className={cn('truncate', serverChance && 'normal-case tracking-normal text-white/75')}>{serverChance ? (words ? `Your chance: ${words}` : 'Your chance') : 'Win predictor'}</span>
            <span className="truncate text-right">{win == null ? '—' : `${100 - win}%`} {m.opponent.name}</span>
          </div>
          <WinBar pct={win} before={winBefore} swingKey={swingKey} words={words} className="h-2.5" />
        </div>
      )}
      {momentum != null && <MomentumBar bar={momentum} max={momentumMax} opponent={m.opponent.name} extraUse={extraUse} />}
    </section>
  )
}

function TeamScore({ name, you, st, active, started, align = 'left', pending }: {
  name: string; you: boolean; st?: InningsState; active: boolean; started: boolean; align?: 'left' | 'right'; pending?: string
}) {
  return (
    <div className={cn('min-w-0', align === 'right' && 'text-right', !active && 'opacity-60')}>
      <div className={cn('flex items-center gap-2 text-sm font-semibold uppercase tracking-wide', align === 'right' && 'justify-end')}>
        <span className="truncate">{name}</span>
        {you && <span className="rounded bg-cta px-1.5 text-[10px] font-bold text-cta-fg">YOU</span>}
        {active && <Zap size={14} className="shrink-0 text-cta" aria-label="batting" />}
      </div>
      {st && started ? (
        <p className="mt-1 font-display font-bold leading-none tabular">
          <span className="text-5xl">{st.runs}/{st.wickets}</span>
          <span className="ml-1.5 text-lg text-white/60">({oversText(st.legalBalls)})</span>
        </p>
      ) : (
        <p className="mt-1 font-display text-2xl font-bold text-white/70">{pending}</p>
      )}
    </div>
  )
}

function Stat({ label, value, hot }: { label: string; value: ReactNode; hot?: boolean }) {
  return (
    <div className="min-w-0 border-white/10 px-3 py-2 [&:not(:first-child)]:border-l">
      <div className="truncate text-[11px] font-semibold uppercase tracking-wider text-white/50">{label}</div>
      <div className={cn('font-display text-xl font-bold tabular', hot && 'text-cta')}>{value}</div>
    </div>
  )
}
