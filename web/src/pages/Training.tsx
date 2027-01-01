import { useMemo, useState } from 'react'
import { keepPreviousData, useQuery, useQueryClient } from '@tanstack/react-query'
import { useSearchParams } from 'react-router-dom'
import { AlertTriangle, ArrowDown, ArrowLeft, ArrowRight, ArrowUp, ChevronDown, Lock, Sparkles, Wand2, X, Zap } from 'lucide-react'
import { api } from '../api/client'
import { PlayerCard } from '../components/card/PlayerCard'
import { PlayerAvatar } from '../components/card/PlayerAvatar'
import { ConfirmSheet } from '../components/training/ConfirmSheet'
import { PathPanel, Step } from '../components/training/PathPicker'
import { CHOICE_KEY, usePlanned14 } from '../components/season/seasonChoice'
import { SeasonNote } from '../components/season/SeasonPanel'
import { Tip } from '../components/guide/Tip'
import { useTips } from '../components/guide/useTips'
import { Button } from '../components/ui/button'
import { EmptyState, PageHeader, Panel } from '../components/ui/chrome'
import { shortName } from '../lib/cardStats'
import { cn } from '../lib/cn'
import { ROLE_LABEL } from '../lib/labels'
import { pathOf, pathsFor, skillChanges } from '../lib/paths'
import { applyXP, byFodderValue, roleFit, capOf, isHeld, isPrecious, limitOf, nextLevelXP, sacXP, sliderSteps, smartPick, sparePool, stepXP, teamCards, xpNeeded, xpToCap, type Progression } from '../lib/training'
import { weekday } from '../lib/season'
import type { PlayerCard as Card, SeasonState } from '../types/engine'

type Done = { name: string; from: number; to: number; ovFrom: number; ovTo: number; xp: number; maxed: boolean }

export function TrainingPage() {
  const [sp, setSp] = useSearchParams()
  const cards = useQuery({ queryKey: ['cards'], queryFn: api.cards })
  const squad = useQuery({ queryKey: ['squad'], queryFn: api.squad })
  const me = useQuery({ queryKey: ['me'], queryFn: api.me })
  const model = useQuery({ queryKey: ['engine-model'], queryFn: api.engineModel, staleTime: Infinity })
  const target = sp.get('target') ?? ''
  const setTarget = (id: string) => {
    setSp(id ? { target: id } : {}, { replace: false })
    window.scrollTo({ top: 0 })
  }

  const all = useMemo(() => cards.data ?? [], [cards.data])
  const inSquad = useMemo(() => new Set(squad.data?.cardIds ?? []), [squad.data])
  const prog = model.data?.progression
  const balance = me.data?.trainingXp // undefined until it loads
  const season = me.data?.season
  const planned = usePlanned14(season, !!me.data)
  const t = all.find((c) => c.id === target)

  if (t) return <Workbench key={t.id} target={t} all={all} inSquad={inSquad} prog={prog} balance={balance} season={season} planned={planned} onBack={() => setTarget('')} />
  return <TargetPicker all={all} loading={cards.isPending} inSquad={inSquad} prog={prog} balance={balance} season={season} planned={planned} onPick={setTarget} />
}

// ─── Step 1: who to train ──────────────────────────────────────────────────

