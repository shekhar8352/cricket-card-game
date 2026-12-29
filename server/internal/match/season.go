package match

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/sudhanshushekhar/cricket-card-game/internal/bot"
	"github.com/sudhanshushekhar/cricket-card-game/internal/engine"
	"github.com/sudhanshushekhar/cricket-card-game/internal/season"
	"github.com/sudhanshushekhar/cricket-card-game/internal/seedcatalog"
	"github.com/sudhanshushekhar/cricket-card-game/internal/store"
	"github.com/sudhanshushekhar/cricket-card-game/internal/trophy"
)

// SeasonNow is the season being played.
type SeasonNow struct {
	Number     int        `json:"number"`
	Week       int        `json:"week"`
	Start      time.Time  `json:"start"`
	End        time.Time  `json:"end"`
	LevelLimit int        `json:"levelLimit"`
	NextLimit  *NextLimit `json:"nextLimit"` // null once cards can reach their own maximum
}

type NextLimit struct {
	Level int       `json:"level"`
	At    time.Time `json:"at"`
}

type SeasonNext struct {
	Number   int       `json:"number"`
	StartsAt time.Time `json:"startsAt"`
}

// SeasonState is what every page needs to know about seasons.
type SeasonState struct {
	Now  *SeasonNow  `json:"now"`  // null before Season 1
	Next *SeasonNext `json:"next"` // null until three weeks before it starts
	Owes bool        `json:"owes"` // the player has to choose their 14 for Now
	// Placement is null for a player with no placement matches to play.
	Placement *PlacementNow `json:"placement"`
	Goals     *GoalCount    `json:"goals"`  // null outside a season
	Claims    []int         `json:"claims"` // the seasons with a retired legend to choose now
}

// PlacementNow is how far a player is with a season's placement matches.
type PlacementNow struct {
	Played int `json:"played"`
	Of     int `json:"of"`
	Step   int `json:"step"` // trophies the next one moves, up or down
}

// SeasonView is what the page for choosing needs. Suggestion and Barred are for
// the season being chosen: the current one if the player owes a choice,
// otherwise the next.
type SeasonView struct {
	SeasonState
	Suggestion  *SeasonSuggestion `json:"suggestion"` // null when there is nothing to choose, or no legal 14 yet
	Barred      []string          `json:"barred"`     // cards that can't stay trained, as they did last season
	CreditShare int               `json:"creditShare"`
	CreditMax   int               `json:"creditMax"`
	TrainingXP  int               `json:"trainingXp"`
	Trophies    *SeasonTrophies   `json:"trophies"` // null when there is nothing to choose
	Weeks       []GoalWeek        `json:"weeks"`    // the goals of the season being played
	Legends     []engine.Card     `json:"legends"`  // what its goals can earn, or those of the season announced
	ToClaim     []LegendClaim     `json:"toClaim"`  // the details of Claims
}

// SeasonTrophies is what a reset does to a player's trophies.
type SeasonTrophies struct {
	Before int `json:"before"`
	After  int `json:"after"`
}

type SeasonSuggestion struct {
	CardIDs []string `json:"cardIds"`
	KeepIDs []string `json:"keepIds"`
}

// SeasonChoice is a player's answer. It names every card they own, so that no
// card can be lost that wasn't on the list they confirmed.
type SeasonChoice struct {
	Season  int      `json:"season"`
	CardIDs []string `json:"cardIds"` // the 14, or fewer
	KeepIDs []string `json:"keepIds"` // the ones among them that stay trained
	LoseIDs []string `json:"loseIds"` // every other card, lost for good
	Auto    bool     `json:"auto"`    // the player tapped "Pick for me"
}

type SeasonOutcome struct {
	Credit    int `json:"credit"`    // training XP paid back
	XPDropped int `json:"xpDropped"` // unspent training XP that is lost
	Kept      int `json:"kept"`      // cards that stay trained
	Reset     int `json:"reset"`
	Lost      int `json:"lost"`

	TrophiesBefore int `json:"trophiesBefore"`
	TrophiesAfter  int `json:"trophiesAfter"`
}

// SeasonRefusal is a choice that can't be accepted, with a reason for the
// player. Stale means the page is out of date, not that a rule was broken.
type SeasonRefusal struct {
	Msg   string
	Stale bool
}

func (e *SeasonRefusal) Error() string { return e.Msg }

func stale(format string, args ...any) error {
	return &SeasonRefusal{Msg: fmt.Sprintf(format, args...), Stale: true}
}

