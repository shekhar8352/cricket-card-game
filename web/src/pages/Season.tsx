import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import { ArrowLeft, Wand2 } from 'lucide-react'
import { api, ApiError } from '../api/client'
import { CardDetail } from '../components/card/CardDetail'
import { PlayerCard } from '../components/card/PlayerCard'
import { CardPicker } from '../components/season/CardPicker'
import { GoalTrack, GoalWeeks } from '../components/season/GoalList'
import { LegendChoice } from '../components/season/LegendChoice'
import { LossList } from '../components/season/LossList'
import { CHOICE_KEY, clearDraft, draftFor, loadChoice, saveDraft } from '../components/season/seasonChoice'
import { ClaimNotice } from '../components/season/SeasonPanel'
import { SquadPlaces } from '../components/season/SquadPlaces'
import { useStepHeading } from '../components/season/useStepHeading'
import { Button } from '../components/ui/button'
import { Choice, EmptyState, PageHeader, Panel, controlClass } from '../components/ui/chrome'
import { cn } from '../lib/cn'
import { goalsLine } from '../lib/goals'
import { byWorth, check, day, lost, moment, places, SQUAD_SIZE, STAYS, stayTrained, stillOwned, toggled, unfilledStays, weekday, whyNot, type Picks } from '../lib/season'
import { PLACEMENTS, resetText } from '../lib/trophies'
import type { GoalCount, PlayerCard as Card, Role, SeasonChoice, SeasonOutcome, SeasonView } from '../types/engine'

const some = (n: number, what: string) => `${n.toLocaleString()} ${what}${n === 1 ? '' : 's'}`

export function SeasonPage() {
  const qc = useQueryClient()
  const [params] = useSearchParams()
  const q = useQuery({ queryKey: CHOICE_KEY, queryFn: loadChoice })
  const [done, setDone] = useState<{ season: number; outcome: SeasonOutcome; ready: boolean } | null>(null)
  const [later, setLater] = useState(false) // the legend can wait
  const [choosing, setChoosing] = useState(false) // a legend is being saved, or the new card shown

  /** The 14 are saved. A legend can only be chosen after that, so what comes next has to be asked. */
  async function saved(season: number, outcome: SeasonOutcome) {
    setDone({ season, outcome, ready: false })
    await qc.invalidateQueries({ queryKey: CHOICE_KEY })
    setDone({ season, outcome, ready: true })
  }

  if (done && !done.ready) return <p className="text-muted" role="status">Your 14 are saved. Loading your season…</p>
  if (q.isError && !q.data) {
    return <EmptyState title="Couldn't load your season" body={q.error.message} action={<Button onClick={() => q.refetch()}>Try again</Button>} />
  }
  if (!q.data) return <p className="text-muted">Loading your season…</p>

  const { view, cards } = q.data
  const { now, next, owes, toClaim = [] } = view
  const planning = !done && !owes && !!next && params.has('plan')
  if (choosing || (toClaim.length > 0 && !later && !planning)) {
    return <LegendChoice claims={toClaim} onConfirm={() => setChoosing(true)} onLeave={() => { setChoosing(false); setLater(true) }} />
  }
  if (done) return <Done season={done.season} outcome={done.outcome} />
  if (owes && now) return <Choose key={now.number} season={now.number} view={view} cards={cards} onDone={(outcome) => saved(now.number, outcome)} />
  if (next && (planning || !now)) return <Choose key={next.number} season={next.number} startsAt={next.startsAt} view={view} cards={cards} />
  if (now && view.goals) return <Goals now={now} count={view.goals} view={view} onChoose={() => setLater(false)} />
  return <EmptyState title="No season yet" body="Once the first season has a date, you can plan here which 14 cards to keep." />
}