function TargetPicker({ all, loading, inSquad, prog, balance = 0, season, planned, onPick }: { all: Card[]; loading: boolean; inSquad: Set<string>; prog?: Progression; balance?: number; season?: SeasonState; planned?: Set<string>; onPick: (id: string) => void }) {
  const [showAll, setShowAll] = useState(false)
  const tips = useTips()
  const rows = useMemo(() => {
    const team = teamCards(all, inSquad)
    return all.map((c) => {
      const maxed = c.level >= capOf(c, prog)
      const held = isHeld(c, prog) // by this week's limit
      const pool = maxed || !planned ? [] : sparePool(all, c, team, planned)
      const fuel = balance + pool.reduce((s, x) => s + sacXP(x, c, prog), 0)
      const ready = !maxed && !held && fuel > 0 && fuel >= xpNeeded(c, c.level + 1, prog)
      const copies = pool.filter((x) => x.playerId === c.playerId).length
      return { c, maxed, held, ready, copies, squad: inSquad.has(c.id) }
    })
  }, [all, inSquad, prog, balance, planned])
  const rank = (r: (typeof rows)[number]) => (r.maxed ? 2 : r.ready ? 0 : 1)
  const sortRows = (list: typeof rows) => list.sort((a, b) => rank(a) - rank(b) || b.c.overall - a.c.overall)
  const squadRows = sortRows(rows.filter((r) => r.squad))
  const otherRows = sortRows(rows.filter((r) => !r.squad))
  const readyCount = rows.filter((r) => r.ready && r.squad).length
  const shownOthers = showAll || squadRows.length === 0 ? otherRows : otherRows.filter((r) => !r.maxed).slice(0, 6)

  const grid = (list: typeof rows) => (
    <div className="grid grid-cols-4 sm:grid-cols-5 lg:grid-cols-7 gap-x-2 gap-y-3 sm:gap-3">
      {list.map(({ c, maxed, held, ready, copies }) => (
        <div key={c.id} className="relative">
          <PlayerCard card={c} size="sm" className="w-full max-w-none" status={maxed ? 'Max level' : undefined} onClick={() => onPick(c.id)} />
          <span className="mt-1 flex flex-wrap justify-center gap-1 min-h-5">
            {ready && <Chip tone="good"><Zap size={11} aria-hidden /> Ready</Chip>}
            {held && <Chip>Week’s limit</Chip>}
            {copies > 0 && <Chip tone="cta">{copies}× copy</Chip>}
            {maxed && pathsFor(c.role, prog).length > 0 && !pathOf(c, prog) && <Chip tone="cta">Pick a path</Chip>}
            {!maxed && !held && !ready && !copies && <Chip>Lv {c.level}/{capOf(c, prog)}</Chip>}
          </span>
        </div>
      ))}
    </div>
  )

  return (
    <div>
      <PageHeader
        title="Training"
        lede={
          <>
            Pick a player and a training path, then use training XP or spare cards to level up. Each level closes part of the gap to 99.{' '}
            <span className="hidden sm:inline">Higher-rated cards and cards of the same role give more XP, and copies of the same player give the most.</span>
          </>
        }
        action={balance > 0 && <p className="inline-flex items-center gap-1.5 rounded-full bg-cta/15 px-3 py-1.5 text-sm font-semibold"><Zap size={16} className="text-cta" aria-hidden /> {balance} training XP to spend</p>}
      />
      {balance > 0 && tips.shows('training') && <Tip id="training" className="mb-4" onClose={() => tips.close('training')} onSkipAll={tips.skipAll} />}
      <SeasonNote season={season} limits />
      {all.length === 0 && !loading ? (
        <EmptyState title="No cards to train" body="Earn cards from matches, then come back to level them up." />
      ) : (
        <div className="space-y-6">
          {squadRows.length > 0 && (
            <section>
              <h2 className="font-display text-xl sm:text-2xl font-bold uppercase">Your squad</h2>
              <p className="text-sm text-muted mb-3">{readyCount > 0 ? `${readyCount} marked Ready can level up now with your training XP and spare cards.` : 'The players you actually field. Train these first.'}</p>
              {grid(squadRows)}
            </section>
          )}
          {otherRows.length > 0 && (
            <section>
              <h2 className="font-display text-xl sm:text-2xl font-bold uppercase mb-3">{squadRows.length ? 'Rest of your collection' : 'Choose who to train'}</h2>
              {grid(shownOthers)}
              {shownOthers.length < otherRows.length && (
                <Button variant="outline" className="mt-3 w-full sm:w-auto" onClick={() => setShowAll(true)}>
                  Show all {otherRows.length} cards <ChevronDown size={16} aria-hidden />
                </Button>
              )}
            </section>
          )}
        </div>
      )}
    </div>
  )
}

function Chip({ tone, children }: { tone?: 'good' | 'cta' | 'warn'; children: React.ReactNode }) {
  return (
    <span className={cn(
      'inline-flex items-center gap-0.5 whitespace-nowrap rounded-full px-1.5 py-0.5 text-[11px] font-bold leading-none',
      tone === 'good' ? 'bg-success/15 text-success' : tone === 'cta' ? 'bg-cta text-cta-fg' : tone === 'warn' ? 'bg-wicket/15 text-wicket' : 'bg-black/5 dark:bg-white/10 text-muted',
    )}>{children}</span>
  )
}

// ─── Step 2: the workbench ────────────────────────────────────────────────