func refuse(format string, args ...any) error {
	return &SeasonRefusal{Msg: fmt.Sprintf(format, args...)}
}

// OwesChoice reports whether the player still has to choose their 14 for the
// season being played, which is returned too. It is zero before Season 1.
func (s *Service) OwesChoice(ctx context.Context, user store.User) (season.Season, bool, error) {
	return s.owesAt(ctx, user, time.Now())
}

func (s *Service) owesAt(ctx context.Context, user store.User, t time.Time) (season.Season, bool, error) {
	now, on := s.Store.Season.At(t)
	if !on {
		return now, false, nil
	}
	last, err := s.Store.LastSeason(ctx, user.ID)
	return now, store.OwesSeason(now, user.CreatedAt, last), err
}

// mustHaveChosen refuses a player who has to choose their 14 before they can play.
func (s *Service) mustHaveChosen(ctx context.Context, user store.User, t time.Time) error {
	now, owes, err := s.owesAt(ctx, user, t)
	if err == nil && owes {
		return stale("Choose your 14 for Season %d first", now.Number)
	}
	return err
}

// playable is the cards a player can field at t. For one who still has to choose
// their 14, that is the suggested 14 as the reset would leave it. It is worked
// out for this team alone: none of their cards change.
func (s *Service) playable(ctx context.Context, user store.User, t time.Time) ([]engine.Card, error) {
	now, owes, err := s.owesAt(ctx, user, t)
	if err != nil {
		return nil, err
	}
	if owes {
		if err := s.ensureSeven(ctx, user); err != nil {
			return nil, err
		}
	}
	rows, err := s.Store.CardsForUser(ctx, user.ID)
	if err != nil || !owes {
		return engineCards(rows), err
	}
	owned := engineCards(rows)
	chosen, kept, ok := season.AutoPick(owned, barredCards(rows, now.Number))
	if !ok {
		return nil, errors.New("not enough cards to field a team")
	}
	var out []engine.Card
	for _, c := range owned {
		if !slices.Contains(chosen, c.ID) {
			continue
		}
		if !slices.Contains(kept, c.ID) {
			c.Level, c.XP, c.Path = 1, 0, ""
		}
		out = append(out, c)
	}
	return out, nil
}

// placementAt is the player's placement matches for the season running at t, nil
// if they have none left to play.
func (s *Service) placementAt(ctx context.Context, user store.User, t time.Time) (*PlacementNow, error) {
	now, on := s.Store.Season.At(t)
	if !on {
		return nil, nil
	}
	row, err := s.Store.SeasonRow(ctx, user.ID, now.Number)
	if err != nil || row == nil || row.Placed >= len(trophy.PlacementSteps) {
		return nil, err
	}
	return &PlacementNow{Played: row.Placed, Of: len(trophy.PlacementSteps), Step: trophy.PlacementSteps[row.Placed]}, nil
}

// botLimits hold bots back in the weeks when players' cards are held back. The
// bots in placement matches stay at week 1's limits whenever they are played,
// because the player's cards have just gone back to level 1.
func (s *Service) botLimits(ctx context.Context, user store.User) (bot.Limits, error) {
	t := time.Now()
	now, on := s.Store.Season.At(t)
	if !on {
		return bot.Limits{}, nil
	}
	p, err := s.placementAt(ctx, user, t)
	if err != nil {
		return bot.Limits{}, err
	}
	if p != nil {
		now.Week = 1
	}
	out := bot.Limits{Trophies: trophy.BotCeiling}
	if _, _, limited := now.NextLimit(); limited {
		out.Level, out.Legends = now.LevelLimit(), season.RarityPlaces[0].Total
	}
	return out, nil
}

// SeasonState is the season, the next one, and whether the player owes a choice.
func (s *Service) SeasonState(ctx context.Context, user store.User) (SeasonState, error) {
	out, _, err := s.stateWithGoals(ctx, user, time.Now())
	return out, err
}

