package engine

import "math/rand"

// BotReadShare is the share of a player's auto calls the bot reads (spec 6),
// set so a player who leaves every call to the captain wins about 40-45%
// against an equal bot (43% after the Phase 3 retune, TestPhase3Targets).
const BotReadShare = 0.27

const botReadSalt = 0x2d358dccaa6c78a5

// BotCall is the bot side's call for the over about to start. When the
// other side left its call to its captain (otherAuto), an auto captain is
// predictable: on a share of overs (BotReadShare) the bot reads that call
// and plays the best reply to it, and read is true. Otherwise call is nil:
// the bot side is left to its own captain. botRole is "bat" or "bowl".
func (s *InningsState) BotCall(batting, bowling Lineup, botRole string, otherAuto bool) (call *SideCall, read bool) {
	return s.botCall(batting, bowling, botRole, otherAuto, BotReadShare)
}

func (s *InningsState) botCall(batting, bowling Lineup, botRole string, otherAuto bool, share float64) (*SideCall, bool) {
	if !otherAuto || (botRole != "bat" && botRole != "bowl") || s.CheckCall(batting, bowling, OverInput{}) != nil {
		return nil, false
	}
	if s.readRoll() >= share {
		return nil, false
	}
	batStroke, bowlStroke := s.StrokeOptions(batting, bowling)
	if botRole == "bat" {
		mine := s.AutoCall(batting, bowling, "bat") // keeps its captain's card
		mine.Approach = BestApproachVs(s.AutoCall(batting, bowling, "bowl").Field)
		mine.Stroke = mine.Stroke && batStroke != ""
		return &mine, true
	}
	mine := s.AutoCall(batting, bowling, "bowl")
	mine.Field = BestFieldVs(s.AutoCall(batting, bowling, "bat").Approach)
	mine.Stroke = mine.Stroke && bowlStroke != ""
	return &mine, true
}

// readRoll is this over's roll for the bot's read. It comes from the seed,
// innings and over alone, never the ball dice, so a read changes nothing
// but the bot's call.
func (s *InningsState) readRoll() float64 {
	return rand.New(rand.NewSource(s.Seed ^ botReadSalt ^ int64(s.Innings)<<16 ^ int64(s.Over))).Float64()
}