function Workbench({ target: t, all, inSquad, prog, balance, season, planned, onBack }: { target: Card; all: Card[]; inSquad: Set<string>; prog?: Progression; balance?: number; season?: SeasonState; planned?: Set<string>; onBack: () => void }) {
  const qc = useQueryClient()
  const [sac, setSac] = useState<string[]>([])
  const [wantXP, setWantXP] = useState(0)
  // A picked path not saved yet. It lapses if the card's path changes, here or on another device.
  const [picked, setPicked] = useState({ id: '', from: '' })
  const pick = picked.from === (t.path ?? '') && !t.pathChanged ? picked.id : ''
  const setPick = (id: string) => setPicked({ id, from: t.path ?? '' })
  const [showValuable, setShowValuable] = useState(false)
  const [ask, setAsk] = useState(false)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const [done, setDone] = useState<Done | null>(null)

  const cap = capOf(t, prog)
  const maxSac = prog?.maxSacrifices ?? 20
  const maxed = t.level >= cap
  // Early in a season: at this week's limit, and perhaps already with all the XP it can ever use.
  const held = isHeld(t, prog)
  const full = !maxed && xpToCap(t, prog) === 0
  const closed = maxed || full
  const byId = useMemo(() => Object.fromEntries(all.map((c) => [c.id, c])), [all])

  const others = useMemo(() => all.filter((c) => c.id !== t.id).sort(byFodderValue(t)), [all, t])
  const spare = others.filter((c) => !inSquad.has(c.id) && !isPrecious(c, planned))
  const valuable = others.filter((c) => !inSquad.has(c.id) && isPrecious(c, planned))
  const lockedCount = others.length - spare.length - valuable.length
  // Without a saved team the best seven show as spare, but only a tap uses them.
  const quick = useMemo(() => (planned ? sparePool(all, t, teamCards(all, inSquad), planned) : []), [all, t, inSquad, planned])
  const spareXP = quick.reduce((s, c) => s + sacXP(c, t, prog), 0)

  const chosen = sac.map((id) => byId[id]).filter(Boolean)
  const cardGain = chosen.reduce((s, c) => s + sacXP(c, t, prog), 0)
  // Cards count first; training XP can only fill what they leave, as on the server.
  const maxXP = Math.min(balance ?? 0, Math.max(0, xpToCap(t, prog) - cardGain))
  const spendXP = Math.min(wantXP, maxXP)
  const gain = cardGain + spendXP
  const after = applyXP(t, gain, prog)
  const saving = after.level >= after.limit && after.level < cap // XP past here waits on the card
  const using = [sac.length > 0 && `${sac.length} card${sac.length === 1 ? '' : 's'}`, spendXP > 0 && `${spendXP} training XP`].filter(Boolean).join(' and ')
  const precious = chosen.filter((c) => isPrecious(c, planned))

  // Quick picks, worked out from spare cards only.
  const nextPick = useMemo(() => (maxed || held ? [] : smartPick(t, quick, t.level + 1, prog)), [t, quick, prog, maxed, held])
  const maxPick = useMemo(() => (maxed || held ? [] : smartPick(t, quick, limitOf(t, prog), prog)), [t, quick, prog, maxed, held])
  const levelWith = (ids: string[]) => applyXP(t, ids.reduce((s, id) => s + sacXP(byId[id], t, prog), 0), prog).level
  const nextOK = nextPick.length > 0 && levelWith(nextPick) > t.level

  const levelsGained = after.level - t.level
  // A card needs a path before it can be trained. The first one goes with the session.
  const paths = pathsFor(t.role, prog)
  const onPath = pathOf(t, prog)
  const firstPath = onPath ? undefined : paths.find((x) => x.id === pick)
  const needsPath = paths.length > 0 && !onPath && !firstPath
  const lastName = t.name.split(' ').slice(-1)[0]
  const ratings = useQuery({ queryKey: ['card-paths', t.id, t.level], queryFn: () => api.pathOptions(t.id), enabled: paths.length > 0 })
  // The server works out the overall. It depends only on the level reached, so
  // dragging the XP slider asks once per level, not once per step.
  const preview = useQuery({
    queryKey: ['train-preview', t.id, after.level, onPath?.id ?? pick],
    queryFn: () => api.previewTraining(t.id, sac, spendXP, firstPath?.id ?? ''),
    enabled: levelsGained > 0 && !maxed,
    placeholderData: keepPreviousData,
    retry: false,
  })
  const ovrAfter = levelsGained > 0 && preview.data && !preview.isPlaceholderData ? preview.data.result.overallAfter : null
  const ovrOnPath = firstPath && ratings.data?.options.find((o) => o.id === firstPath.id)?.now

  function select(ids: string[]) {
    setErr('')
    setDone(null)
    setSac(ids.slice(0, maxSac))
  }
  function chooseXP(xp: number) {
    setErr('')
    setDone(null)
    setWantXP(xp)
  }
  /** Quick picks name the level their cards reach, so they start without training XP. */
  function quickPick(ids: string[]) {
    select(ids)
    setWantXP(0)
  }
  function toggle(c: Card) {
    if (inSquad.has(c.id)) return
    select(sac.includes(c.id) ? sac.filter((x) => x !== c.id) : sac.length >= maxSac ? sac : [...sac, c.id])
  }

  async function confirm() {
    setBusy(true)
    setErr('')
    try {
      const r = await api.train(t.id, sac, spendXP, firstPath?.id ?? '')
      setDone({ name: t.name, from: r.result.levelBefore, to: r.result.levelAfter, ovFrom: r.result.overallBefore, ovTo: r.result.overallAfter, xp: r.result.xpGained, maxed: r.result.levelAfter >= r.result.levelCap })
      setSac([])
      setWantXP(0)
      setPick('')
      setAsk(false)
      window.scrollTo({ top: 0, behavior: 'smooth' })
    } catch (e) {
      setErr((e as Error).message)
      setAsk(false)
    } finally {
      // Also after a refusal: the balance may have been spent on another device.
      // The squad too: which card stands in for a repeated one depends on ratings.
      await Promise.all([['cards'], ['me'], ['squad'], CHOICE_KEY].map((queryKey) => qc.invalidateQueries({ queryKey })))
      setBusy(false)
    }
  }

  const shownLevel = levelsGained > 0 ? after.level : t.level + 1
  const changes = maxed ? [] : skillChanges(t, shownLevel, prog, onPath?.id ?? pick)

  return (
    <div className="pb-28 md:pb-24">
      <button type="button" onClick={onBack} className="inline-flex items-center gap-1 min-h-10 -ml-1 px-1 text-sm font-semibold text-accent cursor-pointer">
        <ArrowLeft size={16} aria-hidden /> All players
      </button>
      <SeasonNote season={season} />

      <div className="grid lg:grid-cols-[320px_1fr] gap-4 lg:gap-6 items-start mt-1">
        {/* Who's training and what they get */}
        <Panel className="lg:sticky lg:top-24 !p-3 sm:!p-4">
          {done ? (
            <div id="train-result" tabIndex={-1} className="fade-up text-center py-1 focus:outline-none" role="status">
              <Sparkles className="mx-auto text-cta" size={28} aria-hidden />
              <p className="font-display text-3xl font-bold uppercase mt-1">{done.to > done.from ? 'Level up!' : `+${done.xp} XP`}</p>
              <p className="text-sm text-muted">{done.name}</p>
              {done.to > done.from && (
                <p className="font-display text-xl font-bold mt-1">Lv {done.from} <ArrowRight size={16} className="inline -mt-1" aria-hidden /> <span className="text-success">Lv {done.to}</span> · OVR <Step from={done.ovFrom} to={done.ovTo} /></p>
              )}
              {done.maxed && <p className="text-sm text-success font-semibold mt-1">Max level reached.</p>}
            </div>
          ) : null}
          <div className={cn('flex gap-3', done && 'mt-3 pt-3 border-t border-border')}>
            <PlayerCard card={t} size="sm" className="shrink-0" />
            <div className="min-w-0 flex-1">
              <p className="font-display text-xl font-bold uppercase leading-tight truncate">{t.name}</p>
              <p className="text-xs text-muted">{t.rarity} {ROLE_LABEL[t.role]}{inSquad.has(t.id) ? ' · in your squad' : ''}</p>
              <LevelTrack cap={cap} level={t.level} to={after.level} />
              {maxed ? (
                <p className="text-sm text-success font-semibold mt-2">At the {t.rarity} level cap ({cap}).</p>
              ) : (
                <>
                  <XPBar t={t} gain={gain} after={after} />
                  <p className="text-xs text-muted mt-1 tabular">
                    {after.level >= cap
                      ? 'Reaches max level'
                      : saving
                        ? <><b className="text-fg">{after.xp} XP saved</b> for later levels</>
                        : `${after.xp}/${after.toNext} XP to Lv ${after.level + 1}`}
                    {gain > 0 && <b className="text-success"> · +{gain} XP</b>}
                  </p>
                  {saving && (
                    <p className="text-sm mt-1.5">
                      Level {after.limit} is the limit this week.{' '}
                      {season?.now?.nextLimit && `Level ${Math.min(cap, season.now.nextLimit.level)} opens on ${weekday(season.now.nextLimit.at)}. `}
                      Extra XP is saved on the card.
                    </p>
                  )}
                </>
              )}
            </div>
          </div>

          {!maxed && (
            <div className="mt-3 rounded-xl bg-black/[0.03] dark:bg-white/[0.04] px-3 py-2">
              <div className="flex items-center gap-2 font-display font-bold">
                <span className="text-xs uppercase tracking-wider text-muted font-sans">Overall</span>
                <span className="text-xl">{t.overall}</span>
                {(levelsGained > 0 || (ovrOnPath !== undefined && ovrOnPath !== t.overall)) && (
                  <>
                    <ArrowRight size={16} aria-hidden />
                    <span className={cn('text-2xl', ((levelsGained > 0 ? ovrAfter : ovrOnPath) ?? t.overall) < t.overall ? 'text-wicket' : 'text-success')}>{(levelsGained > 0 ? ovrAfter : ovrOnPath) ?? '…'}</span>
                  </>
                )}
              </div>
              <p className="text-xs font-semibold text-muted mt-1">Skills at Lv {shownLevel}{firstPath && ` on ${firstPath.name}`}</p>
              {changes.length > 0 ? (
                <ul className="mt-0.5 grid grid-cols-2 gap-x-3 text-xs">
                  {changes.map((s) => (
                    <li key={s.name} className="flex justify-between gap-1">
                      <span className="text-muted truncate">{s.name}</span>
                      <span className="tabular"><Step from={s.from} to={s.to} /></span>
                    </li>
                  ))}
                </ul>
              ) : (
                <p className="text-xs text-muted mt-0.5">No skill goes up yet. This level still counts towards the next rise.</p>
              )}
            </div>
          )}
          {after.wasted > 0 && (
            <p className="text-sm text-wicket flex gap-1.5 mt-2"><AlertTriangle size={16} className="shrink-0 mt-0.5" aria-hidden /> {after.wasted} XP goes past the cap and is lost. Remove a card.</p>
          )}
          {err && <p className="text-sm text-wicket mt-2" role="alert">{err}</p>}
        </Panel>

        <section className="min-w-0">
          {paths.length > 0 && <PathPanel card={t} prog={prog} options={ratings.data?.options} pick={pick} onPick={setPick} training={!!using} />}
          {full ? (
            <EmptyState
              title={`${t.name} has all the XP it can use`}
              body={`Its levels go up by themselves as the season opens them, up to level ${cap}.`}
              action={<Button onClick={onBack}>Choose another player</Button>}
            />
          ) : maxed ? (
            <EmptyState
              title={`${t.name} is maxed out`}
              body={`${t.rarity} cards stop at level ${cap}. ${!paths.length || t.pathChanged ? 'Pick someone else to train.' : onPath ? 'You can still change its training path once.' : 'You can still choose its training path.'}`}
              action={<Button onClick={onBack}>Choose another player</Button>}
            />
          ) : (
            <>
              {balance !== undefined && (
                <XPPanel balance={balance} max={maxXP} used={spendXP} next={nextLevelXP(t, cardGain, spendXP, prog)} nextLevel={after.level + 1} winXP={prog?.winTrainingXP ?? 150} onChange={chooseXP} />
              )}

              {/* One tap picks for you */}
              <div className="chip-row flex gap-2 overflow-x-auto pb-1">
                {nextPick.length > 0 && (
                  <QuickPick
                    active={same(sac, nextPick) && spendXP === 0}
                    onClick={() => quickPick(nextPick)}
                    title={nextOK ? `Level up → Lv ${levelWith(nextPick)}` : `Use all spare · +${spareXP} XP`}
                    sub={`${nextPick.length} spare card${nextPick.length === 1 ? '' : 's'}`}
                  />
                )}
                {maxPick.length > 0 && levelWith(maxPick) > levelWith(nextPick) && (
                  <QuickPick
                    active={same(sac, maxPick) && spendXP === 0}
                    onClick={() => quickPick(maxPick)}
                    title={levelWith(maxPick) >= cap ? `Max out → Lv ${cap}` : levelWith(maxPick) >= limitOf(t, prog) ? `This week’s limit → Lv ${levelWith(maxPick)}` : `Best possible → Lv ${levelWith(maxPick)}`}
                    sub={`${maxPick.length} spare cards`}
                  />
                )}
                {using && (
                  <Button variant="ghost" onClick={() => quickPick([])}><X size={16} aria-hidden /> Clear</Button>
                )}
              </div>
              <p className="text-xs text-muted mt-1 mb-3">
                {spare.length === 0
                  ? 'No spare cards yet. Win matches to earn more, or use a valuable card below.'
                  : !planned
                    ? 'Quick picks wait until your cards have loaded.'
                  : quick.length === 0
                    ? 'Your best seven need these cards, so quick picks leave them alone.'
                    : held
                      ? 'This card can’t level up this week, so there are no quick picks. You can still tap cards to save their XP on it.'
                    : !nextOK
                      ? `Your ${quick.length} spare cards give ${spareXP} XP: not enough for the next level yet, but you can still bank it.`
                      : `Quick picks use spare cards only: copies first, then other ${ROLE_LABEL[t.role].toLowerCase()}s, then the cheapest to lose. Your squad${planned.size > 0 ? ', your 14' : ''} and valuable cards are never picked.`}
              </p>

              <FodderGrid title="Spare cards" note={`${spare.length}`} cards={spare} t={t} prog={prog} sac={sac} full={sac.length >= maxSac} onToggle={toggle} />

              {valuable.length > 0 && (
                <div className="mt-5">
                  <button
                    type="button"
                    aria-expanded={showValuable}
                    onClick={() => setShowValuable((v) => !v)}
                    className="flex w-full items-center gap-2 min-h-11 rounded-xl border border-border px-3 text-left cursor-pointer hover:bg-black/5 dark:hover:bg-white/5"
                  >
                    <AlertTriangle size={16} className="text-cta shrink-0" aria-hidden />
                    <span className="font-semibold">Valuable cards</span>
                    <span className="text-xs text-muted truncate">{planned?.size ? 'In your 14, ' : ''}Gold, Legend, levelled or in form · {valuable.length}</span>
                    <ChevronDown size={18} className={cn('ml-auto shrink-0 transition-transform', showValuable && 'rotate-180')} aria-hidden />
                  </button>
                  {showValuable && <div className="mt-3"><FodderGrid cards={valuable} planned={planned} t={t} prog={prog} sac={sac} full={sac.length >= maxSac} onToggle={toggle} /></div>}
                </div>
              )}
              {lockedCount > 0 && (
                <p className="text-xs text-muted mt-4 flex items-center gap-1.5"><Lock size={12} aria-hidden /> {lockedCount} card{lockedCount === 1 ? ' is' : 's are'} in your saved squad and can’t be used. Change your squad to free them.</p>
              )}
            </>
          )}
        </section>
      </div>

      {/* Always-visible action bar: no scrolling back up to train */}
      {!closed && (
        <div className="fixed bottom-[calc(3.5rem+env(safe-area-inset-bottom))] md:bottom-0 inset-x-0 md:left-60 z-30 glass border-t border-border">
          <div className="max-w-6xl mx-auto flex items-center gap-3 px-3 sm:px-4 py-2 sm:py-3">
            <div className="min-w-0 flex-1 leading-tight">
              {using ? (
                <>
                  <p className="font-display text-lg font-bold truncate">
                    {levelsGained > 0 ? <>Lv {t.level} → <span className="text-success">Lv {after.level}</span></> : `+${gain} XP`}
                  </p>
                  <p className="text-xs text-muted truncate">{using}{sac.length ? ` · +${gain} XP` : ''}{after.wasted ? ` · ${after.wasted} wasted` : ''}</p>
                </>
              ) : (
                <p className="text-sm text-muted">Choose training XP, tap cards, or use a quick pick.</p>
              )}
            </div>
            {using && needsPath ? (
              <Button className="shrink-0" onClick={showPaths}>Choose a path</Button>
            ) : (
              <Button className="shrink-0" disabled={!using || busy} onClick={() => setAsk(true)}>Train</Button>
            )}
          </div>
        </div>
      )}

      {ask && (
        <ConfirmSheet
          title={levelsGained > 0 ? `Train ${lastName} to Lv ${after.level}?` : `Give ${lastName} +${gain} XP?`}
          action="Train now"
          busyText="Training…"
          fallback="train-result"
          busy={busy}
          danger={precious.length > 0}
          onConfirm={confirm}
          onClose={() => setAsk(false)}
        >
          {firstPath && <p className="text-sm text-muted mt-1">{lastName} takes the <b className="text-fg">{firstPath.name}</b> path. You can change it once.</p>}
          {onPath && pick && <p className="text-sm text-muted mt-1">This trains on the <b className="text-fg">{onPath.name}</b> path. Your path change isn’t saved yet.</p>}
          {spendXP > 0 && <p className="text-sm text-muted mt-1">This spends <b className="text-fg">{spendXP} training XP</b> and leaves you {(balance ?? 0) - spendXP}.</p>}
          {sac.length > 0 && <p className="text-sm text-muted mt-1">{sac.length === 1 ? 'This card' : `These ${sac.length} cards`} will be used up for good:</p>}
          {sac.length > 0 && <div className="chip-scroll flex gap-2 overflow-x-auto mt-2 pb-1">
            {chosen.map((c) => (
              <span key={c.id} className="flex flex-col items-center min-w-14 shrink-0">
                <span className="relative">
                  <PlayerAvatar name={c.name} rarity={c.rarity} />
                  {isPrecious(c, planned) && <AlertTriangle size={14} className="absolute -top-1 -right-1 text-cta fill-[var(--card-bg)]" aria-label="Valuable" />}
                </span>
                <span className="font-display text-xs font-semibold mt-0.5 whitespace-nowrap">{shortName(c.name, chosen.map((x) => x.name))}</span>
              </span>
            ))}
          </div>}
          {precious.length > 0 && (
            <p className="text-sm text-wicket mt-2 flex gap-1.5"><AlertTriangle size={16} className="shrink-0 mt-0.5" aria-hidden />Includes {precious.length} valuable card{precious.length === 1 ? '' : 's'}: {precious.map((c) => `${c.name} (${c.rarity}, Lv ${c.level}${planned?.has(c.id) ? ', in your 14' : ''})`).join(', ')}.</p>
          )}
          {saving && after.xp > 0 && <p className="text-sm text-muted mt-1">{after.xp} XP stays saved on the card until higher levels open.</p>}
          {after.wasted > 0 && <p className="text-sm text-wicket mt-2">{after.wasted} XP will be wasted past the cap.</p>}
        </ConfirmSheet>
      )}
    </div>
  )
}

