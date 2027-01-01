import * as Tabs from '@radix-ui/react-tabs'

/** The row of tabs at the top of a page, inside Tabs.Root. */
export function TabBar({ label, tabs }: { label: string; tabs: readonly { key: string; label: string }[] }) {
  return (
    <Tabs.List aria-label={label} className="mb-4 flex gap-1 rounded-xl bg-black/5 p-1 dark:bg-white/5 sm:w-fit">
      {tabs.map((t) => (
        <Tabs.Trigger
          key={t.key} value={t.key}
          className="min-h-11 flex-1 cursor-pointer rounded-lg px-1 text-sm font-semibold text-muted min-[375px]:text-base focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent data-[state=active]:bg-[var(--card-bg)] data-[state=active]:text-fg data-[state=active]:shadow dark:data-[state=active]:bg-white/15 sm:px-6"
        >
          {t.label}
        </Tabs.Trigger>
      ))}
    </Tabs.List>
  )
}
