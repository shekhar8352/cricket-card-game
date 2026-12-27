import { useState } from 'react'
import { Check, Copy } from 'lucide-react'
import { Button } from '../ui/button'

/** A new recovery code with a way to copy it. The server can't show it again. */
export function RecoveryCode({ code }: { code: string }) {
  const [copied, setCopied] = useState(false)
  const [err, setErr] = useState('')

  async function copy() {
    setErr('')
    try {
      await navigator.clipboard.writeText(code)
      setCopied(true)
      setTimeout(() => setCopied(false), 2000)
    } catch {
      setErr('Couldn’t copy. Select the code and copy it yourself.')
    }
  }

  return (
    <div>
      <p
        aria-label="Your recovery code"
        className="rounded-xl border border-border bg-card px-2 py-4 text-center font-display text-2xl font-bold tracking-wider whitespace-nowrap tabular select-all"
      >
        {code}
      </p>
      <Button type="button" variant="outline" className="w-full mt-3" onClick={copy}>
        {copied ? <Check size={18} aria-hidden /> : <Copy size={18} aria-hidden />} {copied ? 'Copied' : 'Copy code'}
      </Button>
      {err && <p className="text-wicket mt-2" role="alert">{err}</p>}
    </div>
  )
}