function showPaths() {
  const title = document.getElementById('path-title')
  title?.scrollIntoView({ block: 'start' })
  title?.focus({ preventScroll: true })
}

const same = (a: string[], b: string[]) => a.length === b.length && a.every((x) => b.includes(x))

/** Training XP: the balance, and how much of it this session spends. */
function XPPanel({ balance, max, used, next, nextLevel, winXP, onChange }: { balance: number; max: number; used: number; next: number | null; nextLevel: number; winXP: number; onChange: (xp: number) => void }) {
  const steps = sliderSteps(max)
  return (
    <Panel className="mb-4 !p-3 sm:!p-4">
      <div className="flex items-baseline justify-between gap-3">
        <h2 className="font-display text-lg font-bold uppercase">Training XP</h2>
        <p className="text-sm text-muted tabular"><b className="text-fg">{balance - used}</b> {used > 0 ? 'left after this' : 'to spend'}</p>
      </div>
      {balance === 0 ? (
        <p className="text-sm text-muted mt-1">Win a match to earn {winXP} training XP.</p>
      ) : max === 0 ? (
        <p className="text-sm text-muted mt-1">The cards you chose already take this player to max level.</p>
      ) : (
        <>
          <div className="flex items-center gap-3 mt-1">
            <input
              type="range"
              aria-label="Training XP to spend"
              aria-valuetext={`${used} XP`}
              min={0}
              max={steps}
              value={used === max ? steps : Math.min(steps, Math.round(used / 10))}
              onChange={(e) => onChange(stepXP(Number(e.target.value), max))}
              className="w-full min-h-11 accent-[var(--accent)] cursor-pointer"
            />
            <b className="font-display text-xl tabular whitespace-nowrap min-w-20 text-right">{used} XP</b>
          </div>
          <div className="grid grid-cols-2 sm:flex gap-2 mt-1">
            <Button variant="outline" disabled={next === null || next > max} onClick={() => next !== null && onChange(next)}>Next level</Button>
            <Button variant="outline" disabled={used === max} onClick={() => onChange(max)}>Use the most</Button>
          </div>
          {next !== null && next > max && <p className="text-xs text-muted mt-2">Lv {nextLevel} would take {next} training XP in total. You can still bank what you have.</p>}
        </>
      )}
    </Panel>
  )
}