/** The season being played: its goals, and the retired legends they can earn. */
function Goals({ now, count, view, onChoose }: { now: NonNullable<SeasonView['now']>; count: GoalCount; view: SeasonView; onChoose: () => void }) {
  const nav = useNavigate()
  const [detail, setDetail] = useState<Card | null>(null)
  const { done, need, total } = count
  const when = `when Season ${now.number + 1} starts, after you've picked your 14`
  return (
    <div className="space-y-8">
      <PageHeader
        title={`Season ${now.number} goals`}
        lede={`Week ${now.week} of ${view.weeks.length}. The season ends on ${weekday(now.end)}. Only ranked wins count, placement matches included.`}
        action={view.next && <Button variant="outline" onClick={() => nav('/season?plan')}>Plan your 14</Button>}
      />

      {!!view.claims?.length && <ClaimNotice claims={view.claims} onChoose={onChoose} />}

      <Panel>
        <h2 className="font-display text-3xl font-bold leading-none tabular">{goalsLine(count)}</h2>
        <p className="mt-1 mb-4 text-muted">
          {done < need
            ? `Finish any ${need} of the season's ${total} goals to choose a retired legend.`
            : done < total
              ? `You choose it ${when}. ${total - done} more for a gold mark on your profile.`
              : `You choose your retired legend ${when}. Your profile has a gold mark for this season.`}
        </p>
        <GoalTrack count={count} />
      </Panel>

      <section>
        <h2 className="font-display text-xl sm:text-2xl font-bold uppercase">Retired legends this season</h2>
        <p className="mb-3 text-sm text-muted">You choose one of the three. They can't be won in any other way.</p>
        <div className="felt-tray flex gap-3 overflow-x-auto pb-3">
          {view.legends.map((c) => <PlayerCard key={c.id} card={c} className="shrink-0" onClick={() => setDetail(c)} />)}
        </div>
      </section>

      <section>
        <h2 className="mb-3 font-display text-xl sm:text-2xl font-bold uppercase">Goals</h2>
        <GoalWeeks weeks={view.weeks} />
      </section>
      <CardDetail card={detail} open={!!detail} onOpenChange={(open) => { if (!open) setDetail(null) }} readOnly />
    </div>
  )
}

type Review = { choice: SeasonChoice; cards: Card[]; gone: Card[]; outcome: SeasonOutcome }

