import { TrainedBadge } from './TrainedBadge'
import type { PlayerCard as Card, Rarity } from '../../types/engine'

/** Every card that will be lost, by name. Copies that are alike share a line. `cards` come highest rarity first. */
export function LossList({ cards }: { cards: Card[] }) {
  const groups = new Map<Rarity, Map<string, { card: Card; n: number }>>()
  for (const card of cards) {
    const lines = groups.get(card.rarity) ?? new Map<string, { card: Card; n: number }>()
    groups.set(card.rarity, lines)
    const key = `${card.playerId}-${card.level}-${!!card.fullyTrained}`
    lines.set(key, { card, n: (lines.get(key)?.n ?? 0) + 1 })
  }
  return (
    <div className="space-y-5">
      {[...groups].map(([rarity, lines]) => {
        const n = cards.filter((c) => c.rarity === rarity).length
        return (
          <section key={rarity}>
            <h3 className="font-display text-lg font-bold">{n} {rarity} card{n === 1 ? '' : 's'}</h3>
            <ul className="mt-1 grid sm:grid-cols-2 lg:grid-cols-3 gap-x-6">
              {[...lines].map(([key, { card, n: copies }]) => (
                <li key={key} className="flex items-baseline justify-between gap-3 border-b border-border py-1.5">
                  <span className="min-w-0">{card.name}{card.fullyTrained && <TrainedBadge />}{copies > 1 && <span className="text-sm text-muted">, {copies} copies</span>}</span>
                  <span className={card.level > 1 ? 'shrink-0 text-sm font-semibold' : 'shrink-0 text-sm text-muted'}>Level {card.level}</span>
                </li>
              ))}
            </ul>
          </section>
        )
      })}
    </div>
  )
}
