import * as Dialog from '@radix-ui/react-dialog'
import { useRef, useState, type ReactNode } from 'react'
import { Button } from '../ui/button'

/** Asks before something that can't be undone: a sheet on phones, a dialog on wider screens. */
export function ConfirmSheet({ title, action, busyText, busy, danger, fallback, onConfirm, onClose, children }: {
  title: string; action: string; busyText: string; busy: boolean; danger?: boolean; onConfirm: () => void; onClose: () => void; children: ReactNode
  /** Id of what takes focus afterwards if the button that opened this has gone or can't be used. */
  fallback?: string
}) {
  const yes = useRef<HTMLDivElement>(null)
  const [opener] = useState(() => document.activeElement as HTMLElement | null)
  return (
    <Dialog.Root open onOpenChange={(o) => !o && !busy && onClose()}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-50 flex items-end sm:items-center justify-center bg-black/50 p-0 sm:p-4">
          <Dialog.Content
            role="alertdialog"
            onOpenAutoFocus={(e) => {
              e.preventDefault()
              yes.current?.querySelector<HTMLButtonElement>('button:last-child')?.focus()
            }}
            onCloseAutoFocus={(e) => {
              e.preventDefault()
              opener?.focus()
              if (fallback && document.activeElement !== opener) document.getElementById(fallback)?.focus({ preventScroll: true })
            }}
            className="fade-up w-full sm:max-w-md max-h-full overflow-y-auto rounded-t-2xl sm:rounded-2xl bg-[var(--card-bg)] border border-border p-4 pb-[calc(1rem+env(safe-area-inset-bottom))] shadow-2xl"
          >
            <Dialog.Title className="font-display text-2xl font-bold uppercase">{title}</Dialog.Title>
            <Dialog.Description asChild><div>{children}</div></Dialog.Description>
            <div ref={yes} className="grid grid-cols-2 gap-2 mt-4">
              <Button variant="outline" disabled={busy} onClick={onClose}>Back</Button>
              <Button variant={danger ? 'danger' : 'primary'} disabled={busy} onClick={onConfirm}>{busy ? busyText : action}</Button>
            </div>
          </Dialog.Content>
        </Dialog.Overlay>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
