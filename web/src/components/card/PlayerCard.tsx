import { useEffect, useRef, useState } from 'react'
import { Check, Star } from 'lucide-react'
import { cn } from '../../lib/cn'
import { cardLabel, cardStats, nameSize, ROLE_SHORT, styleLines } from '../../lib/cardStats'
import { Flag } from './Flag'
import { pathName, pathShort } from '../../lib/paths'
import { formText, ratingBand } from '../../lib/ratings'
import { ActingFigure } from './ActingFigure'
import { useCardMotion } from './useCardMotion'
import type { PlayerCard as Card } from '../../types/engine'

const widths = {
  sm: 'w-[5.5rem]',
  md: 'w-44',
  lg: 'w-full max-w-[17rem]',
}

/*
 * The card is laid out on a 16em x 22.4em grid and the face's font size is
 * set from the card's own width (container query units), so every size is the
 * same design scaled. The small size drops the stat block to stay legible.
 * It reads as a printed card: a metal or foil frame per rarity, a picture let
 * into it, plain stock for the numbers and a ball's stitching for the rules.
 */
function Front({ card, size, status, play }: { card: Card; size: keyof typeof widths; status?: string; play: number }) {
  const compact = size === 'sm'
  const stats = cardStats(card)
  const name = compact ? card.name.split(' ').slice(-1)[0] : card.name
  const xpPct = Math.min(100, ((card.xp ?? 0) / (card.xpToNext || 80)) * 100)

  return (
    <span className={cn('game-card-face game-card-front pc', `rarity-${card.rarity}`, card.fullyTrained && 'is-trained')} aria-label={cardLabel(card)} role="img">
      {/* The picture, set into the card: the ground this rarity plays on, and the player. */}
      <span className={cn('pc-art', compact && 'pc-art-tall')} aria-hidden>
        <ActingFigure card={card} play={play} className={cn('absolute inset-x-0 bottom-[0.1em] w-full', compact ? 'h-[12.6em]' : 'h-[11em]')} />
      </span>

      {/* Fully Trained: a gold edge (.is-trained) and this star, on the corner of the picture */}
      {card.fullyTrained && (
        <span className={cn('pc-medal', compact ? 'top-[13em] h-[3.2em] w-[3.2em]' : 'top-[9.1em] h-[2.4em] w-[2.4em]')} title="Fully Trained" aria-hidden>
          <Star className="h-[62%] w-[62%]" fill="currentColor" strokeWidth={1.5} />
        </span>
      )}

      {/* Training path: in the corner of the picture that is always sky. Small cards have it in the rail. */}
      {!compact && pathName(card.path) && (
        <span className="pc-path absolute left-[5.15em] top-[1em] z-10 px-[0.4em] text-[1.05em]" title={`${pathName(card.path)} path`} aria-hidden>
          {pathName(card.path).replace('Matchup: ', 'vs ')}
        </span>
      )}

      {/* Retired legend: a gold plate on the foot of the picture. Small cards have room for one word. */}
      {card.retired && (
        <span className={cn('pc-retired', compact ? 'left-1/2 bottom-[2.6em] text-[1.8em]' : 'left-[10.1em] top-[10.7em] text-[1em]')} aria-hidden>
          {compact ? 'Retired' : 'Retired legend'}
        </span>
      )}

      {/* left rail: rating, role, flag */}
      <span className="absolute left-[0.6em] w-[4em] top-[1.1em] z-10 flex flex-col items-center gap-[0.25em]" aria-hidden>
        <span className="font-display font-bold tabular leading-[0.85] text-[3.7em]">{card.overall}</span>
        <span className="font-display font-bold tracking-wide text-[1.35em] leading-none">{ROLE_SHORT[card.role]}</span>
        <span className="pc-seam w-[2.7em]" />
        <Flag code={card.country} className="w-[2.6em] h-[1.73em] rounded-[0.2em] shadow-[0_0.1em_0.3em_rgba(0,0,0,0.35)]" />
        {compact && pathShort(card.path) && (
          <span className="pc-path mt-[0.2em] px-[0.25em] text-[1.6em]" title={`${pathName(card.path)} path`}>{pathShort(card.path)}</span>
        )}
        {compact && card.form && (
          <span
            className="mt-[0.3em] rounded-[0.35em] px-[0.35em] py-[0.25em] text-center font-display font-bold tabular leading-none text-white text-[1.9em] shadow-[0_0.1em_0.3em_rgba(0,0,0,0.3)]"
            style={{ background: ratingBand(card.form.avg).bg }}
            title={formText(card.form)}
          >
            {card.form.avg.toFixed(1)}
          </span>
        )}
        {!compact && (
          <>
            <span className="pc-seam w-[2.7em]" />
            {styleLines(card).map((line) => <span key={line} className="font-bold text-[0.95em] leading-none">{line}</span>)}
          </>
        )}
      </span>

      {/* name */}
      <span className={cn('absolute inset-x-[0.8em] z-10 text-center', compact ? 'bottom-[1.5em]' : 'top-[12.1em]')} aria-hidden>
        <span className="pc-name block font-display font-bold uppercase truncate leading-[1.15]" style={{ fontSize: `${nameSize(name, compact ? 2.5 : 1.75)}em` }}>
          {name}
        </span>
      </span>

      {/* stats, on plain stock under a seam */}
      {!compact && (
        <span className="pc-stock absolute inset-x-[0.75em] top-[14.25em] z-10 grid grid-cols-2 px-[0.6em] pt-[0.75em] pb-[0.25em]" aria-hidden>
          <span className="pc-seam absolute inset-x-[0.5em] top-[0.1em]" />
          {[stats.slice(0, 3), stats.slice(3)].map((col, i) => (
            <span key={i} className={cn('flex flex-col gap-[0.2em]', i === 0 ? 'pr-[0.7em] border-r pc-divider' : 'pl-[0.9em]')}>
              {col.map((st) => (
                <span key={st.key} className="flex items-baseline gap-[0.35em]" title={st.label}>
                  <span className={cn('font-display font-bold tabular text-[1.45em] leading-none w-[1.4em] text-right', st.value >= 85 && 'pc-hot')}>{st.value}</span>
                  <span className="font-bold text-[1.0em] leading-none tracking-wide opacity-80">{st.key}</span>
                </span>
              ))}
            </span>
          ))}
        </span>
      )}

      {/* footer */}
      {!compact && (
        <span className={cn('absolute z-10 flex items-center gap-[0.4em] text-[0.85em] font-bold', card.fullyTrained ? 'inset-x-[1.3em] bottom-[0.95em]' : 'inset-x-[0.9em] bottom-[0.45em]')} aria-hidden>
          <span className="pc-chip shrink-0">LV {card.level}</span>
          {/* Average match rating */}
          {card.form && (
            <span className="shrink-0 rounded-[0.5em] px-[0.45em] py-[0.15em] tabular text-white" style={{ background: ratingBand(card.form.avg).bg }} title={formText(card.form)}>
              {card.form.avg.toFixed(1)}
            </span>
          )}
          {card.traits?.length > 0 ? (
            <span className="pc-chip ml-auto truncate" title={card.traits.join(', ')}>★ {card.traits[0]}{card.traits.length > 1 ? ` +${card.traits.length - 1}` : ''}</span>
          ) : (
            <span className="ml-auto opacity-75">{card.rarity}</span>
          )}
        </span>
      )}
      {size === 'lg' && (
        <span className="absolute left-0 right-0 bottom-0 h-[0.35em] z-10 bg-black/20" role="progressbar" aria-label="Experience toward next level" aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(xpPct)}>
          <span className="block h-full bg-cta" style={{ width: `${xpPct}%` }} />
        </span>
      )}
      {status && (
        <span className={cn(
          'absolute z-20 truncate rounded-[0.4em] bg-cta px-[0.6em] py-[0.15em] text-center font-bold text-cta-fg shadow-[0_0.1em_0.3em_rgba(0,0,0,0.35)]',
          compact ? 'right-[0.6em] top-[0.6em] text-[1.9em]' : 'right-[0.8em] top-[0.8em] text-[1.1em]',
        )}>{status}</span>
      )}
    </span>
  )
}