function QuickPick({ title, sub, active, onClick }: { title: string; sub: string; active: boolean; onClick: () => void }) {
  return (
    <button
      type="button"
      aria-pressed={active}
      onClick={onClick}
      className={cn(
        'flex items-center gap-2 min-h-12 rounded-xl border px-3 py-1.5 text-left cursor-pointer transition-colors',
        active ? 'border-cta bg-cta/15' : 'border-border bg-card/70 hover:bg-black/5 dark:hover:bg-white/10',
      )}
    >
      <Wand2 size={18} className="text-cta shrink-0" aria-hidden />
      <span className="leading-tight">
        <span className="block font-semibold text-sm whitespace-nowrap">{title}</span>
        <span className="block text-xs text-muted whitespace-nowrap">{sub}</span>
      </span>
    </button>
  )
}

/** Levels 1..cap as pips: held (solid), gained by this session (green), still to come. */
function LevelTrack({ cap, level, to }: { cap: number; level: number; to: number }) {
  return (
    <div className="flex items-center gap-0.5 mt-2" aria-label={`Level ${level} of ${cap}${to > level ? `, rising to ${to}` : ''}`} role="img">
      {Array.from({ length: cap }, (_, i) => i + 1).map((l) => (
        <span
          key={l}
          className={cn(
            'h-2 flex-1 rounded-full transition-colors duration-300',
            l <= level ? 'bg-cta' : l <= to ? 'bg-success' : 'bg-black/10 dark:bg-white/10',
          )}
        />
      ))}
      <span className="ml-1.5 text-xs font-bold tabular whitespace-nowrap">Lv {to > level ? <span className="text-success">{to}</span> : level}/{cap}</span>
    </div>
  )
}

