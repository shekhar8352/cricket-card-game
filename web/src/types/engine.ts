export type Role = 'BAT' | 'WK' | 'AR' | 'BOWL'
export type BowlType = 'pace' | 'spin'
export type BatHand = 'right' | 'left'
export type Rarity = 'Bronze' | 'Silver' | 'Gold' | 'Legend'
export type Outcome =
  | 'dot' | 'one' | 'two' | 'three' | 'four' | 'six'
  | 'wicket' | 'wide' | 'noball' | 'bye'

export interface Attributes {
  technique: number
  power: number
  timing: number
  vs_pace: number
  vs_spin: number
  temperament: number
  running: number
  accuracy: number
  variation: number
  wicket_taking: number
  movement: number
  death_bowling: number
  catching: number
  ground_fielding: number
  throwing: number
  keeping: number
  stumping: number
  reflexes: number
}

export interface PlayerCard {
  id: string
  playerId: string
  name: string
  country: string
  role: Role
  batHand: BatHand
  bowlType: BowlType
  rarity: Rarity
  level: number
  xp: number
  xpToNext?: number
  levelCap?: number
  /** The level it can reach now: its cap, or less in a season's first weeks. */
  levelLimit?: number
  /** The last season it stayed trained in, 0 for never. */
  keptSeason?: number
  attrs: Attributes
  effective?: Attributes
  overall: number
  traits: string[]
  createdAt?: string
  /** Match-rating history; absent until the card has played. */
  form?: CardForm
  captaincy?: Captaincy
  captainRep?: number
  partners?: string[] | null
  /** A cricketer who can only be earned with a season's goals. */
  retired?: boolean
  /** The Fully Trained badge: this card was at its level limit when ratings changed. */
  fullyTrained?: boolean
  /** Training path (PathDef.id), empty for none. */
  path?: string
  /** The card's one change of path is used. */
  pathChanged?: boolean
}

/** A training path: which skills a card's levels raise most. */
export interface PathDef {
  id: string
  role: Role
  name: string
  blurb: string
  /** Main skills. */
  skills: (keyof Attributes)[]
  /** Percent of the gap to 99 a fully trained card closes, in the main skills and in the role's others. */
  main: number
  other: number
}

/** How a card would rate on a path ('' for even growth): at its level, and fully trained. */
export interface PathOption {
  id: string
  now: number
  full: number
}

export interface Captaincy {
  aggression: number
  tactics: number
  calm: number
  flair: number
  masterstroke: string
}

export interface MasterstrokeDef {
  code: string
  name: string
  description: string
  side: 'bat' | 'bowl'
  trigger: string
  effect: WeightDelta
  noPressure?: boolean
  earlyPress?: boolean
  tempBoost?: number
}

/** A tactic card: what it does to every ball of the over it's played in. */
export interface TacticCardDef {
  code: string
  name: string
  description: string
  side: 'bat' | 'bowl'
  /** The bowler the card needs for the over, if it needs one. */
  needs?: 'spin_bowler' | 'pace_bowler'
  /** When a squad has the card in its pool, in plain words. */
  unlock: string
  effect: WeightDelta
}

/** When card and beats are played in the same over, beats works at half strength. */
export interface CardCounterDef {
  card: string
  beats: string
  name: string
  description: string
}

/** One pair of calls in the odds preview. */
export interface OddsCell {
  /** The runs the middle half of overs bring. */
  runs: [number, number]
  /** Chance of at least one wicket, out of 10. */
  wicket: number
}

/** The odds with one of your cards played, or with none (""). Rows are batting calls, columns are fields. */
export interface CardOdds {
  card: string
  grid: OddsCell[][]
}

/** The momentum bar. Positive is towards home. */
export interface Momentum {
  bar: number
  /** Who holds an extra use of their masterstroke now. */
  charged: Record<'home' | 'away', boolean>
  /** Every finished over of the match, with the bar after it. */
  overs: { innings: number; over: number; bar: number; wonBy: 'home' | 'away' | ''; charged: 'home' | 'away' | '' }[]
}

export interface ConditionsDef {
  code: string
  name: string
  description: string
  chance: number
  paceBonus: number
  spinBonus: number
  batterBonus: number
  catchDrop: number
  seamEdges: number
}

/** A game plan for one innings: a batting or bowling call for every over. */
export interface BreakCallDef {
  code: string
  side: 'bat' | 'bowl'
  name: string
  description: string
  /** fixed: seq sets each over; read: the captain counters what they see; target_weak / match_ups adapt per over. */
  mode: 'fixed' | 'read' | 'target_weak' | 'match_ups'
  /** Per over: -1 defend, 0 balanced, 1 attack (fixed plans). */
  seq: number[]
  /** Opposing plans that hurt this one most. */
  weakness?: string
  bias: number[]
}