// stateWithGoals also returns the player's goals in every season, empty outside
// a season.
func (s *Service) stateWithGoals(ctx context.Context, user store.User, t time.Time) (SeasonState, map[int]map[string]int, error) {
	now, owes, err := s.owesAt(ctx, user, t)
	if err != nil {
		return SeasonState{}, nil, err
	}
	out := SeasonDates(s.Store.Season, t)
	out.Owes, out.Claims = owes, []int{}
	if out.Now == nil {
		return out, nil, nil
	}
	if out.Placement, err = s.placementAt(ctx, user, t); err != nil {
		return out, nil, err
	}
	progress, err := s.Store.GoalProgress(ctx, user.ID)
	if err != nil {
		return out, nil, err
	}
	out.Goals = &GoalCount{Done: season.Finished(progress[now.Number]), Need: season.GoalsNeeded, Total: len(season.Goals)}
	if !owes { // the 14 come first
		out.Claims, err = s.legendsToClaim(ctx, user.ID, now, progress)
	}
	return out, progress, err
}

// SeasonDates is the season running at t and the next one, the same for everyone.
func SeasonDates(c season.Calendar, t time.Time) (out SeasonState) {
	if now, on := c.At(t); on {
		out.Now = &SeasonNow{Number: now.Number, Week: now.Week, Start: now.Start, End: now.End, LevelLimit: now.LevelLimit()}
		if level, at, ok := now.NextLimit(); ok {
			out.Now.NextLimit = &NextLimit{level, at}
		}
	}
	if n, at, ok := c.Next(t); ok {
		out.Next = &SeasonNext{n, at}
	}
	return out
}

// SeasonFor is everything the page for choosing shows. A player who owes a
// choice but can't field seven within the limits gets the missing cards here.
func (s *Service) SeasonFor(ctx context.Context, user store.User) (SeasonView, error) {
	out := SeasonView{Barred: []string{}, TrainingXP: user.TrainingXP, Weeks: []GoalWeek{}, Legends: []engine.Card{}, ToClaim: []LegendClaim{}}
	t := time.Now()
	var progress map[int]map[string]int
	var err error
	if out.SeasonState, progress, err = s.stateWithGoals(ctx, user, t); err != nil {
		return out, err
	}
	if now, on := s.Store.Season.At(t); on {
		out.Weeks = goalWeeks(now, progress[now.Number])
		out.Legends = seedcatalog.LegendsOf(now.Number)
	} else if out.Next != nil {
		out.Legends = seedcatalog.LegendsOf(out.Next.Number)
	}
	if out.ToClaim, err = s.claimDetails(ctx, user.ID, out.Claims); err != nil {
		return out, err
	}
	number := 0
	switch {
	case out.Owes:
		number = out.Now.Number
		if err := s.ensureSeven(ctx, user); err != nil {
			return out, err
		}
	case out.Next != nil:
		number = out.Next.Number
	default:
		return out, nil
	}
	out.Trophies = &SeasonTrophies{user.Trophies, trophy.SeasonStart(user.Trophies)}
	if number == 1 {
		out.CreditShare, out.CreditMax = season.CreditShare, season.CreditMax
	}
	rows, err := s.Store.CardsForUser(ctx, user.ID)
	if err != nil {
		return out, err
	}
	barred := barredCards(rows, number)
	for _, c := range rows {
		if id := c.ID.String(); barred[id] {
			out.Barred = append(out.Barred, id)
		}
	}
	if chosen, kept, ok := season.AutoPick(engineCards(rows), barred); ok {
		out.Suggestion = &SeasonSuggestion{CardIDs: chosen, KeepIDs: append([]string{}, kept...)}
	}
	return out, nil
}

// barredCards are those that can't stay trained in a season, because they did
// in the one before it.
func barredCards(rows []store.CardRow, number int) map[string]bool {
	out := map[string]bool{}
	for _, c := range rows {
		if c.KeptSeason > 0 && c.KeptSeason == number-1 {
			out[c.ID.String()] = true
		}
	}
	return out
}

// ensureSeven gives the player the level 1 Bronze cards they need before a legal
// team of seven exists within the season's limits. Usually that is none.
func (s *Service) ensureSeven(ctx context.Context, user store.User) error {
	rows, err := s.Store.CardsForUser(ctx, user.ID)
	if err != nil || len(season.Short(engineCards(rows))) == 0 {
		return err
	}
	catalog, err := s.Store.Players(ctx)
	if err != nil {
		return err
	}
	// Looked at again with the player locked, so two requests give them once.
	return s.Store.GiveCards(ctx, user.ID, func(owned []store.CardRow) ([]string, error) {
		return newBronze(owned, season.Short(engineCards(owned)), catalog)
	})
}

// errDryRun stops a reset once it is known to be possible.
var errDryRun = errors.New("dry run")

