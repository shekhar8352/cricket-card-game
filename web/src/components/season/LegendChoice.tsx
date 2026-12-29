import { useEffect, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { useNavigate } from 'react-router-dom'
import { ArrowLeft } from 'lucide-react'
import { api, ApiError } from '../../api/client'
import { ROLE_LABEL } from '../../lib/labels'
import { countryName } from '../../lib/countries'
import type { LegendClaim, PlayerCard as Card } from '../../types/engine'
import { CardDetail } from '../card/CardDetail'
import { PlayerCard } from '../card/PlayerCard'
import { Button } from '../ui/button'
import { Panel } from '../ui/chrome'
import { CHOICE_KEY } from './seasonChoice'
import { useStepHeading } from './useStepHeading'

/**
 * Choosing the retired legends a player has earned, one season at a time. The
 * claims can empty before the answer to a choice arrives and while the new card is
 * being shown, so the season being chosen for is held here. `onConfirm` says that
 * this has to stay on the page, and `onLeave` ends it.
 */
export function LegendChoice({ claims, onConfirm, onLeave }: { claims: LegendClaim[]; onConfirm: () => void; onLeave: () => void }) {
  const qc = useQueryClient()
  const [claim, setClaim] = useState(claims[0])
  const [chosen, setChosen] = useState<number[]>([]) // seasons
  const [pick, setPick] = useState<Card | null>(null)
  const [card, setCard] = useState<Card | null>(null)
  const [busy, setBusy] = useState(false)
  const [refusal, setRefusal] = useState('')
  const [stale, setStale] = useState(false)
  const next = claims.find((c) => c.season !== claim.season && !chosen.includes(c.season))

  async function confirm() {
    if (!pick) return
    setBusy(true)
    setRefusal('')
    onConfirm()
    try {
      const got = await api.claimLegend(claim.season, pick.playerId)
      setChosen([...chosen, claim.season])
      setCard(got)
      for (const key of [CHOICE_KEY, ['cards'], ['me']]) qc.invalidateQueries({ queryKey: key })
    } catch (e) {
      const status = e instanceof ApiError ? e.status : 0
      setStale(status === 409) // chosen in another tab, or a new season has started
      // Trying again is safe even if the first answer got lost: a season pays one legend.
      setRefusal(status ? (e as Error).message : "Couldn't reach the server. Check your connection and try again")
    } finally {
      setBusy(false)
    }
  }

  async function leaveStale() {
    await Promise.all([CHOICE_KEY, ['cards'], ['me']].map((queryKey) => qc.invalidateQueries({ queryKey })))
    onLeave()
  }

  if (card) {
    return (
      <NewLegend
        key={card.id}
        card={card}
        next={next?.season}
        onNext={() => {
          if (!next) return onLeave()
          setClaim(next)
          setPick(null)
          setCard(null)
        }}
      />
    )
  }
  if (pick) {
    return (
      <Confirm
        card={pick}
        season={claim.season}
        owned={claim.owned.includes(pick.playerId)}
        busy={busy}
        error={refusal}
        onBack={() => { setRefusal(''); setPick(null) }}
        onConfirm={confirm}
        onStale={stale ? leaveStale : undefined}
      />
    )
  }
  return <Pick key={claim.season} claim={claim} onPick={setPick} onLater={onLeave} />
}

function Pick({ claim, onPick, onLater }: { claim: LegendClaim; onPick: (c: Card) => void; onLater: () => void }) {
  const heading = useStepHeading()
  const [detail, setDetail] = useState<Card | null>(null)
  return (
    <div>
      <h1 {...heading}>Choose your legend</h1>
      <p className="mt-1 max-w-2xl text-muted">You finished enough goals in Season {claim.season} to earn a retired legend. Choose one of these three. There’s no hurry: they wait here until you do.</p>
      <ul className="mt-5 grid gap-3 md:grid-cols-3 sm:gap-4">
        {claim.legends.map((c) => (
          <li key={c.playerId} className="flex gap-4 rounded-2xl border border-border bg-card p-4 md:flex-col md:items-center md:text-center">
            <PlayerCard card={c} className="w-32 shrink-0 md:w-44" onClick={() => setDetail(c)} />
            <div className="flex min-w-0 flex-1 flex-col md:w-full">
              <h2 className="font-display text-2xl font-bold leading-tight">{c.name}</h2>
              <p className="text-sm text-muted">{ROLE_LABEL[c.role]}, {countryName(c.country)}</p>
              {c.traits.length > 0 && <p className="text-sm text-muted">{c.traits.join(', ')}</p>}
              {claim.owned.includes(c.playerId) && <p className="mt-1 text-sm font-semibold">You have this one</p>}
              <div className="mt-auto grid gap-2 pt-3">
                <Button onClick={() => onPick(c)}>Choose<span className="sr-only"> {c.name}</span></Button>
                <Button variant="outline" onClick={() => setDetail(c)}>Details<span className="sr-only"> of {c.name}</span></Button>
              </div>
            </div>
          </li>
        ))}
      </ul>
      <Button variant="ghost" className="mt-4 max-md:w-full" onClick={onLater}>Choose later</Button>
      <CardDetail card={detail} open={!!detail} onOpenChange={(open) => { if (!open) setDetail(null) }} readOnly />
    </div>
  )
}

function Confirm({ card, season, owned, busy, error, onBack, onConfirm, onStale }: {
  card: Card; season: number; owned: boolean; busy: boolean; error: string; onBack: () => void; onConfirm: () => void; onStale?: () => void
}) {
  const heading = useStepHeading()
  return (
    <div>
      <button type="button" disabled={busy} onClick={onBack} className="inline-flex items-center gap-1 min-h-10 -ml-1 px-1 text-sm font-semibold text-accent cursor-pointer">
        <ArrowLeft size={16} aria-hidden /> Change my choice
      </button>
      <h1 {...heading}>Choose {card.name}?</h1>
      <Panel className="mt-3 flex max-w-3xl flex-col items-center gap-5 sm:flex-row sm:items-start">
        <PlayerCard card={card} className="shrink-0" />
        <div className="space-y-2">
          <p><b>This is final.</b> You get one retired legend for Season {season} and can’t swap it later.</p>
          <p>The card starts at level 1 and joins the ones you have now. You train it like any other Legend.</p>
          <p>It works like your other cards at a new season: keep it in your 14, or it’s lost.</p>
          {owned && <p className="font-semibold">You already have {card.name}. You can keep only one of them in your next 14.</p>}
          {error && <p className="font-semibold text-wicket" role="alert">{error}</p>}
          {onStale
            ? <Button className="max-sm:w-full" onClick={onStale}>Back to the season</Button>
            : <Button className="max-sm:w-full" disabled={busy} onClick={onConfirm}>{busy ? 'Saving…' : 'Confirm my legend'}</Button>}
        </div>
      </Panel>
    </div>
  )
}

/** Long enough to see the back of the card before it turns over. */
const TURN_AFTER_MS = 400

function NewLegend({ card, next, onNext }: { card: Card; next?: number; onNext: () => void }) {
  const nav = useNavigate()
  const heading = useStepHeading()
  const [turned, setTurned] = useState(false)
  useEffect(() => {
    const t = setTimeout(() => setTurned(true), TURN_AFTER_MS)
    return () => clearTimeout(t)
  }, [])
  return (
    <div>
      <h1 {...heading}>{card.name} is yours</h1>
      <div className="felt-tray mt-4 grid place-items-center py-8">
        <PlayerCard card={card} size="lg" hidden={!turned} placeholder="Retired legend" />
      </div>
      <div className="mt-4 flex flex-wrap gap-2">
        <Button className="max-sm:w-full" onClick={onNext}>{next ? `Choose your Season ${next} legend` : 'Continue'}</Button>
        <Button variant="outline" className="max-sm:w-full" onClick={() => nav(`/training?target=${card.id}`)}>Train this player</Button>
      </div>
    </div>
  )
}
