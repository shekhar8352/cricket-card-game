import { motion, useReducedMotion } from 'framer-motion'
import { Check, X } from 'lucide-react'
import { cn } from '../../lib/cn'

/** What a review came to, over the field. Read out by the page's live region. */
export function ReviewResult({ title, detail, good }: { title: string; detail: string; good: boolean }) {
  const reduce = useReducedMotion()
  const Icon = good ? Check : X
  return (
    <div className="absolute inset-0 z-10 grid place-items-center px-3 pointer-events-none" aria-hidden>
      <motion.div
        initial={reduce ? false : { opacity: 0, scale: 0.92 }}
        animate={{ opacity: 1, scale: 1 }}
        transition={{ duration: 0.25, ease: 'easeOut' }}
        className={cn('w-full max-w-xs rounded-2xl border-2 bg-[var(--card-bg)] p-4 text-center shadow-xl', good ? 'border-success' : 'border-wicket')}
      >
        <p className="flex items-center justify-center gap-2 font-display text-3xl font-bold leading-none">
          <Icon size={26} strokeWidth={3} className={cn('shrink-0', good ? 'text-success' : 'text-wicket')} /> {title}
        </p>
        <p className="mt-2 text-sm leading-snug">{detail}</p>
      </motion.div>
    </div>
  )
}
