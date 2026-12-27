import { useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { Link, useLocation, useNavigate } from 'react-router-dom'
import { api, setToken } from '../api/client'
import { RecoveryCode } from '../components/account/RecoveryCode'
import { Button } from '../components/ui/button'
import { Brand, controlClass } from '../components/ui/chrome'
import { ArrowLeft, Gift, Trophy, Zap } from 'lucide-react'
import { skipRatingsNotice } from '../lib/ratingsNotice'
import { useUI } from '../store/ui'
import { cn } from '../lib/cn'

const perks = [
  { Icon: Gift, text: 'Free starter pack of 10 player cards' },
  { Icon: Zap, text: '5-over matches. Done in about two minutes.' },
  { Icon: Trophy, text: 'Climb 25 divisions from Bronze to the Hall of Fame' },
]

const intro = {
  login: { title: 'Welcome back', lede: 'Sign in to pick up your squad.', action: 'Sign in & play' },
  register: { title: 'Create your club', lede: 'A free starter pack of 10 players is waiting for you.', action: 'Claim my starter pack' },
  recover: { title: 'Get back in', lede: 'Enter the recovery code you saved, then choose a new password.', action: 'Set new password' },
}

const glow = { Bronze: '#e8c99b', Gold: '#f6c445', Legend: '#c4b5fd' }

const card = 'w-full max-w-sm glass border border-border rounded-3xl p-6 sm:p-8 shadow-[0_30px_60px_-30px_rgba(0,0,0,0.5)]'

/** Takes screen readers and the keyboard to a heading that has just replaced the form. */
const focusOnShow = (el: HTMLElement | null) => el?.focus()

const linkClass = 'inline-flex items-center gap-1.5 min-h-11 rounded-lg font-semibold cursor-pointer hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent'

export function AuthPage() {
  const [tab, setTab] = useState<'login' | 'register' | 'recover'>('login')
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [code, setCode] = useState('')
  const [newCode, setNewCode] = useState('')
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  const nav = useNavigate()
  const qc = useQueryClient()
  const from = (useLocation().state as { from?: string } | null)?.from
  const next = from && from.startsWith('/') && !from.startsWith('//') ? from : '/'
  const setStarter = useUI((s) => s.setStarter)

  function open(t: typeof tab) {
    setTab(t)
    setErr('')
    if (t === 'recover' || tab === 'recover') setPassword('')
  }

  /** Signed in. A new code has to be shown before moving on. */
  function enter(token: string, recoveryCode?: string) {
    qc.clear() // whoever was signed in here before
    setToken(token)
    if (recoveryCode) setNewCode(recoveryCode)
    else nav(next)
  }

  async function submit(e: React.FormEvent) {
    e.preventDefault()
    setErr('')
    setBusy(true)
    try {
      if (tab === 'register') {
        const r = await api.register(username, password)
        setStarter(r.starterPack)
        skipRatingsNotice(localStorage)
        enter(r.token, r.recoveryCode)
      } else if (tab === 'recover') {
        const r = await api.recover(username, code, password)
        enter(r.token, r.recoveryCode)
      } else {
        const r = await api.login(username, password)
        enter(r.token)
      }
    } catch (e) {
      setErr((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="min-h-svh grid lg:grid-cols-2 text-fg">
      <aside className="hero-stadium hidden lg:flex flex-col justify-between p-10">
        <div className="relative z-10"><Brand size="lg" tagline /></div>
        <div className="relative z-10">
          <p className="inline-flex rounded-full bg-black/25 px-3 py-1 text-xs font-bold uppercase tracking-[0.2em] text-[#ffd166]">Free to play</p>
          <h1 className="font-display text-7xl font-bold uppercase leading-[0.9] mt-4">
            Build your seven.<br /><span className="text-[#ffd166] text-glow">Own the final over.</span>
          </h1>
          <ul className="mt-8 space-y-4 text-lg max-w-md">
            {perks.map(({ Icon, text }) => (
              <li key={text} className="flex gap-3 items-center">
                <span className="grid place-items-center w-10 h-10 rounded-xl bg-white/15 shrink-0"><Icon size={20} aria-hidden /></span>
                <span className="text-white/90">{text}</span>
              </li>
            ))}
          </ul>
        </div>
        <div className="relative z-10 flex items-end h-48" aria-hidden>
          {(['Bronze', 'Gold', 'Legend'] as const).map((r, i) => (
            <div key={r} className="w-32 fade-up" style={{ transform: `rotate(${(i - 1) * 12}deg) translateY(${i === 1 ? -18 : 0}px)`, marginLeft: i === 0 ? 0 : -40, animationDelay: `${i * 120}ms` }}>
              <div className="game-card-lift" style={{ boxShadow: `0 18px 40px rgba(0,0,0,0.45), 0 0 26px ${glow[r]}` }}>
                <span className={`game-card-face game-card-front rarity-${r} items-center justify-center gap-2`} style={{ boxShadow: `inset 0 0 0 3px ${glow[r]}` }}>
                  <span className="game-card-mark">7</span>
                  <span className="text-xs font-bold uppercase tracking-widest">{r}</span>
                </span>
              </div>
            </div>
          ))}
        </div>
      </aside>
      <main className="flex items-center justify-center px-4 py-10 bg-[radial-gradient(ellipse_at_top,var(--glow),transparent_60%)]">
        {newCode ? (
        <section className={card} aria-labelledby="code-h">
          <div className="lg:hidden mb-4"><Brand size="lg" tagline /></div>
          <h2 id="code-h" ref={focusOnShow} tabIndex={-1} className="font-display text-4xl font-bold uppercase mt-2 focus:outline-none">Save your recovery code</h2>
          <p className="text-muted mt-1 mb-5">
            {tab === 'recover' ? 'Your password is changed and your old code is used up. Keep this new one.' : 'If you forget your password, this code is the way back in.'}
            {' '}It’s only shown once, so put it somewhere safe.
          </p>
          <RecoveryCode code={newCode} />
          <Button className="w-full mt-6 min-h-13 text-xl" onClick={() => nav(next)}>I’ve saved it</Button>
        </section>
        ) : (
        <form onSubmit={submit} className={card}>
          <div className="lg:hidden mb-4"><Brand size="lg" tagline /></div>
          <h2 className="font-display text-4xl font-bold uppercase mt-2">{intro[tab].title}</h2>
          <p className="text-muted mt-1 mb-5">{intro[tab].lede}</p>
          {tab !== 'recover' && <div className="grid grid-cols-2 gap-2 mb-5" role="tablist" aria-label="Account">
            {([['login', 'Sign in'], ['register', 'Create account']] as const).map(([t, label]) => (
              <button
                type="button"
                key={t}
                role="tab"
                aria-selected={tab === t}
                onClick={() => open(t)}
                className={cn(
                  'min-h-11 rounded-xl text-base font-semibold cursor-pointer transition-colors duration-200 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent',
                  tab === t ? 'btn-pitch' : 'bg-card border border-border text-fg',
                )}
              >
                {label}
              </button>
            ))}
          </div>}
          <label className="block font-medium" htmlFor="username">Username</label>
          <input id="username" name="username" autoComplete="username" autoCapitalize="none" autoCorrect="off" spellCheck={false} required value={username} onChange={(e) => setUsername(e.target.value)} className={cn(controlClass, 'w-full mt-1')} />
          {tab === 'recover' && (
            <>
              <label className="block font-medium mt-4" htmlFor="code">Recovery code</label>
              <input id="code" name="code" autoComplete="off" autoCapitalize="characters" autoCorrect="off" spellCheck={false} placeholder="XXXX-XXXX-XXXX-XXXX" required value={code} onChange={(e) => setCode(e.target.value)} className={cn(controlClass, 'w-full mt-1')} />
            </>
          )}
          <label className="block font-medium mt-4" htmlFor="password">{tab === 'recover' ? 'New password' : 'Password'}</label>
          <input id="password" name="password" type="password" autoComplete={tab === 'login' ? 'current-password' : 'new-password'} minLength={tab === 'login' ? undefined : 4} required value={password} onChange={(e) => setPassword(e.target.value)} className={cn(controlClass, 'w-full mt-1')} />
          {tab === 'login' && (
            <button type="button" onClick={() => open('recover')} className={cn(linkClass, 'text-accent')}>Forgot password?</button>
          )}
          {err && <p className="text-wicket mt-3" role="alert">{err}</p>}
          <Button className="w-full mt-6 min-h-13 text-xl" type="submit" disabled={busy}>
            {busy ? 'Please wait…' : intro[tab].action}
          </Button>
          {tab === 'recover' ? (
            <>
              <p className="text-sm text-muted text-center mt-4">Never saved a code? The game’s owner will have to reset your password for you.</p>
              <button type="button" onClick={() => open('login')} className={cn(linkClass, 'w-full justify-center mt-2')}><ArrowLeft size={16} aria-hidden /> Back to sign in</button>
            </>
          ) : (
            <p className="text-sm text-muted text-center mt-4">Curious how matches are decided? <Link to="/how-it-works" className="underline font-semibold text-fg">See exactly how the engine works</Link></p>
          )}
        </form>
        )}
      </main>
    </div>
  )
}
