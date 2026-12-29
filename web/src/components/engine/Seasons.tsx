import { CalendarDays } from 'lucide-react'
import { cn } from '../../lib/cn'
import { goalText } from '../../lib/goals'
import { day } from '../../lib/season'
import type { EngineModel } from '../../types/engine'
import { Panel } from '../ui/chrome'
import { Section } from './parts'

const n = (x: number) => x.toLocaleString()

/** A small table: the first column names the row, the others are numbers. */
function Rows({ head, rows }: { head: string[]; rows: string[][] }) {
  return (
    <table className="text-sm w-full tabular mt-2">
      <thead><tr className="text-xs uppercase text-muted">{head.map((h, i) => <th key={h} scope="col" className={cn('py-1', i ? 'text-right' : 'text-left')}>{h}</th>)}</tr></thead>
      <tbody>
        {rows.map(([name, ...cells]) => (
          <tr key={name} className="border-t border-border">
            <th scope="row" className="text-left py-1 font-medium">{name}</th>
            {cells.map((c, i) => <td key={i} className="text-right">{c}</td>)}
          </tr>
        ))}
      </tbody>
    </table>
  )
}

/** The rules for seasons. Shown once a season is announced. */
export function Seasons({ m }: { m: EngineModel }) {
  const s = m.season
  if (!s) return null
  const { now, next } = s
  const first = (now?.number ?? next?.number) === 1
  const free = s.weekLimits.length + 1 // the first week without a limit
  const when = [
    now && `Season ${now.number} runs until ${day(now.end)}.`,
    next && `Season ${next.number} starts on ${day(next.startsAt)}.`,
  ].filter(Boolean).join(' ')
  const { rarityPlaces: r, rolePlaces: p, trophies: t, goals, legends } = s
  const steps = t.placementSteps

  return (
    <Section id="seasons" icon={<CalendarDays size={20} />} title="Seasons" lede={`A season lasts ${s.weeks} weeks, and the next one follows straight away. ${when}`}>
      <div className="grid md:grid-cols-2 gap-4">
        <Panel>
          <h3 className="font-bold">Your {s.size}</h3>
          <p className="text-sm text-muted mt-1">
            When a season starts you choose up to {s.size} cards to keep. <b className="text-fg">The rest are lost for good.</b> You can’t start a match until you have chosen, and no card is lost before you confirm. If a match needs your team before then, a temporary one is picked for it and your cards don’t change.
          </p>
          <p className="text-sm text-muted mt-2">
            There are places for {r.Legend} Legend, {r.Gold} Gold, {r.Silver} Silver and {r.Bronze} Bronze cards. A lower rarity can fill a higher one’s place, but not the other way round. By role, you can keep {p.BAT} batters, {p.WK} keepers, {p.AR} all-rounders and {p.BOWL} bowlers. You can keep each cricketer once, and you have to fill every place you can.
          </p>
        </Panel>
        <Panel>
          <h3 className="font-bold">Two cards stay trained</h3>
          <p className="text-sm text-muted mt-1">
            One batter or keeper and one bowler or all-rounder keep their level, XP and training path, and can change path once more. A card can’t stay trained two seasons in a row.
          </p>
          <p className="text-sm text-muted mt-2">
            The others go back to level 1 with no path. Every card you keep holds on to its rarity, badge and captain reputation.
          </p>
        </Panel>
        <Panel>
          <h3 className="font-bold">Level limits</h3>
          <table className="text-sm w-full tabular mt-2">
            <thead><tr className="text-xs uppercase text-muted"><th className="text-left py-1">Week</th><th className="text-right py-1">Highest level</th></tr></thead>
            <tbody>
              {s.weekLimits.map((level, i) => (
                <tr key={level} className="border-t border-border"><th scope="row" className="text-left py-1 font-medium">{i + 1}</th><td className="text-right">{level}</td></tr>
              ))}
              <tr className="border-t border-border"><th scope="row" className="text-left py-1 font-medium">{free} to {s.weeks}</th><td className="text-right">Each card’s own cap</td></tr>
            </tbody>
          </table>
          <p className="text-sm text-muted mt-2">
            Cards that stayed trained have no weekly limit. XP past the limit is saved on the card and counts as soon as higher levels open. Until week {free}, bots keep to the same limits and field at most {s.botLegends} Legends.
          </p>
        </Panel>
        <Panel>
          <h3 className="font-bold">Training XP</h3>
          <p className="text-sm text-muted mt-1">
            Training XP you haven’t spent is lost when you confirm your {s.size}.
            {first && ` For Season 1 you get back ${s.creditShare}% of the XP in the cards that don’t stay trained, up to ${s.creditMax.toLocaleString()} training XP.`}
          </p>
        </Panel>
        <Panel>
          <h3 className="font-bold">Trophies in a season</h3>
          <p className="text-sm text-muted mt-1">
            Beating a stronger opponent pays more, and losing to a weaker one costs more. A win and the matching loss add up to {t.exchange}. A tie changes nothing.
          </p>
          <Rows
            head={['Your lead over the opponent', 'Win', 'Loss']}
            rows={t.examples.map((e) => [e.lead < 0 ? `${-e.lead} behind` : e.lead ? `${e.lead} ahead` : 'Level', `+${e.win}`, `${e.loss}`])}
          />
          <p className="text-sm text-muted mt-2">
            A bot counts as having your trophies, give or take 30, but never more than about {n(t.botCeiling)}. Above that you gain less for each win against a bot and lose more for each loss. Win streaks add trophies only while you have fewer than {n(t.streakBelow)}; the better reward card stays.
          </p>
        </Panel>
        <Panel>
          <h3 className="font-bold">Your trophies at a new season</h3>
          <p className="text-sm text-muted mt-1">
            When you confirm your {s.size} you keep everything up to {n(t.resetLine)} trophies and half of the rest. Trophies above {n(t.resetCap)} don’t count. Your personal best stays.
          </p>
          <Rows head={['Before', 'Season start']} rows={t.starts.map((x) => [n(x.before), n(x.after)])} />
          <p className="text-sm text-muted mt-2">If you miss a season, this happens once when you come back, not once for each season.</p>
        </Panel>
        <Panel>
          <h3 className="font-bold">Placement matches</h3>
          <p className="text-sm text-muted mt-1">
            After you choose your {s.size}, your first {steps.length} ranked matches are placement matches against bots. They move you up or down by {steps.slice(0, -1).join(', ')} and then {steps[steps.length - 1]} trophies, whoever the opponent is.
          </p>
          <p className="text-sm text-muted mt-2">
            You can’t fall below the start of the arena under the one you began in. A tie doesn’t use up a placement match. Win streaks add no trophies here, and the bots keep to week 1’s level limit whenever you play. Accounts made during a season have no placement matches.
          </p>
        </Panel>
        <Panel>
          <h3 className="font-bold">Fair play and the leaderboard</h3>
          <p className="text-sm text-muted mt-1">
            You can have one unfinished ranked match at a time, and Play takes you back to it. The same two players can meet in at most {t.maxMeetings} ranked matches in {t.meetingHours} hours. Friendlies and tournaments have no such limits.
          </p>
          <p className="text-sm text-muted mt-2">
            The season’s leaderboard shows players who have finished their placement matches and accounts made during the season.
          </p>
        </Panel>
        {goals && legends && <GoalRules goals={goals} legends={legends} size={s.size} running={!!now} />}
      </div>
    </Section>
  )
}

