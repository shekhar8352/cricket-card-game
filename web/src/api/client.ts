import type { SavedDefault } from '../lib/plan'
import type { RecordFilters } from '../lib/records'
import { filterQuery, type SplitFilters } from '../lib/splits'
import type { AccountStats, CallBody, PublicProfile, EngineModel, LeaderRow, MatchDTO, OddsRequest, OddsResult, PathOption, PlayerCard, Records, SeasonChoice, SeasonOutcome, SeasonState, SeasonView, Splits, Streak, SuperOverPicks, TacticsSplits, Tournament, TournamentSummary, TrainResult, TrophyProgress, User } from '../types/engine'

/** Before a match the player picks the seven, the captain, the orders and a game plan for each discipline. */
export interface LineupBody {
  cardIds: string[]
  battingOrder: string[]
  bowlingPlan: string[]
  captainId: string
  batPlan?: string
  bowlPlan?: string
}

const TOKEN_KEY = 'ccg_token'

/** Backend origin. The browser calls the Go API directly (no Vite proxy). */
export const API_URL = (import.meta.env.VITE_API_URL ?? 'http://localhost:8000').replace(/\/$/, '')

export function getToken() {
  return localStorage.getItem(TOKEN_KEY)
}
export function setToken(t: string | null) {
  if (t) localStorage.setItem(TOKEN_KEY, t)
  else localStorage.removeItem(TOKEN_KEY)
}

/** A refusal by the server: its message, and the HTTP status. */
export class ApiError extends Error {
  readonly status: number
  constructor(message: string, status: number) {
    super(message)
    this.status = status
  }
}

/** For useQuery: asking again only helps when the server or the connection failed. */
export const retryUnlessRefused = (times: number, err: Error) => times < 3 && !(err instanceof ApiError && err.status < 500)

async function req<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers)
  headers.set('Content-Type', 'application/json')
  const tok = getToken()
  if (tok) headers.set('Authorization', `Bearer ${tok}`)
  const res = await fetch(`${API_URL}${path}`, { ...init, headers })
  if (res.status === 401) {
    setToken(null)
    if (!path.startsWith('/auth')) window.location.href = '/auth'
  }
  if (!res.ok) {
    const t = (await res.text()).trim()
    throw new ApiError(t || res.statusText, res.status)
  }
  if (res.status === 204) return undefined as T
  return res.json()
}

