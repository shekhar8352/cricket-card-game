import { useEffect, useLayoutEffect, useRef, useState, type KeyboardEvent } from 'react'
import { defaultRangeExtractor, useWindowVirtualizer } from '@tanstack/react-virtual'
import { Check } from 'lucide-react'
import { TrainedBadge } from './TrainedBadge'
import { PlayerAvatar } from '../card/PlayerAvatar'
import { cn } from '../../lib/cn'
import { ROLE_LABEL } from '../../lib/labels'
import { ratingAtLevelOne, whyNot } from '../../lib/season'
import type { PlayerCard as Card } from '../../types/engine'

const ROW = 72

/**
 * The player's cards as rows to pick from. Only the rows on screen are drawn, so
 * hundreds scroll smoothly. It is one tab stop: the arrow keys move through it.
 */
export function CardPicker({ cards, chosen, keep, onToggle }: { cards: Card[]; chosen: Card[]; keep: string[]; onToggle: (c: Card) => void }) {
  const list = useRef<HTMLDivElement>(null)
  const [top, setTop] = useState(0)
  const [current, setCurrent] = useState(0)
  const at = Math.min(current, cards.length - 1)
  const moved = useRef(false)
  const inside = new Set(chosen.map((c) => c.id))

  // Where the list starts on the page. What is above it can change height.
  useLayoutEffect(() => {
    const measure = () => list.current && setTop(Math.round(list.current.getBoundingClientRect().top + window.scrollY))
    measure()
    const resized = new ResizeObserver(measure)
    resized.observe(document.body)
    return () => resized.disconnect()
  }, [])
  // oxlint-disable-next-line react/incompatible-library -- about the React Compiler, which this app doesn't use
  const rows = useWindowVirtualizer({
    count: cards.length,
    estimateSize: () => ROW,
    overscan: 8,
    scrollMargin: top,
    // Clear of the page header and filters above, and of the bars below.
    scrollPaddingStart: 140,
    scrollPaddingEnd: 160,
    // The row that takes the focus is always there, even scrolled out of sight.
    rangeExtractor: (range) => [...new Set([...defaultRangeExtractor(range), Math.max(0, at)])].sort((a, b) => a - b),
  })

  useEffect(() => {
    if (moved.current) list.current?.querySelector<HTMLElement>(`[data-index="${at}"]`)?.focus({ preventScroll: true })
    moved.current = false
  }, [at])

  function onKeyDown(e: KeyboardEvent) {
    const to = { ArrowDown: at + 1, ArrowUp: at - 1, PageDown: at + 8, PageUp: at - 8, Home: 0, End: cards.length - 1 }[e.key]
    if (to !== undefined) {
      const next = Math.min(cards.length - 1, Math.max(0, to))
      moved.current = next !== at
      setCurrent(next)
      rows.scrollToIndex(next)
    } else if (e.key === ' ' || e.key === 'Enter') toggle(at)
    else return
    e.preventDefault()
  }
  function toggle(i: number) {
    const c = cards[i]
    setCurrent(i)
    if (inside.has(c.id) || !whyNot(c, chosen)) onToggle(c)
  }

  return (
    <div
      ref={list}
      role="listbox"
      aria-multiselectable
      aria-label="Your cards"
      onKeyDown={onKeyDown}
      className="relative overflow-hidden rounded-2xl border border-border bg-card"
      style={{ height: rows.getTotalSize() + 2 }}
    >
      {rows.getVirtualItems().map((row) => {
        const c = cards[row.index]
        const on = inside.has(c.id)
        const stays = on && keep.includes(c.id)
        const why = on ? null : whyNot(c, chosen)
        return (
          <div
            key={c.id}
            data-index={row.index}
            role="option"
            aria-selected={on}
            aria-disabled={!!why}
            aria-setsize={cards.length}
            aria-posinset={row.index + 1}
            tabIndex={row.index === at ? 0 : -1}
            onClick={() => toggle(row.index)}
            className={cn(
              'absolute inset-x-0 top-0 flex items-center gap-3 border-b border-border px-3 sm:px-4',
              'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-accent',
              on && 'bg-accent/10',
              why ? 'cursor-default' : 'cursor-pointer hover:bg-black/5 dark:hover:bg-white/5',
            )}
            style={{ height: ROW, transform: `translateY(${row.start - top}px)` }}
          >
            <span className={cn('grid h-6 w-6 shrink-0 place-items-center rounded-md border-2', on ? 'border-accent bg-accent text-white dark:text-accent-fg' : why ? 'border-dashed border-border' : 'border-muted')} aria-hidden>
              {on && <Check size={16} strokeWidth={3} />}
            </span>
            <span className={cn('shrink-0', why && 'opacity-50')}><PlayerAvatar name={c.name} rarity={c.rarity} /></span>
            <span className="min-w-0 flex-1 leading-tight sm:flex sm:items-center sm:gap-4">
              <span className="block min-w-0 sm:flex-1">
                <span className="flex items-center font-semibold"><span className="truncate">{c.name}</span>{c.fullyTrained && <TrainedBadge />}</span>
                <span className="block truncate text-sm text-muted">
                  {c.rarity} {ROLE_LABEL[c.role].toLowerCase()}, Lv {c.level}{c.level > 1 && !stays && `, now ${c.overall}`}
                </span>
              </span>
              {(why || stays) && <span className={cn('block truncate text-sm', stays ? 'font-semibold text-success' : 'text-muted')}>{why ?? 'Stays trained'}</span>}
            </span>
            <span className={cn('tabular shrink-0 font-display text-2xl font-bold', why && 'text-muted')}>{stays ? c.overall : ratingAtLevelOne(c)}</span>
          </div>
        )
      })}
    </div>
  )
}