type SeasonRules = NonNullable<EngineModel['season']>

function GoalRules({ goals, legends, size, running }: { goals: NonNullable<SeasonRules['goals']>; legends: NonNullable<SeasonRules['legends']>; size: number; running: boolean }) {
  const goalWeeks = [...new Set(goals.list.map((g) => g.week))]
  const names = legends.map((c) => c.name)
  return (
    <>
      <Panel className="md:col-span-2">
        <h3 className="font-bold">Season goals</h3>
        <p className="text-sm text-muted mt-1">
          Every season has {goals.list.length} goals, and new ones open each week. Only ranked wins count, against players or bots, placement matches included. One win can count towards several goals. A match counts only towards goals that were open when it was made. Goals stay open until the season ends.
        </p>
        <p className="text-sm text-muted mt-2">
          Goals pay no trophies, cards or XP. {goals.need} finished goals put a mark on your profile and earn a retired legend. All {goals.list.length} make the mark gold.
        </p>
        <div className="mt-4 grid gap-x-8 gap-y-4 sm:grid-cols-2 lg:grid-cols-3">
          {goalWeeks.map((week) => (
            <div key={week}>
              <h4 className="font-semibold">Week {week}</h4>
              <ul className="mt-1 list-disc space-y-1 pl-5 text-sm text-muted">
                {goals.list.filter((g) => g.week === week).map((g) => <li key={g.id}>{goalText({ text: g.text, of: g.times })}</li>)}
              </ul>
            </div>
          ))}
        </div>
      </Panel>
      <Panel className="md:col-span-2">
        <h3 className="font-bold">Retired legends</h3>
        <p className="text-sm text-muted mt-1">
          If you finish {goals.need} goals, you choose one of the season’s {legends.length} retired legends once the next season has started and you have chosen your {size}. {running ? 'This season' : 'In the coming season'} they are {names.slice(0, -1).join(', ')} and {names.at(-1)}. There is no deadline, but the choice is final.
        </p>
        <p className="text-sm text-muted mt-2">
          Retired legends can’t be won in any other way, and bots never have them. A retired legend is a Legend card that starts at level 1. At a new season it is lost like any other card, unless it is in your {size}.
        </p>
      </Panel>
    </>
  )
}