/** Picking the 14. With `startsAt` the season hasn't started, so it is only a preview. */
function Choose({ season, startsAt, view, cards, onDone }: { season: number; startsAt?: string; view: SeasonView; cards: Card[]; onDone?: (o: SeasonOutcome) => void }) {
  const qc = useQueryClient()
  const suggested: Picks = { cards: view.suggestion?.cardIds ?? [], keep: view.suggestion?.keepIds ?? [] }
  const [mine, setMine] = useState<Picks | null>(() => draftFor(season, cards))
  const [role, setRole] = useState<Role | ''>('')
  const [review, setReview] = useState<Review | null>(null)
  const [busy, setBusy] = useState(false)
  const [refusal, setRefusal] = useState('')
  const back = useRef(false)

  const all = mine ?? suggested // with the places of cards that were taken out, in case they come back
  const picks = stillOwned(all, cards)
  const sorted = useMemo(() => cards.slice().sort(byWorth), [cards])
  const chosen = sorted.filter((c) => picks.cards.includes(c.id))
  const shown = useMemo(() => (role ? sorted.filter((c) => c.role === role) : sorted), [sorted, role])
  const problem = check(cards, chosen)
  const unfilled = unfilledStays(chosen, picks.keep, view.barred)
  const goneCount = cards.length - chosen.length
  const isSuggestion = view.suggestion !== null && sameIds(picks.cards, suggested.cards) && sameIds(picks.keep, suggested.keep)

  useEffect(() => {
    if (!review && back.current) document.getElementById('review-14')?.focus()
    back.current = !!review
  }, [review])

  function pick(next: Picks) {
    saveDraft(season, next)
    setMine(next)
    setRefusal('')
  }
  function toggle(c: Card) {
    if (picks.cards.includes(c.id) || !whyNot(c, chosen)) pick(toggled(all, c.id))
  }

  /** The page is out of date, or a rule is broken: back to the picks, with the server's reason. */
  async function refused(e: unknown) {
    const status = e instanceof ApiError ? e.status : 0
    if (status === 409 || status === 400) {
      setReview(null)
      await qc.invalidateQueries({ queryKey: CHOICE_KEY })
    }
    // Trying again is safe even if the first answer got lost: a season can only be started once.
    setRefusal(status ? (e as Error).message : "Couldn't reach the server. Check your connection and try again")
  }

  async function openReview() {
    setBusy(true)
    pick(all) // from here on the picks are the player's, even if the suggestion changes
    const gone = lost(cards, chosen)
    const choice = { season, cardIds: picks.cards, keepIds: picks.keep, loseIds: gone.map((c) => c.id), auto: isSuggestion }
    try {
      // The lists are fixed here: what is confirmed is exactly what was shown.
      setReview({ choice, cards: chosen, gone, outcome: await api.previewSeason(choice) })
    } catch (e) {
      await refused(e)
    } finally {
      setBusy(false)
    }
  }

  async function confirm() {
    if (!review) return
    setBusy(true)
    setRefusal('')
    try {
      const outcome = await api.chooseSquad(review.choice)
      clearDraft()
      onDone?.(outcome)
      for (const key of [['cards'], ['me'], ['squad']]) qc.invalidateQueries({ queryKey: key })
    } catch (e) {
      await refused(e)
    } finally {
      setBusy(false)
    }
  }

  if (review) return <ReviewStep season={season} review={review} view={view} busy={busy} error={refusal} onBack={() => { setRefusal(''); setReview(null) }} onConfirm={confirm} />

  return (
    <div className="pb-36 md:pb-28">
      {startsAt && view.now && (
        <Link to="/season" className="inline-flex items-center gap-1 min-h-10 -ml-1 px-1 text-sm font-semibold text-accent">
          <ArrowLeft size={16} aria-hidden /> Season {view.now.number} goals
        </Link>
      )}
      <PageHeader
        title="Choose your 14"
        lede={
          <>
            {startsAt ? `Season ${season} starts on ${moment(startsAt)}.` : `Season ${season} has started.`} You keep up to 14 cards, and the rest are lost for good. Two of the 14 stay trained, and the others go back to level 1.
            {startsAt && ' This is a preview, so nothing is saved.'}
          </>
        }
        action={view.suggestion && (
          // Always there, so the page doesn't jump at the first change.
          <Button variant="outline" className="disabled:opacity-100 disabled:text-muted" disabled={isSuggestion} onClick={() => pick(suggested)}>
            <Wand2 size={16} aria-hidden /> {isSuggestion ? 'Picked for you' : 'Pick for me'}
          </Button>
        )}
      />
      {!view.suggestion && (
        <p className="mb-4 rounded-xl border border-border bg-card px-4 py-3">Your cards can't make a team of seven within these limits yet. When the season starts you get level 1 Bronze cards for the missing places.</p>
      )}

      {view.trophies && resetText(view.trophies, season) && <p className="mb-4 font-semibold tabular">{resetText(view.trophies, season)}</p>}

      <SquadPlaces chosen={chosen} keep={picks.keep} onRemove={toggle} />

      <section className="mt-5">
        <h2 className="font-display text-xl sm:text-2xl font-bold uppercase">Stay trained</h2>
        <p className="text-sm text-muted">These two keep their level, XP and training path. A card can't stay trained two seasons in a row.</p>
        <div className="mt-2 grid sm:grid-cols-2 gap-3">
          {STAYS.map(({ one, roles }) => {
            const able = chosen.filter((c) => roles.includes(c.role)).sort((a, b) => b.overall - a.overall)
            const now = able.find((c) => picks.keep.includes(c.id))
            return (
              <label key={one} className="block min-w-0">
                <span className="font-medium">{one[0].toUpperCase() + one.slice(1)}</span>
                <select
                  value={now?.id ?? ''}
                  onChange={(e) => pick(stayTrained(all, cards, roles, e.target.value))}
                  className={cn(controlClass, 'mt-1 w-full cursor-pointer')}
                >
                  <option value="">No one</option>
                  {able.map((c) => (
                    <option key={c.id} value={c.id} disabled={view.barred.includes(c.id)}>
                      {c.name}, level {c.level}, rated {c.overall}{view.barred.includes(c.id) ? ' (stayed trained last season)' : ''}
                    </option>
                  ))}
                </select>
              </label>
            )
          })}
        </div>
      </section>

      <section className="mt-6">
        <h2 className="font-display text-xl sm:text-2xl font-bold uppercase">Your cards</h2>
        <div className="sticky top-14 sm:top-16 z-10 -mx-3 sm:-mx-4 px-3 sm:px-4 pt-2 pb-1 bg-bg">
          <div className="chip-row" role="group" aria-label="Role">
            <Choice pressed={role === ''} onClick={() => setRole('')}>All <Count n={chosen.length} of={SQUAD_SIZE} /></Choice>
            {places(chosen).roles.map((r) => (
              <Choice key={r.role} pressed={role === r.role} onClick={() => setRole(r.role)}>{PLURAL[r.role]} <Count n={r.filled} of={r.total} /></Choice>
            ))}
          </div>
          <p className="mt-1 text-right text-sm text-muted">Rating after the reset</p>
        </div>
        {shown.length > 0
          ? <CardPicker key={role} cards={shown} chosen={chosen} keep={picks.keep} onToggle={toggle} />
          : <p className="py-6 text-center text-muted">You have no cards here.</p>}
      </section>

      <ActionBar>
        {refusal && <p className="w-full text-sm font-semibold text-wicket" role="alert">{refusal}</p>}
        {unfilled.length > 0 && <p className="w-full text-sm font-semibold text-wicket">{noneStays(unfilled)}</p>}
        <div className="min-w-0 flex-1 leading-tight">
          <p className="font-display text-lg font-bold">{chosen.length} of {SQUAD_SIZE} chosen</p>
          <p className="text-sm text-muted">{problem ?? (goneCount ? `${some(goneCount, 'card')} will be lost` : 'You keep every card')}</p>
        </div>
        {startsAt
          ? <p className="shrink-0 font-semibold">Opens on {day(startsAt)}</p>
          : <Button id="review-14" className="shrink-0" disabled={!!problem || busy} onClick={openReview}>{goneCount ? "Review what you'll lose" : 'Review my cards'}</Button>}
      </ActionBar>
    </div>
  )
}

