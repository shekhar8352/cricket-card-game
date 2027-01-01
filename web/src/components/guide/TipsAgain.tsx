import { useState } from 'react'
import { Lightbulb } from 'lucide-react'
import { Button } from '../ui/button'
import { Panel } from '../ui/chrome'
import { useTips } from './useTips'

/** On "How it works": turns the tips back on for anyone who wants them again. */
export function TipsAgain() {
  const tips = useTips()
  const [on, setOn] = useState(false)
  return (
    <Panel className="flex flex-wrap items-center gap-x-4 gap-y-3">
      <Lightbulb size={24} className="shrink-0 text-accent" aria-hidden />
      <div className="min-w-0 flex-1 basis-56">
        <h2 className="font-bold text-lg leading-tight">Learn by playing</h2>
        <p className="text-muted" role="status">{on ? 'Tips are on. They start with your next match against a bot.' : 'Short tips can explain each screen during a match against a bot.'}</p>
      </div>
      {!on && <Button variant="outline" className="w-full sm:w-auto" onClick={() => { tips.replay(); setOn(true) }}>Show me the tips</Button>}
    </Panel>
  )
}
