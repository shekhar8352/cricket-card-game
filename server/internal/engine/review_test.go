package engine

import (
	"encoding/json"
	"math"
	"math/rand"
	"reflect"
	"strings"
	"testing"
)

// withReviewRule swaps the review numbers for one test.
func withReviewRule(t *testing.T, r ReviewRules) {
	t.Helper()
	saved := ReviewRule
	ReviewRule = r
	t.Cleanup(func() { ReviewRule = saved })
}

// playReviewing plays an innings to its end, answering every review prompt
// with answer and every other decision with the captains.
func playReviewing(t *testing.T, s *InningsState, bat, bowl Lineup, answer func(s *InningsState, p *ReviewPrompt) bool) []BallEvent {
	t.Helper()
	var events []BallEvent
	for !s.Done() {
		d := s.Pending(bat, bowl)
		switch {
		case d != nil && d.Kind == DecisionReview:
			if err := s.SetReview(bat, bowl, answer(s, d.Review)); err != nil {
				t.Fatal(err)
			}
			continue
		case d != nil && d.Kind == DecisionNextBatter:
			if err := s.SetNextBatter(bat, ""); err != nil {
				t.Fatal(err)
			}
			continue
		}
		evs, err := s.Play(bat, bowl, OverInput{})
		if err != nil {
			t.Fatal(err)
		}
		events = append(events, evs...)
	}
	return events
}

func reviewing(setup InningsSetup) InningsSetup {
	setup.ReviewDecisions = true
	return setup
}

func closeCallKind(k DismissalType) bool { return k == DismissLBW || k == DismissCaughtWK }

func TestCloseCallsOffered(t *testing.T) {
	eligible, close, umpireOuts, reviewed := 0, 0, 0, 0
	for seed := int64(1); seed <= 1000; seed++ {
		for _, setup := range []InningsSetup{firstInningsSetup(seed), chaseSetup(seed, 50)} {
			bat, bowl := makeXI("h", 0), makeXI("a", 0)
			if setup.BatSide == "away" {
				bat, bowl = bowl, bat
			}
			s := mustInnings(t, setup, bat, bowl)
			evs, err := s.PlayToEnd(bat, bowl)
			if err != nil {
				t.Fatal(err)
			}
			for _, ev := range evs {
				r := ev.Review
				switch {
				case ev.FreeHit && r != nil:
					t.Fatalf("seed %d: a free hit carries a review: %+v", seed, ev)
				case ev.Dismissal != nil && closeCallKind(ev.Dismissal.Type) && r == nil:
					t.Fatalf("seed %d: an %s wicket with no review record", seed, ev.Dismissal.Type)
				case r != nil && r.OnFieldOut && !r.Overturned && (ev.Dismissal == nil || ev.Dismissal.Type != r.Kind):
					t.Fatalf("seed %d: given out %s and not overturned, but the ball is %+v", seed, r.Kind, ev)
				case r != nil && r.OnFieldOut && r.Overturned && (ev.Dismissal != nil || ev.Outcome != OutcomeDot):
					t.Fatalf("seed %d: an out overturned isn't a dot: %+v", seed, ev)
				case r != nil && !r.OnFieldOut && r.Overturned && (ev.Dismissal == nil || ev.Dismissal.Type != r.Kind):
					t.Fatalf("seed %d: a not-out overturned isn't the %s wicket: %+v", seed, r.Kind, ev)
				case r != nil && r.By != map[bool]string{true: s.BatSide, false: s.BowlSide}[r.OnFieldOut]:
					t.Fatalf("seed %d: review by %q on an on-field out=%v", seed, r.By, r.OnFieldOut)
				}
				if r != nil && r.Reviewed && cuePointsOut(r.Cue) == r.OnFieldOut {
					t.Fatalf("seed %d: the captain reviewed a call its cue agreed with: %+v", seed, r)
				}
				if r != nil && r.Reviewed {
					reviewed++
				}
				if r != nil && r.OnFieldOut {
					umpireOuts++
				}
				if r != nil && !r.OnFieldOut {
					close++
					eligible++
				} else if ev.Legal && ev.Outcome == OutcomeDot && ev.Dismissal == nil && !ev.FreeHit && ev.Chance == nil && r == nil {
					eligible++
				}
			}
		}
	}
	share := float64(close) / float64(eligible)
	t.Logf("2000 innings: %d on-field outs reviewable, %d close dots of %d (%.3f), %d reviewed by captains", umpireOuts, close, eligible, share, reviewed)
	if reviewed == 0 {
		t.Error("no captain ever reviewed")
	}
	if math.Abs(share-ReviewRule.CloseDotShare) > 0.012 {
		t.Errorf("close dots %.3f of eligible dots, want about %.2f", share, ReviewRule.CloseDotShare)
	}
	so := InningsSetup{Seed: 9, Innings: 2, BatSide: "home", BowlSide: "away", Target: -1, Pitch: PitchBalanced,
		Overs: 1, MaxWickets: SuperOverWickets, SuperOver: true}
	bat, bowl := makeXI("h", 0), makeXI("a", 0)
	for seed := int64(1); seed <= 200; seed++ {
		so.Seed = seed
		s := mustInnings(t, so, bat, bowl)
		evs, err := s.PlayToEnd(bat, bowl)
		if err != nil {
			t.Fatal(err)
		}
		for _, ev := range evs {
			if ev.Review != nil {
				t.Fatalf("a Super Over ball carries a review: %+v", ev)
			}
		}
	}
}