const noneStays = (places: string[]) => `No ${places.join(' and no ')} stays trained`

const PLURAL: Record<Role, string> = { BAT: 'Batters', WK: 'Keepers', AR: 'All-rounders', BOWL: 'Bowlers' }
const sameIds = (a: string[], b: string[]) => a.length === b.length && a.every((id) => b.includes(id))

function Count({ n, of }: { n: number; of: number }) {
  // `relative` keeps the hidden word inside the row that scrolls sideways.
  return <span className="relative tabular text-sm font-normal">{n}<span aria-hidden>/</span><span className="sr-only"> of </span>{of}</span>
}

/** Stays above the menu on phones, and at the foot of the page on wider screens. */
function ActionBar({ children }: { children: ReactNode }) {
  return (
    <div className="fixed bottom-[calc(3.5rem+env(safe-area-inset-bottom))] md:bottom-0 inset-x-0 md:left-60 z-30 bg-card border-t border-border">
      <div className="max-w-6xl mx-auto flex flex-wrap items-center gap-x-3 gap-y-2 px-3 sm:px-4 py-2 sm:py-3">{children}</div>
    </div>
  )
}

function ReviewStep({ season, review, view, busy, error, onBack, onConfirm }: { season: number; review: Review; view: SeasonView; busy: boolean; error: string; onBack: () => void; onConfirm: () => void }) {
  const { choice, cards, gone, outcome } = review
  const [agreed, setAgreed] = useState(false)
  const heading = useStepHeading()
  const stay = cards.filter((c) => choice.keepIds.includes(c.id))
  const others = cards.filter((c) => !choice.keepIds.includes(c.id))
  const unfilled = unfilledStays(cards, choice.keepIds, view.barred)
  const trophies = resetText({ before: outcome.trophiesBefore, after: outcome.trophiesAfter }, season)
  return (
    <div className="pb-44 md:pb-24">
      <button type="button" disabled={busy} onClick={onBack} className="inline-flex items-center gap-1 min-h-10 -ml-1 px-1 text-sm font-semibold text-accent cursor-pointer">
        <ArrowLeft size={16} aria-hidden /> Change my 14
      </button>
      <h1 {...heading}>{gone.length ? "What you'll lose" : 'You keep every card'}</h1>

      <Panel className="mt-3 space-y-2">
        {gone.length > 0 && <p><b>{some(gone.length, 'card')}</b> will be lost for good. Every one is listed below.</p>}
        {outcome.xpDropped > 0 && <p><b>{outcome.xpDropped.toLocaleString()} training XP</b> you haven't spent will {gone.length > 0 ? 'be lost too' : 'be lost'}.</p>}
        <p>
          {stay.length > 0 && <><b>{stay.map((c) => `${c.name} (level ${c.level})`).join(' and ')}</b> {stay.length === 1 ? 'stays' : 'stay'} trained. </>}
          {some(outcome.reset, 'card')} {outcome.reset === 1 ? 'goes' : 'go'} back to level 1: {others.map((c) => c.name).join(', ')}.
        </p>
        {unfilled.length > 0 && <p className="font-semibold text-wicket">{noneStays(unfilled)}. Tap “Change my 14” to choose one.</p>}
        {outcome.credit > 0 && (
          <p>You get <b>{outcome.credit.toLocaleString()} training XP</b> to start Season {season}. That is {view.creditShare}% of the XP in the cards that are lost or go back to level 1, up to {view.creditMax.toLocaleString()}.</p>
        )}
        {trophies && <p className="tabular">{trophies}</p>}
        {(gone.length > 0 || outcome.xpDropped > 0) && (
          <p><Link to="/training" className="font-semibold text-accent underline underline-offset-2">Use spare cards and XP first</Link></p>
        )}
      </Panel>

      {gone.length > 0 && <div className="mt-6"><LossList cards={gone} /></div>}

      <ActionBar>
        {error && <p className="w-full text-sm font-semibold text-wicket" role="alert">{error}</p>}
        <div className="min-w-0 flex-1 basis-60">
          {gone.length > 0 && (
            <label className="flex min-h-11 items-center gap-3 cursor-pointer">
              <input type="checkbox" checked={agreed} disabled={busy} onChange={(e) => setAgreed(e.target.checked)} className="h-5 w-5 shrink-0 accent-[var(--accent)] cursor-pointer" />
              I understand these cards are lost for good
            </label>
          )}
        </div>
        <Button variant={gone.length ? 'danger' : 'primary'} className="max-sm:w-full shrink-0" disabled={busy || (gone.length > 0 && !agreed)} onClick={onConfirm}>{busy ? 'Saving…' : 'Confirm my 14'}</Button>
      </ActionBar>
    </div>
  )
}

function Done({ season, outcome }: { season: number; outcome: SeasonOutcome }) {
  const nav = useNavigate()
  const heading = useStepHeading()
  return (
    <div>
      <h1 {...heading}>You're ready for Season {season}</h1>
      <Panel className="mt-3 space-y-2 max-w-2xl">
        <p>{some(outcome.kept, 'card')} stayed trained and {some(outcome.reset, 'card')} went back to level 1.{outcome.lost > 0 && ` ${some(outcome.lost, 'card')} ${outcome.lost === 1 ? 'was' : 'were'} lost.`}</p>
        {outcome.credit > 0 && <p>You have <b>{outcome.credit.toLocaleString()} training XP</b> to spend.</p>}
        <p>You start on <b>{outcome.trophiesAfter.toLocaleString()} trophies</b>. Your next {PLACEMENTS} ranked matches are placement matches against bots, and they move you quickly towards your level.</p>
        <div className="flex flex-wrap gap-2 pt-2">
          <Button onClick={() => nav('/squad')}>Pick your team</Button>
          <Button variant="outline" onClick={() => nav('/training')}>Train your cards</Button>
        </div>
      </Panel>
    </div>
  )
}
