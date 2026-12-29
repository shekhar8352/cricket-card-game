import { useRef } from 'react'
import { PlayerAvatar } from '../card/PlayerAvatar'
import { Panel } from '../ui/chrome'
import { shortName } from '../../lib/cardStats'
import { ROLE_LABEL } from '../../lib/labels'
import { places } from '../../lib/season'
import type { PlayerCard as Card } from '../../types/engine'

/** The 14 places by rarity, with the chosen cards in them. Tapping a card takes it out. */
export function SquadPlaces({ chosen, keep, onRemove }: { chosen: Card[]; keep: string[]; onRemove: (c: Card) => void }) {
  const sheet = useRef<HTMLDivElement>(null)
  const names = chosen.map((c) => c.name)

  function remove(c: Card) {
    onRemove(c)
    // The last card in a row leaves an empty place, which can't hold the focus.
    requestAnimationFrame(() => document.activeElement === document.body && sheet.current?.focus({ preventScroll: true }))
  }

  return (
    <Panel className="!p-3 sm:!p-4">
      <div ref={sheet} tabIndex={-1} role="group" aria-label="Your 14" className="grid grid-cols-6 lg:grid-cols-14 gap-x-1 gap-y-3 focus:outline-none">
        {places(chosen).rarities.map((p, i) => [
          <div key={p.rarity} style={{ gridColumn: `span ${p.total}` }} className="min-w-0">
            <h3 className="font-display font-bold leading-tight">
              {p.rarity} <span className="tabular font-sans text-sm font-normal text-muted">{p.cards.length} of {p.total}</span>
            </h3>
            <div className="mt-1 grid" style={{ gridTemplateColumns: `repeat(${p.total}, minmax(0, 1fr))` }}>
              {Array.from({ length: p.total }, (_, n) => {
                const c = p.cards[n]
                if (!c) return <span key={n} className="mx-auto mt-1 h-11 w-11 rounded-full border-2 border-dashed border-border" aria-hidden />
                return (
                  <button
                    key={n}
                    type="button"
                    onClick={() => remove(c)}
                    aria-label={`Take out ${c.name}, ${c.rarity} ${ROLE_LABEL[c.role].toLowerCase()}${c.fullyTrained ? ', Fully Trained' : ''}${keep.includes(c.id) ? ', stays trained' : ''}`}
                    className="flex min-w-0 flex-col items-center rounded-lg py-1 cursor-pointer hover:bg-black/5 dark:hover:bg-white/10 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent"
                  >
                    <span className="relative">
                      <PlayerAvatar name={c.name} rarity={c.rarity} />
                      {keep.includes(c.id) && <span className="absolute -bottom-1 left-1/2 -translate-x-1/2 whitespace-nowrap rounded-full bg-cta px-1.5 text-[11px] font-bold leading-4 text-cta-fg">Lv {c.level}</span>}
                    </span>
                    <span className="mt-1 w-full truncate text-center font-display text-xs font-semibold">{shortName(c.name, names)}</span>
                  </button>
                )
              })}
            </div>
          </div>,
          i === 0 && (
            <p key="help" className="col-span-4 self-center pl-2 text-sm text-muted lg:order-first lg:col-span-14 lg:pl-0">
              A lower rarity can fill a higher place. Tap a card to take it out.
            </p>
          ),
        ])}
      </div>
    </Panel>
  )
}
