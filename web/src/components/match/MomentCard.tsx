import type { ReactNode } from 'react'
import { cn } from '../../lib/cn'
import type { Moment, MomentKind } from '../../lib/moments'
import { RESULT_COLORS } from '../../lib/ballScene'

const TITLE: Partial<Record<MomentKind, string>> = { four: RESULT_COLORS.four, six: RESULT_COLORS.six, wicket: RESULT_COLORS.wicket }

/**
 * A big moment over the pitch: what happened, in the scorecard's words. A dark card in both themes, so its
 * edge takes the dark theme's good and bad colours. Each kind comes in its own way; still, it simply shows.
 * Hidden from screen readers: the commentary's live list reads every ball.
 */
export function MomentCard({ moment, at, still, children }: { moment: Moment; at: 'high' | 'low'; still: boolean; children?: ReactNode }) {
  return (
    <div className={cn('moment', at === 'high' ? 'moment-high' : 'moment-low')} aria-hidden>
      <div
        className={cn(
          'dark moment-card',
          !still && `moment-in-${moment.kind}`,
          moment.forYou === true && 'moment-good',
          moment.forYou === false && 'moment-bad',
        )}
      >
        {children}
        <p className="moment-title line-clamp-2" style={{ color: TITLE[moment.kind] ?? RESULT_COLORS.plain }}>
          {moment.title}
        </p>
        <p className="moment-line line-clamp-2">{moment.line}</p>
        {moment.who && <p className="moment-who line-clamp-2">{moment.who}</p>}
      </div>
    </div>
  )
}
