import { useEffect } from 'react'
import { useNavigationType } from 'react-router-dom'

/**
 * A link halfway down another page opens this one at its top. Back returns to
 * where you were. `page` tells one page from the next: a filter is a new address
 * too, and must not scroll.
 */
export function useOpenAtTop(page?: string) {
  const opened = useNavigationType()
  useEffect(() => {
    if (opened === 'PUSH') window.scrollTo({ top: 0 })
    // oxlint-disable-next-line react-hooks/exhaustive-deps -- only when the page changes
  }, [page])
}