export interface SuperOverPicks {
  batters: string[]
  bowler: string
}

export interface MatchPause {
  kind: 'break' | 'super_over'
  deadline?: string | null
  role: 'chase' | 'defend'
  target: number
  conditions: ConditionsDef
  options?: BreakCallDef[]
  suggested?: string
  /** The plan picked before the match for this side; it carries on unless changed. */
  currentPlan?: string
  decided: boolean
  yourCall?: string
  opponentDecided: boolean
  suggestedPicks?: SuperOverPicks
}

export interface OpponentCaptain {
  cardId: string
  name: string
  rarity: Rarity
  country: string
  role: Role
  captaincy: Captaincy
  captainRep: number
  masterstroke: MasterstrokeDef
}

export interface Rivalry {
  bowler: string
  batter: string
  balls: number
  runs: number
  dismissals: number
}

export interface OverCall {
  over: number
  approach: Approach
  field: FieldPlan
  batRead: boolean
  fieldRead: boolean
  masterstroke?: string
  masterstrokeBy?: 'bat' | 'bowl'
}

export interface ResultExtras {
  streak?: Record<string, number>
  streakBonus?: Record<string, number>
  reads?: Record<string, number>
  repGained?: Record<string, number>
  boosted?: Record<string, boolean>
  rankBefore?: Record<string, ArenaRank>
  rankAfter?: Record<string, ArenaRank>
  /** "up", "down", "protected" (kept by the buffer) or "". */
  rankMove?: Record<string, string>
  newBest?: Record<string, boolean>
  /** Arenas reached for the first time: each earned a milestone card. */
  newArenas?: Record<string, string[]>
  /** Which placement match this was, 1 to 5. Not set for other matches or a tie. */
  placement?: Record<string, number>
  /** The season goals this match moved, for the winner. */
  goals?: Record<string, GoalStep[]>
}

/** How far a player is with a goal: `now` of the `of` times it asks for. */
export interface GoalStep {
  id: string
  /** What one win has to do. */
  text: string
  now: number
  of: number
}

/** What your trophies do after a match, with the streak bonus in the win. All 0 for a match from before your season's reset. */
export interface MatchStakes {
  win: number
  loss: number
  streak: number
  /** Which placement match this is, or 0. */
  placement: number
}

export interface CardForm {
  avg: number
  matches: number
  best: number
  recent: number[] // last 5, oldest first
}

export interface Shot {
  zone: string
  angle: number
  aerial: boolean
  distance: number
  leave?: boolean
}

export interface BallEvent {
  innings: number
  over: number
  ball: number
  seq: number
  bowlerId: string
  strikerId: string
  nonStrikerId?: string
  outcome: Outcome
  runs: number
  legal: boolean
  extras: { type?: string; runs?: number }
  shot: Shot
  chance?: { type: string; fielderId: string; converted: boolean }
  dismissal?: { type: string; bowlerId: string; fielderId?: string; text: string }
  fieldingSave?: boolean
  traitsTriggered?: string[]
  commentary: string
  approach?: Approach
  field?: FieldPlan
  pressure?: number
  matchup?: string
  counter?: string
  powerplay?: boolean
  freeHit?: boolean
  masterstroke?: string
  masterstrokeBy?: 'bat' | 'bowl'
  /** The bowling side's masterstroke when both sides play one in the over. */
  bowlStroke?: string
  /** The tactic card each side played this over, by code. */
  batCard?: string
  bowlCard?: string
  /** The name of the counter when one card halves the other. */
  cardCountered?: string
  /** On a close call: what the umpire gave, and what the side that could review it did. */
  review?: { kind: 'lbw' | 'caught_behind'; onFieldOut: boolean; cue: string; by: 'home' | 'away'; reviewed: boolean; overturned: boolean }
  chemistry?: number
  rivalry?: boolean
  score: number
  wickets: number
}

/** One rung of the trophy road: an arena division ("Gold II"). */
export interface TrophyStep {
  arena: string
  /** 3 = III (entry) .. 1 = I (top of the arena); 0 for the top arena. */
  division: number
  label: string
  minTrophy: number
}

/** Where a player stands: arena held, division, next step and buffer protection. */
export interface ArenaRank extends TrophyStep {
  arenaIndex: number
  trophies: number
  next?: TrophyStep
  /** Below the arena floor but kept in it by the trophy buffer. */
  protected: boolean
  /** Dropping below this count loses the arena (0 in Bronze). */
  demoteBelow: number
}