func TestReviewKeptIfRight(t *testing.T) {
	bat, bowl := makeXI("h", 0), makeXI("a", 0)
	t.Run("overturned: kept", func(t *testing.T) {
		withReviewRule(t, ReviewRules{CloseDotShare: 0.3, UmpireWrongOut: 1, UmpireWrongNotOut: 1, CueRight: 0.7})
		for seed := int64(1); seed <= 100; seed++ {
			s := mustInnings(t, reviewing(firstInningsSetup(seed)), bat, bowl)
			reviews := map[string]int{}
			evs := playReviewing(t, s, bat, bowl, func(*InningsState, *ReviewPrompt) bool { return true })
			for _, ev := range evs {
				if r := ev.Review; r != nil && r.Reviewed {
					if !r.Overturned {
						t.Fatalf("seed %d: the umpire is always wrong, yet the review failed", seed)
					}
					reviews[r.By]++
				}
			}
			if len(s.ReviewLost) != 0 && (s.ReviewLost["home"] || s.ReviewLost["away"]) {
				t.Fatalf("seed %d: a review was lost when every one was right: %v", seed, s.ReviewLost)
			}
			if reviews["home"] >= 2 || reviews["away"] >= 2 {
				return
			}
		}
		t.Fatal("no side reviewed twice in 100 innings with every review overturned")
	})
	t.Run("failed: lost", func(t *testing.T) {
		withReviewRule(t, ReviewRules{CloseDotShare: 0.3, UmpireWrongOut: 0, UmpireWrongNotOut: 0, CueRight: 0.7})
		for seed := int64(1); seed <= 100; seed++ {
			s := mustInnings(t, reviewing(firstInningsSetup(seed)), bat, bowl)
			lost := map[string]bool{}
			playReviewing(t, s, bat, bowl, func(s *InningsState, p *ReviewPrompt) bool {
				if lost[p.Side] {
					t.Fatalf("seed %d: %s offered a review after losing it", seed, p.Side)
				}
				lost[p.Side] = true
				return true
			})
			for side := range lost {
				if !s.ReviewLost[side] {
					t.Fatalf("seed %d: %s failed a review and kept it", seed, side)
				}
			}
		}
	})
}

