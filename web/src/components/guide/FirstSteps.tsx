import { useQuery } from '@tanstack/react-query'
import { useNavigate } from 'react-router-dom'
import { Check } from 'lucide-react'
import { api } from '../../api/client'
import { cn } from '../../lib/cn'
import { firstSteps, isNew, type StepId } from '../../lib/guide'
import { Button } from '../ui/button'
import { Panel } from '../ui/chrome'
import { useTips } from './useTips'

const STEP: Record<StepId, { title: string; body: string; action: string }> = {
  play: { title: 'Play your first match', body: 'Five overs against a bot. Tips explain each step as you go.', action: 'Play' },
  train: { title: 'Train a player', body: 'Each win pays training XP. Spend it to level up someone in your team.', action: 'Train' },
  save: { title: 'Save your team', body: 'Your matches then start from the seven you chose.', action: 'Choose' },
}

/** What to do first, on a new player's Home. `finished`: matches they have finished, from Home's own fresh list. */
export function FirstSteps({ finished, busy, onPlay }: { finished?: number; busy: boolean; onPlay: () => void }) {
  const nav = useNavigate()
  const tips = useTips()
  const fresh = isNew(finished)
  const cards = useQuery({ queryKey: ['cards'], queryFn: api.cards, enabled: fresh })
  const squad = useQuery({ queryKey: ['squad'], queryFn: api.squad, enabled: fresh })
  if (!cards.data || !squad.data) return null
  // A card gets its path the first time it is trained.
  const steps = firstSteps({ finished, trained: cards.data.some((c) => !!c.path), saved: !!squad.data.cardIds?.length, seen: tips.seen })
  if (!steps) return null
  const next = steps.find((s) => !s.done)!.id
  const go = { play: onPlay, train: () => nav('/training'), save: () => nav('/squad') }

  return (
    <Panel>
      <div className="flex items-center justify-between gap-3">
        <h2 className="font-display text-2xl sm:text-3xl font-bold uppercase">First steps</h2>
        <Button variant="ghost" className="text-muted" onClick={() => tips.close('steps')}>Hide</Button>
      </div>
      <ol className="mt-1 divide-y divide-border">
        {steps.map(({ id, done }, i) => (
          <li key={id} className="flex items-center gap-3 py-3">
            <span className={cn('grid h-9 w-9 shrink-0 place-items-center rounded-full font-display text-lg font-bold', done ? 'bg-success text-white dark:text-black' : id === next ? 'bg-cta text-cta-fg' : 'border-2 border-border text-muted')}>
              {done ? <Check size={18} strokeWidth={3} aria-label="Done" /> : i + 1}
            </span>
            <div className="min-w-0 flex-1">
              <h3 className={cn('font-bold leading-tight', done && 'text-muted')}>{STEP[id].title}</h3>
              {!done && <p className="text-sm text-muted">{STEP[id].body}</p>}
            </div>
            {!done && <Button variant={id === next ? 'primary' : 'outline'} disabled={busy} aria-label={STEP[id].title} onClick={go[id]}>{STEP[id].action}</Button>}
          </li>
        ))}
      </ol>
    </Panel>
  )
}