export interface User {
  id: string
  username: string
  trophies: number
  arena: string
  nextArena?: string
  nextArenaMin?: number
  arenaRank?: ArenaRank
  bestTrophies?: number
  bestRank?: ArenaRank
  bestAt?: string | null
}

export interface TrophyProgress {
  road: TrophyStep[]
  buffer: number
  start: number
  /** Oldest first. A season's reset has no match, and the number of the season it started (0 for a match). */
  history: { matchId: string; at: string; delta: number; trophies: number; season: number }[]
  rank: ArenaRank
  best: number
}

export interface MatchDTO {
  id: string
  status: string
  isBot: boolean
  /** "friendly" (rooms) and "tournament" matches award no trophies, cards or XP. */
  mode?: 'ranked' | 'friendly' | 'tournament'
  /** Tournament matches: which tournament, and the stage (league, qualifier1, eliminator, qualifier2, final). */
  tournamentId?: string
  tournamentName?: string
  stage?: string
  /** While a friendly room waits for a guest: the code to share and when it closes. */
  roomCode?: string
  roomExpiresAt?: string
  opponent: { name: string; trophies: number | null }
  homeLineup?: LineupDTO
  awayLineup?: LineupDTO
  pitch?: PitchDef
  opponentCaptain?: OpponentCaptain | null
  pause?: MatchPause | null
  rivalries?: Rivalry[] | null
  /** Match rating (3.0–10.0) for every card in a finished match. */
  ratings?: Record<string, number> | null
  /** XP each of your cards earned from this match. */
  xpEarned?: Record<string, number> | null
  /** In a player-vs-player match: when your lineup will be auto-locked with your default. */
  lineupDeadline?: string | null
  toss?: { winnerSide: string; decision: string }
  result?: {
    innings: InningsResult[]
    balls: BallEvent[]
    winner: string
    margin: string
    playerOfMatch: string
    pitch?: Pitch
    conditions?: string
    breakCalls?: Record<string, string>
    superOver?: {
      innings: InningsResult[]
      picks: Record<string, SuperOverPicks>
      winner: string
      decider: string
    }
    extras?: ResultExtras
  }
  ballLog?: BallEvent[]
  /** Before a ranked match in a season ends. Missing from lists of matches. */
  stakes?: MatchStakes | null
  trophyDeltaHome?: number
  trophyDeltaAway?: number
  rewards?: PlayerCard[]
  /** Training XP this match paid you; 0 for a loss and for wins from before training XP. */
  trainingXpEarned?: number
  youAreHome: boolean
  homeUserId: string
  awayUserId?: string
  winnerUserId?: string
  createdAt: string
  /** 2 = played on calls, over by over; 1 or missing = the old flow. */
  flowVersion?: number
  /** The open decision as you see it; null when nothing waits on you or the match isn't on calls. */
  pending?: PendingCall | null
  /** You may hand the rest of your calls to your captain: the result is settled. */
  canFinish?: boolean
  /** Why your calls now go to your captain: you finished the match, missed calls in a row, or left it idle. Empty while you make your own. */
  captainPlays?: '' | 'finish' | 'missed' | 'idle'
  /** Home's win chance after every ball of the main match, in ball-log order. */
  homeWin?: number[] | null
  /** Overs where the bot read the call you left to your captain. */
  botReads?: OverRef[] | null
  /** The tactic cards each side still holds this innings. Both players see both. */
  hands?: Record<'home' | 'away', string[]> | null
  /** Whether each side still has its review this innings. */
  reviewsLeft?: Record<'home' | 'away', boolean> | null
  momentum?: Momentum | null
}

export interface OverRef {
  innings: number
  over: number
}

/** The open decision in a match played on calls. Never carries the other side's call. */
export interface PendingCall {
  seq: number
  kind: 'over' | 'next_batter' | 'review'
  innings: number
  over: number
  /** Legal balls bowled in the over so far. */
  ball: number
  deadline?: string | null
  /** It's your call and you haven't made it. */
  yourTurn: boolean
  answered: boolean
  /** The other side has answered, or has nothing to answer. */
  opponentAnswered: boolean
  /** Who bowls the over being called. */
  bowler?: string
  /** The batter on strike for the over being called. */
  striker?: string
  approaches?: Approach[]
  fields?: FieldPlan[]
  /** Who may bowl the over after this one (bowling side). */
  nextBowlers?: string[]
  /** Batters not yet in, in batting order (next_batter, batting side). */
  batters?: string[]
  /** The close call waiting (review): both players see it, only its side answers. */
  review?: PendingReview
  captainCall?: { approach?: Approach; field?: FieldPlan; nextBowler?: string; stroke?: boolean; card?: string }
  /** The tactic cards you can play this over. */
  cards?: string[]
  /** What the over may bring, for you alone, while it's your turn. */
  odds?: CardOdds[]
  /** Your captain's masterstroke code when you may play it this over. */
  stroke?: string
  /** A bot match: the bot may read a call left to your captain. */
  botMayRead?: boolean
}

