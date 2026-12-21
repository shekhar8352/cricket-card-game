import type { ReactNode } from 'react'
import { motion, useReducedMotion } from 'framer-motion'
import { Brain, Eye, Sparkles, Swords, WalletCards } from 'lucide-react'
import { APPROACH, FIELD } from '../../lib/strategy'
import { cn } from '../../lib/cn'
import { readSides, type RevealView } from '../../lib/calls'

/**
 * Both captains' calls for the over about to start, flipped over together
 * on top of the field. The one bold moment of the call loop.
 */
export function RevealCard({ reveal, youBat, opponent, isBot, name, cardName, countered }: {
  reveal: RevealView
  youBat: boolean
  opponent: string
  isBot: boolean
  name: (id: string) => string
  cardName: (code?: string) => string
  /** One card halving the other, in words; "" when neither does. */
  countered: string
}) {
  const reduce = useReducedMotion()
  const batStroke = reveal.masterstrokeBy === 'bat' ? reveal.masterstroke : undefined
  const bowlStroke = reveal.masterstrokeBy === 'bowl' ? reveal.masterstroke : reveal.bowlStroke
  const read = readSides(reveal.approach, reveal.field)
  const bat: Side = {
    call: reveal.approach ? APPROACH[reveal.approach].label : 'Balanced',
    card: cardName(reveal.batCard),
    stroke: batStroke,
    read: read.bat,
  }
  const bowl: Side = {
    call: reveal.field ? FIELD[reveal.field].label : 'Balanced',
    sub: `${name(reveal.bowlerId)} bowls`,
    card: cardName(reveal.bowlCard),
    stroke: bowlStroke,
    read: read.bowl,
  }
  const yours = youBat ? bat : bowl
  const theirs = youBat ? bowl : bat
  // The bot reads a call left to your captain; the mark sits on its card.
  if (isBot && reveal.botRead) theirs.botRead = true

  return (
    // Announced by the page's live region (revealSummary); this is what you see.
    <div className="absolute inset-0 z-10 grid place-items-center px-2 pointer-events-none">
      <div className="w-full max-w-sm" style={{ perspective: 900 }}>
        <div className="grid grid-cols-2 gap-2">
          <Card owner="You" side={yours} you delay={0} reduce={!!reduce} />
          <Card owner={opponent} side={theirs} delay={0.12} reduce={!!reduce} />
        </div>
        {[reveal.counter, countered].filter(Boolean).map((line, i) => (
          <motion.p
            key={line}
            initial={reduce ? false : { opacity: 0, y: 8 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ delay: reduce ? 0 : 0.45 + i * 0.15, duration: 0.2 }}
            className="mt-2 mx-auto w-fit flex items-center gap-1.5 rounded-full bg-cta px-3 py-1 font-display text-lg font-bold leading-tight text-cta-fg shadow-lg"
          >
            <Swords size={16} className="shrink-0" aria-hidden /> {line}
          </motion.p>
        ))}
      </div>
    </div>
  )
}

interface Side {
  call: string
  sub?: string
  /** The tactic card's name. */
  card: string
  stroke?: string
  read: boolean
  botRead?: boolean
}

function Card({ owner, side, you, delay, reduce }: { owner: string; side: Side; you?: boolean; delay: number; reduce: boolean }) {
  return (
    <motion.div
      initial={reduce ? false : { rotateY: 90, opacity: 0.4 }}
      animate={{ rotateY: 0, opacity: 1 }}
      transition={{ delay, duration: 0.35, ease: 'easeOut' }}
      className={cn(
        'rounded-2xl border-2 p-3 min-h-28 flex flex-col gap-1 shadow-xl backdrop-blur',
        you ? 'border-cta bg-[color-mix(in_srgb,var(--card-bg)_88%,transparent)]' : 'border-white/25 bg-black/65 text-white',
      )}
    >
      <span className={cn('text-xs font-semibold truncate', you ? 'text-cta' : 'text-white/70')}>{owner}</span>
      <span className="font-display text-2xl sm:text-3xl font-bold leading-none">{side.call}</span>
      {side.card && (
        <span className={cn('w-fit inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-sm font-bold', you ? 'bg-accent text-accent-fg' : 'bg-white text-black')}>
          <WalletCards size={13} className="shrink-0" aria-hidden /> {side.card}
        </span>
      )}
      {side.sub && <span className={cn('text-sm', you ? 'text-muted' : 'text-white/75')}>{side.sub}</span>}
      <span className="mt-auto flex flex-wrap gap-1 pt-1">
        {side.stroke && <Tag cls="bg-cta text-cta-fg"><Sparkles size={11} aria-hidden /> {side.stroke}</Tag>}
        {side.read && <Tag cls="bg-success/20 text-success"><Brain size={11} aria-hidden /> Read it</Tag>}
        {side.botRead && <Tag cls="bg-wicket text-white"><Eye size={11} aria-hidden /> Read your captain’s call</Tag>}
      </span>
    </motion.div>
  )
}

function Tag({ cls, children }: { cls: string; children: ReactNode }) {
  return <span className={cn('inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 text-[11px] font-bold', cls)}>{children}</span>
}