/** As long as card-turn in index.css. */
const TURN_MS = 620
/** The details panel is in place by then. */
const OPEN_MS = 250

export function PlayerCard({
  card, size = 'md', selected, disabled, hidden, placeholder = 'Empty', status, onClick, className, opening,
}: {
  card?: Card
  size?: keyof typeof widths
  selected?: boolean
  disabled?: boolean
  hidden?: boolean
  placeholder?: string
  status?: string
  onClick?: () => void
  className?: string
  /** This card has just been opened to look at: its player acts straight away. */
  opening?: boolean
}) {
  const { play, act, handlers } = useCardMotion(!!card && !hidden && !disabled)
  const [flip] = useState(Boolean(hidden && card))
  // Turned face up: once it has landed, its player acts.
  const id = card?.id
  const wasHidden = useRef(Boolean(hidden))
  useEffect(() => {
    if (id && !hidden && (wasHidden.current || opening)) act(wasHidden.current ? TURN_MS : OPEN_MS)
    wasHidden.current = Boolean(hidden)
  }, [id, hidden, opening, act])
  const back = (
    <span className={cn('game-card-face', card ? 'game-card-back' : 'game-card-slot')}>
      {card ? <span className="game-card-mark" aria-hidden>7</span> : <span className="font-display text-2xl leading-none" aria-hidden>+</span>}
      <span className="px-1 text-xs font-semibold">{placeholder}</span>
    </span>
  )

  const body = card && flip ? (
    <span className={cn('game-card-flip', !hidden && 'is-revealed')}>
      {back}
      <Front card={card} size={size} status={status} play={play} />
    </span>
  ) : card ? (
    <Front card={card} size={size} status={status} play={play} />
  ) : (
    back
  )

  const cls = cn(
    'game-card disabled:cursor-not-allowed disabled:opacity-50',
    onClick && 'cursor-pointer',
    widths[size],
    selected && 'is-selected',
    card && !hidden && card.rarity === 'Legend' && 'is-legend',
    className,
  )
  const inner = (
    <span className="game-card-lift">
      {body}
      {selected && !status && (
        <span className="absolute z-30 top-1.5 right-1.5 grid h-5 w-5 place-items-center rounded-full bg-cta text-cta-fg shadow" aria-hidden>
          <Check size={12} />
        </span>
      )}
    </span>
  )

  if (!onClick) return <div className={cls} {...handlers}>{inner}</div>
  return (
    <button type="button" onClick={onClick} disabled={disabled} aria-pressed={selected || undefined} className={cls} {...handlers}>
      {inner}
    </button>
  )
}