/** A close call the umpire has given, before the side that may review it decides. */
export interface PendingReview {
  side: 'home' | 'away'
  /** The ball as the umpire gave it; it joins the ball log once the review is decided. */
  ball: BallEvent
  kind: 'lbw' | 'caught_behind'
  onFieldOut: boolean
  /** What the replay seems to show; it isn't always right. */
  cue: string
}

/** POST /matches/{id}/calls. */
export interface CallBody {
  seq: number
  captain?: boolean
  approach?: Approach
  field?: FieldPlan
  nextBowler?: string
  stroke?: boolean
  /** The tactic card to play this over. */
  card?: string
  batter?: string
  /** Whether to review the close call; both yes and no are sent. */
  review?: boolean
}

export interface InningsResult {
  battingSide: string
  bowlingSide: string
  runs: number
  wickets: number
  balls: number
  byes: number
  wides: number
  noBalls: number
  batters: { cardId: string; runs: number; balls: number; fours: number; sixes: number; dismissal?: { text: string }; notOut: boolean }[]
  bowlers: { cardId: string; overs: number; balls: number; runs: number; wickets: number }[]
  fielders: { cardId: string; catches: number; stumpings: number; runOuts: number; drops: number; runsSaved: number; isKeeper: boolean }[]
  calls?: OverCall[]
}

export interface LeaderRow {
  rank: number
  id: string
  username: string
  trophies: number
  arena: string
  division?: string
  protected?: boolean
  best?: number
  me: boolean
}

/** A player's place on one of the nine boards. Which figures it has depends on the board. */
export interface BoardPlace {
  place: number
  id: string
  username: string
  me: boolean
  matches: number
  runs: number
  balls: number
  wickets: number
  sixes?: number
  /** Won by this many runs. */
  by?: number
  /** Whose score or spell it was. */
  cricketer?: { name: string }
}

export interface Board {
  key: 'total' | 'score' | 'spell' | 'win' | 'runs' | 'wickets' | 'sixes' | 'rate' | 'economy'
  /** The first ten, best first. */
  top: BoardPlace[]
  /** Your place when it's outside them. */
  you?: BoardPlace
  /** Matches you lack for a board of rates. */
  needs?: number
}

/** All players compared over their ranked matches. Up to a minute old. */
export interface Records {
  boards: Board[]
  /** Matches needed for a board of rates. */
  needed: number
  counted: number
  played: number
  /** Older matches are still being counted. */
  filling: boolean
  /** The one running, or 0. */
  season: number
  /** So far, newest first. */
  seasons: number[]
}

export interface StatPlayer {
  playerId: string
  name: string
  country: string
  role: Role
  rarity: Rarity
  matches: number
  avgRating: number
}

export interface TeamScore {
  /** Only in your own stats: nobody else can open the match. */
  matchId?: string
  runs: number
  wickets: number
  balls: number
  opponent: string
  playedAt: string
}

/** A season in which a player finished enough goals for a retired legend. `all`: every one of them. */
export interface GoalMark { season: number; all: boolean }

export interface AccountStats {
  /** rank: null for a player who isn't on the season's leaderboard. season: null outside one. founder: has the Founder badge. */
  account: User & { createdAt: string; rank: number | null; totalPlayers: number; season: number | null; founder: boolean; goalMarks: GoalMark[] }
  collection: {
    total: number
    byRarity: Record<Rarity, number>
    byRole: Record<Role, number>
    best?: PlayerCard
  }
  stats: {
    summary: {
      played: number
      won: number
      lost: number
      tied: number
      winRate: number
      currentStreak: number
      bestWinStreak: number
      vsBots: number
      vsPlayers: number
      trophiesWon: number
      trophiesLost: number
      teamRuns: number
      wicketsTaken: number
      fours: number
      sixes: number
      highestTotal?: TeamScore
      lowestTotal?: TeamScore
      bestBowlingEffort?: TeamScore
      form: ('W' | 'L' | 'T')[]
    }
    batting: (StatPlayer & { innings: number; runs: number; balls: number; fours: number; sixes: number; outs: number; highScore: number; highNotOut: boolean; average: number; strikeRate: number })[]
    bowling: (StatPlayer & { innings: number; balls: number; runs: number; wickets: number; bestWickets: number; bestRuns: number; economy: number; average: number })[]
    fielding: (StatPlayer & { catches: number; stumpings: number; runOuts: number; total: number })[]
    playerOfMatch: (StatPlayer & { awards: number })[]
    rated: (StatPlayer & { bestRating: number })[]
  }
}