export const api = {
  register: (username: string, password: string) =>
    req<{ token: string; user: User; starterPack: PlayerCard[]; recoveryCode: string }>('/auth/register', {
      method: 'POST', body: JSON.stringify({ username, password }),
    }),
  login: (username: string, password: string) =>
    req<{ token: string; user: User }>('/auth/login', {
      method: 'POST', body: JSON.stringify({ username, password }),
    }),
  /** Sets a new password with a recovery code. The code is used up and a fresh one comes back. */
  recover: (username: string, code: string, password: string) =>
    req<{ token: string; user: User; recoveryCode: string }>('/auth/recover', {
      method: 'POST', body: JSON.stringify({ username, code, password }),
    }),
  me: () => req<{ user: User; streak?: Streak; hasRecoveryCode?: boolean; trainingXp?: number; season?: SeasonState; openMatch?: { id: string; status: string } | null }>('/me'),
  /** Signs out every other device. This one carries on with the token that comes back. */
  changePassword: (current: string, password: string) =>
    req<{ token: string }>('/me/password', { method: 'POST', body: JSON.stringify({ current, password }) }),
  /** Replaces the recovery code. The new one can only be shown now. */
  newRecoveryCode: (password: string) =>
    req<{ recoveryCode: string }>('/me/recovery-code', { method: 'POST', body: JSON.stringify({ password }) }),
  myTrophies: () => req<TrophyProgress>('/me/trophies'),
  submitBreak: (id: string, body: { call: string; battingOrder?: string[]; bowlingPlan?: string[] }) =>
    req<MatchDTO>(`/matches/${id}/break`, { method: 'POST', body: JSON.stringify(body) }),
  submitSuperOver: (id: string, body: SuperOverPicks | Record<string, never>) =>
    req<MatchDTO>(`/matches/${id}/superover`, { method: 'POST', body: JSON.stringify(body) }),
  myStats: () => req<AccountStats>('/me/stats'),
  profile: (userId: string) => req<PublicProfile>(`/users/${userId}`),
  /** Ranked matches added up, yours when there is no userId. */
  splits: (userId: string | null, filters: SplitFilters) => req<Splits>(`${userId ? `/users/${userId}` : '/me'}/splits${filterQuery(filters)}`),
  /** Your own only: there is no such address for another player. */
  tactics: (filters: SplitFilters) => req<TacticsSplits>(`/me/tactics${filterQuery(filters)}`),
  engineModel: () => req<EngineModel>('/engine/model'),
  engineOdds: (body: OddsRequest) => req<OddsResult>('/engine/odds', { method: 'POST', body: JSON.stringify(body) }),
  cards: () => req<PlayerCard[]>('/cards'),
  /** Spends up to `trainingXp` of the balance: only what the card can use is charged. `path` is a card's first path, '' if it has one. */
  train: (id: string, sacrificeIds: string[], trainingXp: number, path: string) =>
    req<{ card: PlayerCard; result: TrainResult; xpGained: number }>(`/cards/${id}/train`, {
      method: 'POST', body: JSON.stringify({ sacrificeIds, trainingXp, path }),
    }),
  previewTraining: (id: string, sacrificeIds: string[], trainingXp: number, path: string) =>
    req<{ result: TrainResult; xpGained: number }>(`/cards/${id}/train`, {
      method: 'POST', body: JSON.stringify({ sacrificeIds, trainingXp, path, dryRun: true }),
    }),
  /** How a card would rate on each training path. */
  pathOptions: (id: string) => req<{ options: PathOption[] }>(`/cards/${id}/paths`),
  /** Picks a card's first path, or uses its one change. */
  setPath: (id: string, path: string) =>
    req<{ card: PlayerCard }>(`/cards/${id}/path`, { method: 'PUT', body: JSON.stringify({ path }) }),
  season: () => req<SeasonView>('/season'),
  /** Checks a choice of 14 cards and says what would happen. Nothing changes. */
  previewSeason: (choice: SeasonChoice) =>
    req<SeasonOutcome>('/season/choose', { method: 'POST', body: JSON.stringify({ ...choice, dryRun: true }) }),
  /** Starts the season with 14 cards. The ones in `loseIds` are lost for good. */
  chooseSquad: (choice: SeasonChoice) =>
    req<SeasonOutcome>('/season/choose', { method: 'POST', body: JSON.stringify(choice) }),
  /** Takes one of the retired legends earned in an ended season. It can't be changed. */
  claimLegend: (season: number, playerId: string) =>
    req<PlayerCard>('/season/legend', { method: 'POST', body: JSON.stringify({ season, playerId }) }),
  squad: () => req<SavedDefault>('/squad'),
  saveSquad: (body: LineupBody) =>
    req<{ ok: string }>('/squad', { method: 'PUT', body: JSON.stringify(body) }),
  createMatch: (mode: 'bot' | 'pvp') =>
    req<MatchDTO>('/matches', { method: 'POST', body: JSON.stringify({ mode }) }),
  match: (id: string) => req<MatchDTO>(`/matches/${id}`),
  /** Your answer to the open decision of a match played on calls. */
  submitCall: (id: string, body: CallBody) =>
    req<MatchDTO>(`/matches/${id}/calls`, { method: 'POST', body: JSON.stringify(body) }),
  /** Hands the rest of your calls to your captain once the result is settled. */
  finishMatch: (id: string) => req<MatchDTO>(`/matches/${id}/finish`, { method: 'POST' }),
  createRoom: () => req<MatchDTO>('/rooms', { method: 'POST' }),
  joinRoom: (code: string) => req<MatchDTO>('/rooms/join', { method: 'POST', body: JSON.stringify({ code }) }),
  cancelRoom: (id: string) => req<void>(`/rooms/${id}/cancel`, { method: 'POST' }),
  /** Joins whatever the code belongs to: a friendly room or a tournament lobby. */
  joinCode: (code: string) =>
    req<{ type: 'room' | 'tournament'; id: string }>('/join', { method: 'POST', body: JSON.stringify({ code }) }),
  tournaments: () => req<TournamentSummary[]>('/tournaments'),
  tournament: (id: string) => req<Tournament>(`/tournaments/${id}`),
  createTournament: (name: string) => req<Tournament>('/tournaments', { method: 'POST', body: JSON.stringify({ name }) }),
  startTournament: (id: string) => req<Tournament>(`/tournaments/${id}/start`, { method: 'POST' }),
  leaveTournament: (id: string) => req<void>(`/tournaments/${id}/leave`, { method: 'POST' }),
  autoplayTournament: (id: string) => req<Tournament>(`/tournaments/${id}/autoplay`, { method: 'POST' }),
  matches: () => req<MatchDTO[]>('/matches'),
  lockLineup: (id: string, body: LineupBody) =>
    req<MatchDTO>(`/matches/${id}/lineup`, { method: 'POST', body: JSON.stringify(body) }),
  leaderboard: (arena?: string) => req<LeaderRow[]>(`/leaderboard${arena ? `?arena=${arena}` : ''}`),
  records: (asked: RecordFilters) => req<Records>(`/records${filterQuery(asked)}`),
  traits: () => req<{ code: string; name: string; description: string }[]>('/traits'),
}

/**
 * Opens a match's live feed. Only its players may: a browser can't send the usual
 * sign-in header with a WebSocket, so the token goes along as a second protocol.
 */
export function openLive(matchId: string) {
  return new WebSocket(`${API_URL.replace(/^http/, 'ws')}/matches/${matchId}/live`, ['bearer', getToken() || 'none']) // an empty protocol would throw here
}