// ChooseSquad starts a season for a player: the chosen cards go back to level 1,
// apart from the kept ones, the rest are lost for good, and the trophies above
// trophy.ResetLine are halved. With dryRun it only checks the choice and says
// what would happen.
func (s *Service) ChooseSquad(ctx context.Context, user store.User, c SeasonChoice, dryRun bool) (SeasonOutcome, error) {
	now, on := s.Store.Season.At(time.Now())
	switch {
	case !on:
		return SeasonOutcome{}, stale("No season has started yet")
	case c.Season != now.Number:
		return SeasonOutcome{}, stale("That choice was for another season. Check the list again")
	case !user.CreatedAt.Before(now.Start):
		return SeasonOutcome{}, stale("You don't need to choose cards for Season %d", now.Number)
	}
	var out SeasonOutcome
	err := s.Store.ResetForSeason(ctx, user.ID, now.Number, func(rows []store.CardRow, had store.Balance) (store.ResetPlan, error) {
		plan, err := planReset(rows, c, now.Number)
		if err != nil {
			return plan, err
		}
		plan.After.Trophies = trophy.SeasonStart(had.Trophies)
		out = SeasonOutcome{
			Credit: plan.After.TrainingXP, XPDropped: had.TrainingXP,
			Kept: len(plan.Trained), Reset: len(plan.Reset), Lost: len(plan.Lost),
			TrophiesBefore: had.Trophies, TrophiesAfter: plan.After.Trophies,
		}
		if dryRun {
			return plan, errDryRun
		}
		return plan, nil
	})
	switch {
	case dryRun && errors.Is(err, errDryRun):
		return out, nil
	case errors.Is(err, store.ErrAlreadyChosen):
		return SeasonOutcome{}, stale("You have already chosen your 14 for Season %d", now.Number)
	case err != nil:
		return SeasonOutcome{}, err
	}
	if s.Q != nil {
		_ = s.Q.Dequeue(ctx, trophy.Band(out.TrophiesBefore), user.ID)
		_ = s.Q.SetScore(ctx, user.ID, out.TrophiesAfter)
	}
	return out, nil
}

// planReset checks a choice against the cards the player owns right now.
func planReset(rows []store.CardRow, c SeasonChoice, number int) (store.ResetPlan, error) {
	plan := store.ResetPlan{Auto: c.Auto}
	left := map[string]bool{}
	for _, r := range rows {
		left[r.ID.String()] = true
	}
	// Every card must be on exactly one of the two lists.
	for _, id := range slices.Concat(c.CardIDs, c.LoseIDs) {
		if !left[id] {
			return plan, errCardsChanged
		}
		delete(left, id)
	}
	if len(left) > 0 {
		return plan, errCardsChanged
	}

	owned := engineCards(rows)
	if err := season.Check(owned, c.CardIDs); err != nil {
		return plan, &SeasonRefusal{Msg: err.Error()}
	}
	var chosen, notKept []engine.Card
	for _, card := range owned {
		if slices.Contains(c.CardIDs, card.ID) {
			chosen = append(chosen, card)
		}
	}
	if err := season.CheckKept(chosen, c.KeepIDs, barredCards(rows, number)); err != nil {
		return plan, &SeasonRefusal{Msg: err.Error()}
	}
	for i, r := range rows {
		id := r.ID.String()
		switch {
		case slices.Contains(c.KeepIDs, id):
			plan.Trained = append(plan.Trained, r.ID)
			continue
		case slices.Contains(c.CardIDs, id):
			plan.Reset = append(plan.Reset, r.ID)
		default:
			plan.Lost = append(plan.Lost, r.ID)
		}
		notKept = append(notKept, owned[i])
	}
	if number == 1 {
		plan.After.TrainingXP = season.Credit(notKept)
	}
	return plan, nil
}

var errCardsChanged = stale("Your cards have changed. Check the list again")

// keepsSeven refuses to use up a card a player who owes a choice needs for a
// legal seven. Without it the free cards from ensureSeven could be used up and
// given again without end.
func (s *Service) keepsSeven(ctx context.Context, user store.User, owned []engine.Card, gone map[string]bool) error {
	_, owes, err := s.OwesChoice(ctx, user)
	if err != nil || !owes {
		return err
	}
	after := slices.DeleteFunc(slices.Clone(owned), func(c engine.Card) bool { return gone[c.ID] })
	if len(season.Short(after)) > len(season.Short(owned)) {
		return errors.New("You need that card for your 14. Choose them first")
	}
	return nil
}