/** Another player's public profile (opened from the leaderboard). */
export interface PublicProfile extends AccountStats {
  me: boolean
  /** Their saved default seven, cards in batting order; null if none saved. */
  squad: { cards: PlayerCard[]; battingOrder: string[]; bowlingPlan: string[]; captainId?: string | null } | null
}

export type Approach = 'defend' | 'balanced' | 'attack'
export type FieldPlan = 'defend' | 'balanced' | 'attack'
export type Pitch = 'balanced' | 'green' | 'dusty' | 'flat'

export interface Tactics {
  batApproach: Approach[] // one per phase: powerplay (overs 1-2), middle (3-4), death (5)
  fieldPlan: FieldPlan[] // one per over
}

export interface LineupDTO {
  cards: PlayerCard[]
  locked: boolean
  battingOrder?: string[]
  bowlingPlan?: string[]
  tossPref?: string
  captainId?: string
  batPlan?: string
  bowlPlan?: string
}

export interface PitchDef {
  code: Pitch
  name: string
  description: string
  tip: string
  paceBonus: number
  spinBonus: number
  spinWearBonus: number
  batterBonus: number
  extraSeamEdges: number
  par: number
}


export interface WeightDelta {
  dot: number
  one: number
  two: number
  four: number
  six: number
  wicket: number
}

