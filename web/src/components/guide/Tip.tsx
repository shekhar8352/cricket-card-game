import { Lightbulb } from 'lucide-react'
import { cn } from '../../lib/cn'
import { TIPS, type TipId } from '../../lib/guide'

const action = 'inline-flex min-h-11 items-center rounded-lg px-2 text-sm cursor-pointer hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent'

/** One short tip for a new player, beside the thing it is about. */
export function Tip({ id, onClose, onSkipAll, className }: { id: TipId; onClose: () => void; onSkipAll: () => void; className?: string }) {
  const { title, body } = TIPS[id]
  return (
    <aside aria-label="Tip" className={cn('flex gap-2.5 rounded-xl border border-accent/50 bg-accent/10 px-3 pt-2.5', className)}>
      <Lightbulb size={20} className="mt-0.5 shrink-0 text-accent" aria-hidden />
      <div className="min-w-0 flex-1">
        <p className="font-bold leading-tight">{title}</p>
        <p className="mt-0.5 text-sm leading-snug">{body}</p>
        <div className="-ml-2 flex gap-2">
          <button type="button" onClick={onClose} className={cn(action, 'font-bold text-accent')}>Got it</button>
          <button type="button" onClick={onSkipAll} className={cn(action, 'font-semibold text-muted')}>Skip all tips</button>
        </div>
      </div>
    </aside>
  )
}