func TestReviewPauses(t *testing.T) {
	bat, bowl := makeXI("h", 0), makeXI("a", 0)
	paused := 0
	for seed := int64(1); seed <= 150; seed++ {
		s := mustInnings(t, reviewing(firstInningsSetup(seed)), bat, bowl)
		seen := map[int]bool{}
		for !s.Done() {
			d := s.Pending(bat, bowl)
			if d != nil && d.Kind == DecisionReview {
				p := d.Review
				if p == nil || p.Cue == "" || p.Ball.Seq != s.Seq || p.Side != map[bool]string{true: s.BatSide, false: s.BowlSide}[p.OnFieldOut] {
					t.Fatalf("seed %d: review prompt %+v (next seq %d)", seed, p, s.Seq)
				}
				before := stateJSON(t, s)
				if _, err := s.Play(bat, bowl, OverInput{}); err == nil {
					t.Fatalf("seed %d: Play went past a review", seed)
				}
				if stateJSON(t, s) != before {
					t.Fatalf("seed %d: a refused Play changed the state", seed)
				}
				if err := s.SetReview(bat, bowl, false); err != nil {
					t.Fatal(err)
				}
				if err := s.SetReview(bat, bowl, false); err == nil {
					t.Fatalf("seed %d: a review answered twice", seed)
				}
				evs, err := s.Play(bat, bowl, OverInput{})
				if err != nil {
					t.Fatal(err)
				}
				if len(evs) == 0 || evs[0].Seq != p.Ball.Seq || evs[0].Review == nil || evs[0].Review.Reviewed {
					t.Fatalf("seed %d: after the answer the ball is %+v", seed, evs)
				}
				for _, ev := range evs {
					if seen[ev.Seq] {
						t.Fatalf("seed %d: ball %d recorded twice", seed, ev.Seq)
					}
					seen[ev.Seq] = true
				}
				paused++
				continue
			}
			if d != nil && d.Kind == DecisionNextBatter {
				if err := s.SetNextBatter(bat, ""); err != nil {
					t.Fatal(err)
				}
				continue
			}
			evs, err := s.Play(bat, bowl, OverInput{})
			if err != nil {
				t.Fatal(err)
			}
			for _, ev := range evs {
				if seen[ev.Seq] {
					t.Fatalf("seed %d: ball %d recorded twice", seed, ev.Seq)
				}
				seen[ev.Seq] = true
			}
		}
		if err := s.SetReview(bat, bowl, true); err == nil {
			t.Fatalf("seed %d: a review answered with none waiting", seed)
		}
	}
	if paused == 0 {
		t.Fatal("no innings paused for a review")
	}
	// Answered with AutoReview, a paused innings plays as an unpaused one.
	for seed := int64(1); seed <= 150; seed++ {
		a := mustInnings(t, firstInningsSetup(seed), bat, bowl)
		want, err := a.PlayToEnd(bat, bowl)
		if err != nil {
			t.Fatal(err)
		}
		b := mustInnings(t, reviewing(firstInningsSetup(seed)), bat, bowl)
		got := playReviewing(t, b, bat, bowl, func(s *InningsState, _ *ReviewPrompt) bool { return s.AutoReview(bat, bowl) })
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("seed %d: answered with AutoReview, the innings differs from PlayToEnd's", seed)
		}
	}
	// Off: never a review decision.
	for seed := int64(1); seed <= 150; seed++ {
		s := mustInnings(t, firstInningsSetup(seed), bat, bowl)
		for !s.Done() {
			if d := s.Pending(bat, bowl); d != nil && d.Kind == DecisionReview {
				t.Fatalf("seed %d: a review decision with ReviewDecisions off", seed)
			}
			if d := s.Pending(bat, bowl); d != nil && d.Kind == DecisionNextBatter {
				if err := s.SetNextBatter(bat, ""); err != nil {
					t.Fatal(err)
				}
				continue
			}
			if _, err := s.Play(bat, bowl, OverInput{}); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestReviewAtTheEdges(t *testing.T) {
	bat, bowl := makeXI("h", 0), makeXI("a", 0)
	t.Run("last ball of the innings", func(t *testing.T) {
		withReviewRule(t, ReviewRules{CloseDotShare: 1, UmpireWrongOut: 0, UmpireWrongNotOut: 0, CueRight: 0.7})
		for seed := int64(1); seed <= 400; seed++ {
			s := mustInnings(t, reviewing(firstInningsSetup(seed)), bat, bowl)
			found := false
			playReviewing(t, s, bat, bowl, func(s *InningsState, p *ReviewPrompt) bool {
				last := s.Over == s.Overs-1 && s.Mid.Legal == BallsPerOver-1
				found = found || last
				return last
			})
			if found {
				if !s.Done() || s.LegalBalls != s.Overs*BallsPerOver || s.Pending(bat, bowl) != nil {
					t.Fatalf("seed %d: after a review on the last ball: done %v, %d balls, pending %+v", seed, s.Done(), s.LegalBalls, s.Pending(bat, bowl))
				}
				return
			}
		}
		t.Fatal("no review on the innings' last ball")
	})
	t.Run("an out overturned on the last wicket", func(t *testing.T) {
		withReviewRule(t, ReviewRules{CloseDotShare: 0, UmpireWrongOut: 1, UmpireWrongNotOut: 0, CueRight: 0.7})
		for seed := int64(1); seed <= 2000; seed++ {
			s := mustInnings(t, reviewing(firstInningsSetup(seed)), bat, bowl)
			for !s.Done() {
				d := s.Pending(bat, bowl)
				if d != nil && d.Kind == DecisionReview {
					p := d.Review
					lastWicket := p.OnFieldOut && s.Wickets == s.MaxWickets-1 && s.LegalBalls < s.Overs*BallsPerOver-1
					if err := s.SetReview(bat, bowl, lastWicket); err != nil {
						t.Fatal(err)
					}
					if !lastWicket {
						continue
					}
					evs, err := s.Play(bat, bowl, OverInput{})
					if err != nil {
						t.Fatal(err)
					}
					ev := evs[0]
					if !ev.Review.Overturned || ev.Dismissal != nil || ev.Outcome != OutcomeDot || ev.Wickets != s.MaxWickets-1 {
						t.Fatalf("seed %d: the overturned last wicket is %+v", seed, ev)
					}
					if len(evs) == 1 && s.Done() {
						t.Fatalf("seed %d: the innings ended on an overturned out", seed)
					}
					if !s.Done() && s.Pending(bat, bowl) == nil {
						t.Fatalf("seed %d: no next decision after the overturned last wicket", seed)
					}
					return
				}
				if d != nil && d.Kind == DecisionNextBatter {
					if err := s.SetNextBatter(bat, ""); err != nil {
						t.Fatal(err)
					}
					continue
				}
				if _, err := s.Play(bat, bowl, OverInput{}); err != nil {
					t.Fatal(err)
				}
			}
		}
		t.Fatal("no last-wicket out to overturn")
	})
	t.Run("a not-out overturned that bowls the side out", func(t *testing.T) {
		withReviewRule(t, ReviewRules{CloseDotShare: 1, UmpireWrongOut: 0, UmpireWrongNotOut: 1, CueRight: 0.7})
		for seed := int64(1); seed <= 400; seed++ {
			s := mustInnings(t, reviewing(firstInningsSetup(seed)), bat, bowl)
			evs := playReviewing(t, s, bat, bowl, func(s *InningsState, p *ReviewPrompt) bool { return !p.OnFieldOut })
			last := evs[len(evs)-1]
			if s.Wickets == s.MaxWickets && last.Review != nil && last.Review.Overturned && !last.Review.OnFieldOut {
				if last.Dismissal == nil || last.Wickets != s.MaxWickets || !s.Done() || s.Pending(bat, bowl) != nil {
					t.Fatalf("seed %d: bowled out on review: %+v, done %v, pending %+v", seed, last, s.Done(), s.Pending(bat, bowl))
				}
				return
			}
		}
		t.Fatal("no side bowled out on an overturned not-out")
	})
	t.Run("a chase won in the over of an overturned out", func(t *testing.T) {
		withReviewRule(t, ReviewRules{CloseDotShare: 0, UmpireWrongOut: 1, UmpireWrongNotOut: 0, CueRight: 0.7})
		for seed := int64(1); seed <= 3000; seed++ {
			cbat, cbowl := makeXI("a", 0), makeXI("h", 0)
			s := mustInnings(t, reviewing(chaseSetup(seed, 40)), cbat, cbowl)
			overturnedIn := -1
			for !s.Done() {
				d := s.Pending(cbat, cbowl)
				switch {
				case d != nil && d.Kind == DecisionReview:
					if err := s.SetReview(cbat, cbowl, d.Review.OnFieldOut); err != nil {
						t.Fatal(err)
					}
					if d.Review.OnFieldOut {
						overturnedIn = s.Over
					}
					continue
				case d != nil && d.Kind == DecisionNextBatter:
					if err := s.SetNextBatter(cbat, ""); err != nil {
						t.Fatal(err)
					}
					continue
				}
				if _, err := s.Play(cbat, cbowl, OverInput{}); err != nil {
					t.Fatal(err)
				}
			}
			// The over-end step runs on a chase won mid-over too, so the
			// winning over is s.Over-1.
			if s.Runs >= s.Target && overturnedIn == s.Over-1 {
				if s.Pending(cbat, cbowl) != nil || !s.Done() {
					t.Fatalf("seed %d: chase won: pending %+v", seed, s.Pending(cbat, cbowl))
				}
				return
			}
		}
		t.Fatal("no chase won in the over of an overturned out")
	})
}

func TestCueRightShare(t *testing.T) {
	right, n, followed, upheld := 0, 0, 0, 0
	for i := 0; i < 20000; i++ {
		rng := rand.New(rand.NewSource(int64(i)))
		onFieldOut := i%2 == 0
		kind := DismissLBW
		if i%4 >= 2 {
			kind = DismissCaughtWK
		}
		d := drawReview(rng, onFieldOut, kind, BowlPace)
		if cuePointsOut(d.cue) == d.truthOut {
			right++
		}
		n++
		if onFieldOut && !cuePointsOut(d.cue) { // the cue says the umpire is wrong
			followed++
			if !d.truthOut {
				upheld++
			}
		}
	}
	share := float64(right) / float64(n)
	if share < 0.68 || share > 0.72 {
		t.Errorf("cues point to the truth %.3f of the time, want %.2f", share, ReviewRule.CueRight)
	}
	if won := float64(upheld) / float64(followed); won < 0.36 || won > 0.44 {
		t.Errorf("reviews that follow the cue succeed %.3f, want about 0.40", won)
	}
}

func TestReviewLeavesBallLuckAlone(t *testing.T) {
	bat, bowl := makeXI("h", 0), makeXI("a", 0)
	for seed := int64(1); seed <= 300; seed++ {
		reviewedSeq := -1
		a := mustInnings(t, reviewing(firstInningsSetup(seed)), bat, bowl)
		evA := playReviewing(t, a, bat, bowl, func(s *InningsState, p *ReviewPrompt) bool {
			if reviewedSeq < 0 && !p.OnFieldOut {
				reviewedSeq = p.Ball.Seq
				return true
			}
			return false
		})
		if reviewedSeq < 0 {
			continue
		}
		failed := false
		for _, ev := range evA {
			if ev.Seq == reviewedSeq {
				failed = ev.Review.Reviewed && !ev.Review.Overturned
			}
		}
		if !failed {
			continue
		}
		b := mustInnings(t, reviewing(firstInningsSetup(seed)), bat, bowl)
		evB := playReviewing(t, b, bat, bowl, func(*InningsState, *ReviewPrompt) bool { return false })
		clear := func(evs []BallEvent) []BallEvent {
			out := append([]BallEvent(nil), evs...)
			for i := range out {
				out[i].Review = nil
				if out[i].Seq == reviewedSeq {
					out[i].Commentary = ""
				}
			}
			return out
		}
		if !reflect.DeepEqual(clear(evA), clear(evB)) {
			t.Fatalf("seed %d: a failed review on ball %d changed the innings", seed, reviewedSeq)
		}
		if !a.ReviewLost[a.BowlSide] || b.ReviewLost[b.BowlSide] {
			t.Fatalf("seed %d: review lost %v (reviewed), %v (not)", seed, a.ReviewLost, b.ReviewLost)
		}
		return
	}
	t.Fatal("no failed review on a close dot in 300 innings")
}

func TestReviewLineIsASentence(t *testing.T) {
	bat, bowl := makeXI("h", 0), makeXI("a", 0)
	s := mustInnings(t, firstInningsSetup(1), bat, bowl)
	s.ensure(bat, bowl)
	striker, bowler, keeper := CardByID(bat.Cards, "hb1"), CardByID(bowl.Cards, "ap1"), CardByID(bowl.Cards, "awk")
	d := &Dismissal{Type: DismissCaughtWK, BowlerID: bowler.ID, FielderID: keeper.ID, Text: dismissalText(DismissCaughtWK, bowler, keeper)}
	ev := BallEvent{Seq: 3, Outcome: OutcomeWicket, Dismissal: d, Commentary: commentWicket(striker, bowler, d, 3)}
	p := &ReviewPrompt{Ball: ev, Side: s.BatSide, Kind: DismissCaughtWK, OnFieldOut: true, Cue: CueNoEdge}
	s.applyReview(&ev, p, reviewDraw{truthOut: true}, true, striker, bowler, keeper)
	line := " " + commentReview(striker, ev.Review, 3)
	head, ok := strings.CutSuffix(ev.Commentary, line)
	if !ok || !strings.HasSuffix(head, ".") && !strings.HasSuffix(head, "!") {
		t.Errorf("the review line doesn't follow a full sentence: %q", ev.Commentary)
	}
}

// reloadState is the state after a save and a load, as the live match does
// before every answer.
func reloadState(t *testing.T, s *InningsState) *InningsState {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var out InningsState
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return &out
}

func TestAutoReviewAfterReload(t *testing.T) {
	bat, bowl := makeXI("h", 0), makeXI("a", 0)
	paused := 0
	for seed := int64(1); seed <= 60; seed++ {
		want, err := mustInnings(t, firstInningsSetup(seed), bat, bowl).PlayToEnd(bat, bowl)
		if err != nil {
			t.Fatal(err)
		}
		s := mustInnings(t, reviewing(firstInningsSetup(seed)), bat, bowl)
		var got []BallEvent
		for !s.Done() {
			d := s.Pending(bat, bowl)
			if d != nil && d.Kind == DecisionReview {
				paused++
				// PlayToEnd takes over from the saved pause too.
				rest, err := reloadState(t, s).PlayToEnd(bat, bowl)
				if err != nil {
					t.Fatal(err)
				}
				if all := append(append([]BallEvent(nil), got...), rest...); !reflect.DeepEqual(all, want) {
					t.Fatalf("seed %d: PlayToEnd from a reloaded review differs", seed)
				}
				s = reloadState(t, s)
				if err := s.SetReview(bat, bowl, s.AutoReview(bat, bowl)); err != nil {
					t.Fatal(err)
				}
				s = reloadState(t, s) // saved again between the answer and play
			} else if d != nil && d.Kind == DecisionNextBatter {
				if err := s.SetNextBatter(bat, ""); err != nil {
					t.Fatal(err)
				}
				continue
			}
			evs, err := s.Play(bat, bowl, OverInput{})
			if err != nil {
				t.Fatal(err)
			}
			got = append(got, evs...)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("seed %d: reviews answered after a reload change the innings", seed)
		}
	}
	if paused == 0 {
		t.Fatal("no review to reload")
	}
}

// The prompt shows the ball being judged: the appeal's words, shot and the
// score as the umpire gave it, and the ball is recorded that way if the
// call isn't reviewed.
func TestPromptShowsTheAppeal(t *testing.T) {
	bat, bowl := makeXI("h", 0), makeXI("a", 0)
	seen := map[string]int{}
	for seed := int64(1); seed <= 200; seed++ {
		s := mustInnings(t, reviewing(firstInningsSetup(seed)), bat, bowl)
		prompts := map[int]BallEvent{}
		evs := playReviewing(t, s, bat, bowl, func(s *InningsState, p *ReviewPrompt) bool {
			b, wkts := p.Ball, s.Wickets
			if p.OnFieldOut {
				wkts++
			}
			if b.Score != s.Runs || b.Wickets != wkts {
				t.Fatalf("seed %d: prompt at %d/%d shows %d/%d", seed, s.Runs, wkts, b.Score, b.Wickets)
			}
			zone := map[DismissalType]Zone{DismissLBW: ZonePitch, DismissCaughtWK: ZoneWicketKeep}[p.Kind]
			if b.Shot.Zone != zone || b.Shot.Leave {
				t.Fatalf("seed %d: a %s call shows the shot %+v", seed, p.Kind, b.Shot)
			}
			striker, bowler := CardByID(bat.Cards, b.StrikerID), CardByID(bowl.Cards, b.BowlerID)
			if !p.OnFieldOut && b.Commentary != commentAppeal(striker, bowler, p.Kind, b.Seq) {
				t.Fatalf("seed %d: a turned-down %s appeal reads %q", seed, p.Kind, b.Commentary)
			}
			seen[string(p.Kind)]++
			prompts[b.Seq] = b
			return false
		})
		for _, ev := range evs {
			if want, ok := prompts[ev.Seq]; ok {
				ev.Review = nil
				if !reflect.DeepEqual(ev, want) {
					t.Fatalf("seed %d: recorded %+v, the prompt showed %+v", seed, ev, want)
				}
			}
		}
	}
	if seen[string(DismissLBW)] == 0 || seen[string(DismissCaughtWK)] == 0 {
		t.Fatalf("appeals seen: %v", seen)
	}
}