export interface EngineModel {
  format: { overs: number; ballsPerOver: number; maxWickets: number }
  baseWeights: Record<Outcome, number>
  skillCurve: { scale: number; width: number }
  phases: string[]
  approachEffects: Partial<Record<Approach, WeightDelta>>
  fieldEffects: Partial<Record<FieldPlan, WeightDelta>>
  counters: { approach: Approach; field: FieldPlan; name: string; effect: WeightDelta; why: string }[]
  matrix: { approach: Approach; field: FieldPlan; runs: number; wickets: number }[]
  pitches: PitchDef[]
  pressure: { startsAt: number; max: number }
  /** How the neutral ball changes through the innings. Missing from servers before Phase 3. */
  ballShape?: {
    /** Wicket weight of the neutral ball in each phase (powerplay, middle, death); baseWeights carries the middle's. */
    baseWicketByPhase: number[]
    setBatterAt: number
    setBatterEffect: WeightDelta
    /** Last over, or a chase needing more than 12 an over. */
    deathEffect: WeightDelta
    /** Added to the pressure's wicket weight in the last over or a tight chase. */
    pressureDeathExtra: number
    /** Above this, each extra point of wicket weight counts half. */
    wicketKnee: number
    /** No ball's wicket weight goes above this. */
    wicketMax: number
    /** At the death the bowler's skill moves by deathBowlingWeight per point of Death bowling above or below deathBowlingFrom. */
    deathBowlingFrom: number
    deathBowlingWeight: number
  }
  matchup: { weakBelow: number; strongAtLeast: number; weakEffect: WeightDelta; strongEffect: WeightDelta }
  traits: { code: string; name: string; description: string }[]
  arenas: { name: string; minTrophy: number }[]
  /** Bots' skills are multiplied by this in each arena. */
  arenaBoost: Record<string, number>
  trophyRules: { buffer: number; divisions: number; road: TrophyStep[]; milestoneFloor: Record<string, string> }
  progression: {
    rewardCardsPerWin: number
    rewardOdds: Record<string, { Bronze: number; Silver: number; Gold: number; Legend: number }>
    lossXP: number
    xpPerLevel: number
    /** Percent of the gap to 99 that a fully trained card has closed. */
    growthShare: number
    /** Every training path, grouped by role. */
    paths?: PathDef[]
    /** Training XP a win pays. */
    winTrainingXP: number
    levelCaps: Record<Rarity, number>
    performanceXP: { min: number; perPoint: number; fromRating: number }
    /** Sacrifice XP: base x growth^(overall - from) x affinity[sacrificed role][target role], at least min; copies use sameMult instead of affinity. */
    sacrificeXP: { base: number; from: number; growth: number; min: number; sameMult: number; affinity: Record<Role, Record<Role, number>> }
    maxSacrifices: number
  }
  /** The rules for seasons, once one is announced. */
  season?: {
    now: SeasonState['now']
    next: SeasonState['next']
    weeks: number
    /** Cards a player keeps, and the places for them. A lower rarity can fill a higher one's place. */
    size: number
    rolePlaces: Record<Role, number>
    rarityPlaces: Record<Rarity, number>
    /** The highest level in week 1, week 2 and so on. After that a card's own cap counts. */
    weekLimits: number[]
    /** The most Legends a bot fields in those weeks. */
    botLegends: number
    /** Season 1 only. */
    creditShare: number
    creditMax: number
    trophies: {
      /** A win and the matching loss add up to this. */
      exchange: number
      /** What a match pays with this many more trophies than the opponent. */
      examples: { lead: number; win: number; loss: number }[]
      /** The most trophies a bot counts as having. */
      botCeiling: number
      /** Streaks pay trophies only below this. */
      streakBelow: number
      /** At a new season trophies above resetLine are halved, and those above resetCap don't count. */
      resetLine: number
      resetCap: number
      starts: { before: number; after: number }[]
      placementSteps: number[]
      /** How often the same two players can meet in ranked matches. */
      maxMeetings: number
      meetingHours: number
    }
    /** Every goal, and how many earn a retired legend. Servers before season goals don't send these two. */
    goals?: { need: number; list: { id: string; week: number; times: number; text: string }[] }
    /** The retired legends of the season being played, or else of the one announced. */
    legends?: PlayerCard[]
  } | null
  ratings: RatingRules
  captain: CaptainRules
  masterstrokes: MasterstrokeDef[]
  tacticCards?: TacticCardDef[]
  cardCounters?: CardCounterDef[]
  tacticHand?: { size: number; captainPlayBase: number; captainPlayTacticsDivisor: number }
  /** The share of overs below the low and the high end of the runs shown. */
  oddsPreview?: { runsLow: number; runsHigh: number }
  /** What wins an over, and how a captain spends the extra masterstroke use. */
  momentum?: { max: number; runsAbovePar: number; runsBelowPar: number; wickets: number; captainPlayBase: number; captainPlayTacticsDivisor: number }
  /** How often umpires and replays are right, and how a captain decides. */
  reviews?: {
    closeDotShare: number; umpireWrongOut: number; umpireWrongNotOut: number; cueRight: number
    appealLbwSpin: number; appealLbwPace: number; captainReviewBase: number; captainReviewTacticsDivisor: number
  }
  winChance?: { method: string; settledLow: number; settledHigh: number; shownMin: number; shownMax: number }
  calls?: { botReadShare: number; overCallGraceSeconds: number; nextBatterGraceSeconds: number; reviewGraceSeconds?: number; reviewAppealSeconds?: number; botIdleMinutes: number; missedInARow: number }
  breakCalls: BreakCallDef[]
  plans?: { chaseOverrideRRR: number }
  conditions: ConditionsDef[]
  chemistry: ChemistryRules
  powerplay: { overs: number; effect: WeightDelta; defendFieldScale: number; boundarySaves: boolean }
  freeHit: WeightDelta
  rival: { dismissals: number; effect: WeightDelta }
  superOver: { batters: number; wickets: number; graceSeconds: number }
  pause: { breakGraceSeconds: number; lineupGraceSeconds: number }
  streak: { bonus: Record<string, number>; boostAt: number }
  reputation: { perMatch: number; perWin: number; readsPerPoint: number; max: number; perTactics: number; maxTactics: number }
}

export interface CaptainRules {
  aggressionDivisor: number
  readBonus: number
  tempBase: number
  tempFlairDivisor: number
  tempTacticsDivisor: number
  tempMin: number
  judgementBase: number
  judgementScale: number
  repPerTactics: number
  repMaxBonus: number
  calmDivisor: number
  armbandTemperament: number
  readTheBattersBonus: number
}

export interface ChemistryRules {
  sameCountry: number
  knownPartnership: number
  maxLink: number
  singlesPerLink: number
  dotsPerLink: number
  runUpgradePerLink: number
  runOutCutPerLink: number
}

export interface Streak {
  current: number
  /** Whether wins in a row pay trophies: not in placement matches, nor high up in a season. */
  pays: boolean
  nextWinBonus: number
  boostAt: number
  nextWinBoosted: boolean
}

