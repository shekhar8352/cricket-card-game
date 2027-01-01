import type { ReactNode } from 'react'
import { cn } from '../../lib/cn'
import { PITCHES, type SplitFilters } from '../../lib/splits'
import { controlClass } from '../ui/chrome'

export function Filter({ label, value, onChange, children }: { label: string; value?: string; onChange: (value: string) => void; children: ReactNode }) {
  return (
    <label className="min-w-0 text-sm font-medium text-muted">
      {label}
      <select value={value ?? ''} onChange={(e) => onChange(e.target.value)} className={cn(controlClass, 'mt-1 w-full cursor-pointer')}>
        {children}
      </select>
    </label>
  )
}

export function VsFilter({ value, onChange }: { value?: string; onChange: (value: string) => void }) {
  return (
    <Filter label="Against" value={value} onChange={onChange}>
      <option value="">Everyone</option>
      <option value="players">Players</option>
      <option value="bots">Bots</option>
    </Filter>
  )
}

/** Which matches the page counts. Seasons are offered once there has been one. */
export function Filters({ value, seasons, onChange }: { value: SplitFilters; seasons: number[]; onChange: (name: keyof SplitFilters, value: string) => void }) {
  return (
    <div role="group" aria-label="Matches to count" className={cn('grid grid-cols-2 gap-3', seasons.length > 0 ? 'lg:grid-cols-4' : 'sm:grid-cols-3')}>
      {seasons.length > 0 && (
        <Filter label="Season" value={value.season} onChange={(v) => onChange('season', v)}>
          <option value="">All time</option>
          {seasons.map((n) => <option key={n} value={n}>Season {n}</option>)}
          <option value="before">Before Season 1</option>
        </Filter>
      )}
      <VsFilter value={value.vs} onChange={(v) => onChange('vs', v)} />
      <Filter label="Pitch" value={value.pitch} onChange={(v) => onChange('pitch', v)}>
        <option value="">All pitches</option>
        {PITCHES.map((p) => <option key={p.code} value={p.code}>{p.label}</option>)}
      </Filter>
      <Filter label="Batting" value={value.bat} onChange={(v) => onChange('bat', v)}>
        <option value="">Either</option>
        <option value="first">First</option>
        <option value="second">Second</option>
      </Filter>
    </div>
  )
}
