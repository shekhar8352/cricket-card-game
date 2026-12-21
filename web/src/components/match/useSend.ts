import { useState } from 'react'
import { api } from '../../api/client'
import { callBody, callErrorKind, type Selection } from '../../lib/calls'
import type { MatchDTO } from '../../types/engine'

export const SEND_FAILED = 'Couldn’t send your call. Check your connection and try again.'

/** Sends your answer to the open call. */
export function useSend(m: MatchDTO, onDone: (next?: MatchDTO) => void) {
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  async function send(sel: Selection) {
    if (!m.pending) return
    setBusy(true)
    setErr('')
    try {
      onDone(await api.submitCall(m.id, callBody(m.pending.seq, sel)))
    } catch (e) {
      // Settled elsewhere (a timeout, another tab): the refetch shows what happened.
      if (callErrorKind(e as Error) === 'failed') setErr(SEND_FAILED)
      else onDone()
    } finally {
      setBusy(false)
    }
  }
  return { busy, err, send }
}