export interface RatingRules {
  base: number
  min: number
  max: number
  parRunsPerBall: number
  batPerRunAbovePar: number
  batPerRun: number
  duck: number
  cheapDismissal: number
  cheapBelow: number
  notOutBonus: number
  notOutMinRuns: number
  bowlPerWicket: number
  bowlPerRunBelowPar: number
  catch: number
  stumping: number
  runOut: number
  drop: number
  save: number
  win: number
  playerOfMatch: number
}

export interface TrainResult {
  xpGained: number
  levelBefore: number
  levelAfter: number
  xpAfter: number
  xpToNext: number
  wasted: number
  overallBefore: number
  overallAfter: number
  levelCap: number
  /** Training XP spent, part of xpGained, and what is left of the balance. */
  trainingXpUsed: number
  trainingXpLeft: number
}

export interface OddsRequest {
  batterRating: number
  batterVs?: number
  bowlerRating: number
  bowlType: BowlType
  approach: Approach
  field: FieldPlan
  pitch: Pitch
  over: number
  innings: 1 | 2
  pressure: number
  wickets: number
  need?: number
}

export interface OddsResult {
  odds: Record<Outcome, number>
  weights: Record<Outcome, number>
  factors: { name: string; effect: WeightDelta }[]
  skillGap: number
  skillShift: number
  runsPerBall: number
  wicketChance: number
  matchup?: string
}

export interface TournamentUser {
  userId: string
  username: string
}

export interface TournamentRow {
  userId: string
  username: string
  played: number
  won: number
  lost: number
  tied: number
  points: number
  nrr: number
  position: number
}

export interface TournamentFixture {
  id: string
  stage: string
  label: string
  status: string
  home: TournamentUser
  away?: TournamentUser
  /** "home", "away", or "" when you're not playing in it. */
  yourSide: string
  score?: Record<string, string>
  margin?: string
  winnerUserId?: string
  /** A knockout still tied after the Super Over: the higher league finisher went through. */
  wonOnTable?: boolean
}

export interface TournamentAward {
  code: string
  title: string
  blurb: string
  userId: string
  username: string
  cardId?: string
  cardName?: string
  playerId?: string
  rarity?: string
  role?: string
  value: string
  detail?: string
}

export interface Tournament {
  id: string
  name: string
  code: string
  status: 'LOBBY' | 'LEAGUE' | 'PLAYOFFS' | 'COMPLETE' | 'CANCELLED'
  format: 'final' | 'playoffs'
  hostUserId: string
  youAreHost: boolean
  youAreIn: boolean
  createdAt: string
  startedAt?: string | null
  completedAt?: string | null
  players: (TournamentUser & { trophies: number })[]
  minPlayers: number
  maxPlayers: number
  playoffsFrom: number
  qualifiers: number
  table: TournamentRow[]
  leagueDone: boolean
  matches: TournamentFixture[]
  pointsWin: number
  pointsTie: number
  honours?: {
    champion: TournamentUser
    runnerUp: TournamentUser
    placings: TournamentUser[]
    awards: TournamentAward[]
  }
}

export interface TournamentSummary {
  id: string
  name: string
  status: Tournament['status']
  format?: Tournament['format'] | null
  players: number
  createdAt: string
  yourOpenMatches: number
  youAreHost: boolean
}

/** Seasons as every page sees them. */
export interface SeasonState {
  /** The season being played: null before Season 1. */
  now: { number: number; week: number; start: string; end: string; levelLimit: number; nextLimit: { level: number; at: string } | null } | null
  /** The next season: null until three weeks before it starts. */
  next: { number: number; startsAt: string } | null
  /** The player has to choose their 14 before they can play. */
  owes: boolean
  /** Placement matches finished, how many there are, and the trophies the next one moves. Null for a player with none to play. */
  placement: { played: number; of: number; step: number } | null
  /** Goals finished this season, how many earn a retired legend, and how many there are. Null outside a season. */
  goals: GoalCount | null
  /** The ended seasons with a retired legend to choose now. Servers before season goals don't send it. */
  claims?: number[]
}

export interface GoalCount { done: number; need: number; total: number }

/** The three retired legends of an ended season, one of which the player can choose. */
export interface LegendClaim {
  season: number
  legends: PlayerCard[]
  /** The cricketers among them the player has a card of. */
  owned: string[]
}

