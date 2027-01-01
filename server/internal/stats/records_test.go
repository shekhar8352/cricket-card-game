package stats

import (
	"fmt"
	"slices"
	"testing"

	"github.com/google/uuid"
)

// user is a fixed id for a name.
func user(name string) uuid.UUID { return uuid.NewSHA1(uuid.Nil, []byte(name)) }

func standing(name string, change func(*Standing)) Standing {
	s := Standing{UserID: user(name), Username: name, Matches: 1}
	change(&s)
	return s
}

// board ranks the players, as me sees it.
func board(t *testing.T, key, me string, all ...Standing) Board {
	t.Helper()
	for _, b := range Boards(all, user(me)) {
		if b.Key == key {
			return b
		}
	}
	t.Fatalf("no board %q", key)
	return Board{}
}

// places writes a board as "1 asha, 2 ravi".
func places(b Board) string {
	out := ""
	for i, p := range b.Top {
		if i > 0 {
			out += ", "
		}
		out += fmt.Sprintf("%d %s", p.Place, p.Standing.Username)
	}
	return out
}

func TestBoardsOrder(t *testing.T) {
	total := func(name string, runs, wickets, on int) Standing {
		return standing(name, func(s *Standing) { s.Total = &Feat{Best: Best{Runs: runs, Wickets: wickets}, At: day(on)} })
	}
	score := func(name string, runs, balls, on int) Standing {
		return standing(name, func(s *Standing) { s.Score = &Feat{Best: Best{Runs: runs, Balls: balls}, At: day(on)} })
	}
	spell := func(name string, wickets, runs, on int) Standing {
		return standing(name, func(s *Standing) { s.Spell = &Feat{Best: Best{Wickets: wickets, Runs: runs}, At: day(on)} })
	}
	win := func(name string, by, on int) Standing {
		return standing(name, func(s *Standing) { s.Win = &Feat{By: by, At: day(on)} })
	}
	bat := func(name string, matches, runs, balls, sixes int) Standing {
		return standing(name, func(s *Standing) { s.Matches, s.Runs, s.Balls, s.Sixes = matches, runs, balls, sixes })
	}
	bowl := func(name string, matches, runs, balls, wickets int) Standing {
		return standing(name, func(s *Standing) { s.Matches, s.OppRuns, s.OppBalls, s.OppWickets = matches, runs, balls, wickets })
	}
	none := standing("none", func(*Standing) {})
	for _, c := range []struct {
		name, key string
		all       []Standing
		want      string
	}{
		{"more runs", "total", []Standing{total("a", 70, 0, 1), total("b", 88, 6, 2), none}, "1 b, 2 a"},
		{"88/0 beats 88/3", "total", []Standing{total("a", 88, 3, 1), total("b", 88, 0, 2)}, "1 b, 2 a"},
		{"equal: same place, earlier first, next place skipped", "total", []Standing{total("a", 50, 1, 3), total("b", 60, 2, 9), total("c", 60, 2, 4)}, "1 c, 1 b, 3 a"},
		{"same moment: by name", "total", []Standing{total("b", 60, 2, 4), total("a", 60, 2, 4)}, "1 a, 1 b"},
		{"fewer balls", "score", []Standing{score("a", 40, 20, 1), score("b", 40, 15, 2), score("c", 41, 40, 3), none}, "1 c, 2 b, 3 a"},
		{"wickets, then fewer runs", "spell", []Standing{spell("a", 3, 2, 1), spell("b", 4, 20, 1), spell("c", 3, 0, 1), none}, "1 b, 2 c, 3 a"},
		{"biggest win", "win", []Standing{win("a", 12, 1), win("b", 47, 2), win("c", 12, 3), none}, "1 b, 2 a, 2 c"},
		{"most runs", "runs", []Standing{bat("a", 1, 50, 30, 0), bat("b", 9, 300, 200, 0), none}, "1 b, 2 a"},
		{"most sixes", "sixes", []Standing{bat("a", 1, 50, 30, 4), bat("b", 9, 300, 200, 0), bat("c", 2, 9, 9, 4)}, "1 a, 1 c"},
		{"most wickets", "wickets", []Standing{bowl("a", 1, 50, 30, 2), bowl("b", 1, 50, 30, 5), bowl("c", 1, 50, 30, 0)}, "1 b, 2 a"},
		{"rate without rounding", "rate", []Standing{bat("a", 10, 99, 60, 0), bat("b", 10, 100, 60, 0), bat("c", 30, 1000, 601, 0)}, "1 b, 2 c, 3 a"},
		{"equal rates from different balls", "rate", []Standing{bat("a", 10, 300, 200, 0), bat("b", 20, 600, 400, 0), bat("c", 10, 1, 200, 0)}, "1 a, 1 b, 3 c"},
		{"rates need 10 matches", "rate", []Standing{bat("a", 9, 900, 60, 0), bat("b", 10, 100, 60, 0)}, "1 b"},
		{"economy: lowest first", "economy", []Standing{bowl("a", 10, 100, 60, 0), bowl("b", 10, 90, 60, 0), bowl("c", 9, 1, 60, 0)}, "1 b, 2 a"},
		{"no ball bowled is no economy", "economy", []Standing{bowl("a", 10, 0, 0, 0), bowl("b", 10, 90, 60, 0)}, "1 b"},
	} {
		if got := places(board(t, c.key, "nobody", c.all...)); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

func TestBoardsYou(t *testing.T) {
	var all []Standing
	for i := 1; i <= 14; i++ { // p01 has the most
		all = append(all, standing(fmt.Sprintf("p%02d", i), func(s *Standing) { s.Runs, s.Balls, s.Matches = 1000-i, 500, 10 }))
	}
	for _, c := range []struct {
		me    string
		place int // 0 for none
	}{{"p14", 14}, {"p11", 11}, {"p10", 0}, {"p03", 0}, {"stranger", 0}} {
		for _, key := range []string{"runs", "rate"} {
			b := board(t, key, c.me, all...)
			if len(b.Top) != 10 || b.Top[9].Standing.Username != "p10" {
				t.Errorf("%s: %d rows: %s", key, len(b.Top), places(b))
			}
			switch {
			case c.place == 0 && b.You != nil:
				t.Errorf("%s: %s is given a row of their own at %d", key, c.me, b.You.Place)
			case c.place > 0 && (b.You == nil || b.You.Place != c.place || b.You.Standing.Username != c.me):
				t.Errorf("%s: %s: %+v, want place %d", key, c.me, b.You, c.place)
			}
		}
	}

	// Level with tenth, but eleventh in the list.
	all[10].Runs = all[9].Runs
	if b := board(t, "runs", "p11", all...); len(b.Top) != 10 || b.You == nil || b.You.Place != 10 {
		t.Errorf("level with tenth: %+v", b.You)
	}
}

func TestBoardsNeeds(t *testing.T) {
	for _, c := range []struct{ matches, needs int }{{1, 9}, {9, 1}, {10, 0}, {40, 0}} {
		me := standing("me", func(s *Standing) { s.Matches, s.Runs, s.Balls, s.OppRuns, s.OppBalls = c.matches, 90, 60, 80, 60 })
		for _, b := range Boards([]Standing{me}, me.UserID) {
			want := 0
			if b.Key == "rate" || b.Key == "economy" {
				want = c.needs
			}
			if b.Needs != want {
				t.Errorf("%s after %d matches: needs %d, want %d", b.Key, c.matches, b.Needs, want)
			}
		}
	}
	if b := board(t, "rate", "new"); b.Needs != RecordMatches {
		t.Errorf("without a match: needs %d", b.Needs)
	}
}

func TestBoardsNobody(t *testing.T) {
	var keys []string
	for _, b := range Boards(nil, uuid.New()) {
		keys = append(keys, b.Key)
		if b.Top == nil || len(b.Top) != 0 || b.You != nil {
			t.Errorf("%s isn't an empty board: %+v", b.Key, b)
		}
	}
	if want := []string{"total", "score", "spell", "win", "runs", "wickets", "sixes", "rate", "economy"}; !slices.Equal(keys, want) {
		t.Errorf("boards %v, want %v", keys, want)
	}
}

// Requests share one list, so ranking must not reorder it.
func TestBoardsLeavesListAlone(t *testing.T) {
	all := []Standing{standing("a", func(s *Standing) { s.Runs = 1 }), standing("b", func(s *Standing) { s.Runs = 2 })}
	Boards(all, uuid.Nil)
	if all[0].Username != "a" || all[1].Username != "b" {
		t.Error("the list was reordered")
	}
}

// A standing adds matches up and keeps the best, the earlier of two equals,
// whatever order they come in.
func TestStandingAdd(t *testing.T) {
	type game struct {
		on      int
		first   bool
		outcome string
		m       Marks
	}
	games := []game{
		{1, true, "W", Marks{Runs: 60, Balls: 30, Wickets: 2, Sixes: 3, OppRuns: 40, OppBalls: 30, OppWickets: 5, Score: &Best{PlayerID: "x", Runs: 30, Balls: 15}, Spell: &Best{PlayerID: "p", Runs: 9, Wickets: 2}}},
		{2, true, "W", Marks{Runs: 60, Balls: 30, Wickets: 1, Sixes: 1, OppRuns: 40, OppBalls: 30, OppWickets: 3, Score: &Best{PlayerID: "y", Runs: 30, Balls: 12}, Spell: &Best{PlayerID: "q", Runs: 7, Wickets: 2}}},
		{3, true, "W", Marks{Runs: 50, Balls: 30, OppRuns: 50, OppBalls: 30, Score: &Best{PlayerID: "z", Runs: 30, Balls: 12}}}, // in a Super Over
		{4, false, "W", Marks{Runs: 59, Balls: 20, Wickets: 1, OppRuns: 2, OppBalls: 30}},                                       // chasing
		{5, true, "L", Marks{Balls: 8, Wickets: 7, OppRuns: 1, OppBalls: 1}},
		{6, true, "W", Marks{Runs: 60, Balls: 30, Wickets: 1, OppRuns: 40, OppBalls: 30}},
	}
	want := Standing{Matches: 6, Runs: 289, Balls: 148, Sixes: 4, OppRuns: 173, OppBalls: 151, OppWickets: 8,
		Total: &Feat{Best: Best{Runs: 60, Wickets: 1}, At: day(2)},
		Score: &Feat{Best: Best{PlayerID: "y", Runs: 30, Balls: 12}, At: day(2)},
		Spell: &Feat{Best: Best{PlayerID: "q", Runs: 7, Wickets: 2}, At: day(2)},
		Win:   &Feat{By: 20, At: day(1)},
	}
	for range 2 {
		var s Standing
		for _, g := range games {
			s.Add(day(g.on), g.first, g.outcome, g.m)
		}
		same(t, "standing", s, want)
		slices.Reverse(games)
	}

	var nothing Standing
	nothing.Add(day(5), true, "L", games[4].m)
	same(t, "all out for nothing", nothing, Standing{Matches: 1, Balls: 8, OppRuns: 1, OppBalls: 1})

	for name, g := range map[string]game{"won in a Super Over": games[2], "ahead on runs but lost": {1, true, "L", Marks{Runs: 50, OppRuns: 10}}} {
		var s Standing
		if s.Add(day(1), g.first, g.outcome, g.m); s.Win != nil {
			t.Errorf("%s: a win by %d", name, s.Win.By)
		}
	}
}