/** XP inside the current level: what's held and, if this session stays in the level, what it adds. */
function XPBar({ t, gain, after }: { t: Card; gain: number; after: ReturnType<typeof applyXP> }) {
  const toNext = t.xpToNext ?? after.toNext
  const sameLevel = after.level === t.level
  const held = sameLevel ? (t.xp / toNext) * 100 : 0
  const added = sameLevel ? (gain / toNext) * 100 : after.level >= after.cap ? 100 : (after.xp / after.toNext) * 100
  return (
    <div className="mt-2 h-2.5 rounded-full bg-black/10 dark:bg-white/10 overflow-hidden flex" role="progressbar" aria-label="Experience toward the next level" aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.min(100, Math.round(held + added))}>
      <span className="h-full bg-cta transition-[width] duration-300" style={{ width: `${Math.min(100, held)}%` }} />
      <span className="h-full bg-success transition-[width] duration-300" style={{ width: `${Math.min(100 - held, added)}%` }} />
    </div>
  )
}

function FodderGrid({ title, note, cards, planned, t, prog, sac, full, onToggle }: {
  title?: string; note?: string; cards: Card[]; planned?: Set<string>; t: Card; prog?: Progression; sac: string[]; full: boolean; onToggle: (c: Card) => void
}) {
  if (!cards.length) {
    return title ? <EmptyState title="No spare cards" body="Win matches to earn more cards to train with." /> : null
  }
  return (
    <div>
      {title && (
        <div className="flex flex-wrap items-baseline justify-between gap-x-3 mb-2">
          <h2 className="font-display text-lg font-bold uppercase">{title} <span className="text-muted text-sm">{note}</span></h2>
          {prog && (
            <p className="text-xs text-muted">
              <span className="text-success font-semibold"><ArrowUp size={11} className="inline -mt-0.5" aria-hidden />{ROLE_LABEL[t.role]}s ×{prog.sacrificeXP.affinity[t.role][t.role]}</span>
              {' · '}<span className="text-wicket/80 font-semibold"><ArrowDown size={11} className="inline -mt-0.5" aria-hidden />other skills ×{prog.sacrificeXP.affinity[t.role][t.role === 'BAT' ? 'BOWL' : 'BAT']}</span>
            </p>
          )}
        </div>
      )}
      <div className="grid grid-cols-4 sm:grid-cols-5 xl:grid-cols-6 gap-x-2 gap-y-3">
        {cards.map((c) => {
          const on = sac.includes(c.id)
          const copy = c.playerId === t.playerId
          const fit = roleFit(c, t)
          return (
            <div key={c.id} className="flex flex-col items-center">
              <PlayerCard card={c} size="sm" className="w-full max-w-none" selected={on} disabled={!on && full} onClick={() => onToggle(c)} />
              <span
                title={copy ? 'Copy of the same player' : fit === 'same' ? 'Same role: bonus XP' : fit === 'off' ? 'Different skills: reduced XP' : 'Related role'}
                className={cn(
                  'mt-1 inline-flex items-center gap-0.5 rounded-full px-1.5 py-0.5 text-[11px] font-bold leading-none tabular whitespace-nowrap',
                  copy ? 'bg-cta text-cta-fg' : on ? 'bg-success/15 text-success' : fit === 'same' ? 'text-success' : fit === 'off' ? 'text-wicket/80' : 'text-muted',
                )}
              >
                {!copy && fit === 'same' && <ArrowUp size={11} aria-hidden />}
                {!copy && fit === 'off' && <ArrowDown size={11} aria-hidden />}
                +{sacXP(c, t, prog)}{copy ? ' · copy' : ''}
              </span>
              {planned?.has(c.id) && <span className="mt-0.5 text-[11px] font-semibold leading-tight">In your 14</span>}
            </div>
          )
        })}
      </div>
    </div>
  )
}