/** What the season page needs. The choice of 14 is for the current season if one is owed, otherwise the next. */
export interface SeasonView extends SeasonState {
  suggestion: { cardIds: string[]; keepIds: string[] } | null
  /** Cards that can't stay trained, because they did last season. */
  barred: string[]
  /** Percent of the XP in reset and lost cards that is paid back, and the most it can be. 0 after Season 1. */
  creditShare: number
  creditMax: number
  trainingXp: number
  /** Your trophies now and at the start of the season. Null when there is nothing to choose. */
  trophies: { before: number; after: number } | null
  /** Every week of the season being played. The goals are null until the week opens. */
  weeks: { week: number; opensAt: string; goals: GoalStep[] | null }[]
  /** The retired legends on offer this season, or else in the one announced. */
  legends: PlayerCard[]
  /** Servers before season goals don't send it. */
  toClaim?: LegendClaim[]
}

/** A player's 14. It names every card they own, so none is lost that they didn't see. */
export interface SeasonChoice {
  season: number
  cardIds: string[]
  keepIds: string[]
  loseIds: string[]
  /** The suggested 14, unchanged. */
  auto: boolean
}

export interface SeasonOutcome {
  credit: number
  xpDropped: number
  /** Cards that stay trained, go back to level 1, and are lost. */
  kept: number
  reset: number
  lost: number
  trophiesBefore: number
  trophiesAfter: number
}

/** Balls added up: runs, legal balls, wickets, dots, fours and sixes. The server leaves out zeros. */
export interface Tally {
  r?: number
  b?: number
  w?: number
  d?: number
  4?: number
  6?: number
}

/** How a set of matches went. */
export interface Results {
  matches: number
  won: number
  lost: number
  tied: number
}

/** The same with the team's own batting and bowling. */
export interface SplitRecord extends Results {
  bat: Tally
  bowl: Tally
}

/** The team's batting or bowling. Pace and spin are what it faced, or what it bowled. */
export interface SplitSide {
  phases: [Tally, Tally, Tally]
  pace: Tally
  spin: Tally
}

export interface Recent {
  at: string
  outcome: 'W' | 'L' | 'T'
  bat: Tally
  bowl: Tally
}

/** A cricketer's batting or bowling. Only batting has pace and spin. */
export interface SplitSkill {
  innings: number
  all: Tally
  pace?: Tally
  spin?: Tally
  pitches: Partial<Record<Pitch, Tally>>
}

export interface SplitCricketer {
  playerId: string
  name: string
  country: string
  role: Role
  bat?: SplitSkill
  bowl?: SplitSkill
}

/** The ranked matches that fit the filters, added up. */
export interface Splits {
  username: string
  /** Matches added up so far, of all those played. Neither depends on the filters. */
  counted: number
  played: number
  /** The seasons so far, newest first. */
  seasons: number[]
  total: SplitRecord
  batting: SplitSide
  bowling: SplitSide
  /** Only what occurred is here. */
  pitches: Partial<Record<Pitch, SplitRecord>>
  order: Partial<Record<'first' | 'second', SplitRecord>>
  opponents: Partial<Record<'bots' | 'players', SplitRecord>>
  /** The last 59 at most, oldest first. */
  recent: Recent[]
  cricketers: SplitCricketer[]
}

/** The overs in which one of your calls met one of theirs: an approach and a field, whichever side batted. */
export interface Meeting {
  mine: Approach | FieldPlan
  theirs: Approach | FieldPlan
  /** You called it, not your captain. Overs of the same pair by each come apart. */
  own: boolean
  overs: number
  tally: Tally
}

/** The tactics of your own ranked matches that fit the filters, added up. Nobody else can ask for them. */
export interface TacticsSplits {
  /** As in Splits, but counted here only once a match's calls are. */
  counted: number
  played: number
  /** Those with over calls. The oldest have none. */
  matches: number
  batting: Meeting[]
  bowling: Meeting[]
  /** By the number of good reads in a match. */
  reads: Record<string, Results>
  cards: Used[]
  strokes: Used[]
  /** Without those left to the captain. */
  plans: Plan[]
  captains: Led[]
  paths: OnPath[]
}

/** A tactic card or masterstroke, when batting or when bowling. */
export interface Used {
  code: string
  bat: boolean
  overs: number
  /** Overs you called, not your captain. */
  own: number
  tally: Tally
  /** A match counts once, however often it was played there. */
  results: Results
}

/** A game plan for an innings, batting or bowling. */
export interface Plan {
  code: string
  bat: boolean
  results: Results
}

/** A cricketer as captain. */
export interface Led {
  playerId: string
  /** Empty for one the game no longer has. */
  name: string
  /** Of the match ratings. */
  ratingSum: number
  results: Results
}

/** The cards of one role on one training path. */
export interface OnPath {
  role: Role
  path: string
  /** One card in two matches is two. */
  cards: number
  ratingSum: number
  /** The matches with at least one of them. */
  results: Results
}
