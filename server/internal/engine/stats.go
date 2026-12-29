package engine

import "slices"

func LevelCap(r Rarity) int {
	switch r {
	case RarityBronze:
		return 5
	case RaritySilver:
		return 7
	case RarityGold:
		return 9
	case RarityLegend:
		return 10
	default:
		return 5
	}
}

// GrowthShare is how much of the gap between a skill and 99 a fully trained
// card has closed, in percent.
const GrowthShare = 40

// GrowthGap marks a card that grows by closing the gap to 99 (Card.Growth).
// Cards saved in older matches have no mark and keep the old growth, +2 a
// level, so those matches read and finish with the strengths they started with.
const GrowthGap = 1

// Grown is skill v at a level under the GrowthGap rule, for a card without a
// training path.
func Grown(v, level, cap int) int {
	return GrownBy(v, level, cap, GrowthShare)
}

// GrownBy is skill v at a level when a fully trained card closes share percent
// of its gap to 99. Whole numbers only, so every processor agrees.
func GrownBy(v, level, cap, share int) int {
	level = clamp(level, 1, cap)
	if level == 1 {
		return v
	}
	d := 100 * (cap - 1)
	return v + (2*(99-v)*share*(level-1)+d)/(2*d)
}

// LevelBonus is what the old growth adds to each main skill.
func LevelBonus(level int) int {
	if level < 1 {
		return 0
	}
	return (level - 1) * 2
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func applyLevel(c Card) Attributes {
	up := func(_ string, v int) int { return clamp(v+LevelBonus(c.Level), 1, 99) }
	if c.Growth == GrowthGap {
		path, chosen := PathFor(c.Role, c.Path)
		up = func(skill string, v int) int {
			share := GrowthShare
			if chosen {
				share = path.Other
				if slices.Contains(path.Skills, skill) {
					share = path.Main
				}
			}
			return GrownBy(v, c.Level, LevelCap(c.Rarity), share)
		}
	}
	a := c.Attrs
	switch c.Role {
	case RoleBAT:
		a.Technique = up("technique", a.Technique)
		a.Power = up("power", a.Power)
		a.Timing = up("timing", a.Timing)
		a.VsPace = up("vs_pace", a.VsPace)
		a.VsSpin = up("vs_spin", a.VsSpin)
		a.Temperament = up("temperament", a.Temperament)
		a.Running = up("running", a.Running)
	case RoleWK:
		a.Technique = up("technique", a.Technique)
		a.Power = up("power", a.Power)
		a.Timing = up("timing", a.Timing)
		a.Temperament = up("temperament", a.Temperament)
		a.Keeping = up("keeping", a.Keeping)
		a.Stumping = up("stumping", a.Stumping)
		a.Reflexes = up("reflexes", a.Reflexes)
	case RoleAR:
		a.Technique = up("technique", a.Technique)
		a.Power = up("power", a.Power)
		a.Accuracy = up("accuracy", a.Accuracy)
		a.Variation = up("variation", a.Variation)
		a.WicketTaking = up("wicket_taking", a.WicketTaking)
	case RoleBOWL:
		a.Accuracy = up("accuracy", a.Accuracy)
		a.Variation = up("variation", a.Variation)
		a.WicketTaking = up("wicket_taking", a.WicketTaking)
		a.Movement = up("movement", a.Movement)
		a.DeathBowling = up("death_bowling", a.DeathBowling)
	}
	return a
}

func Effective(c Card) Attributes {
	return applyLevel(c)
}

func Overall(c Card) int {
	a := Effective(c)
	switch c.Role {
	case RoleBAT:
		return clamp((a.Technique*25+a.Power*20+a.Timing*15+a.VsPace*10+a.VsSpin*10+a.Temperament*10+a.Running*10)/100, 1, 99)
	case RoleWK:
		bat := (a.Technique*30 + a.Power*20 + a.Timing*20 + a.Temperament*15 + a.Running*15) / 100
		keep := (a.Keeping*50 + a.Stumping*30 + a.Reflexes*20) / 100
		return clamp((bat*55+keep*45)/100, 1, 99)
	case RoleAR:
		bat := (a.Technique*35 + a.Power*25 + a.Timing*20 + a.VsPace*10 + a.VsSpin*10) / 100
		bowl := (a.Accuracy*30 + a.Variation*25 + a.WicketTaking*30 + a.Movement*15) / 100
		return clamp((bat+bowl)/2, 1, 99)
	case RoleBOWL:
		return clamp((a.Accuracy*25+a.Variation*20+a.WicketTaking*25+a.Movement*15+a.DeathBowling*15)/100, 1, 99)
	default:
		return 50
	}
}

func BatterSkill(c Card, bt BowlType) float64 {
	a := Effective(c)
	vs := a.VsPace
	if bt == BowlSpin {
		vs = a.VsSpin
	}
	return mul(float64(a.Technique), 0.5) + mul(float64(a.Power), 0.3) + mul(float64(vs), 0.2)
}

func BowlerSkill(c Card) float64 {
	a := Effective(c)
	return mul(float64(a.Accuracy), 0.4) + mul(float64(a.Variation), 0.3) + mul(float64(a.WicketTaking), 0.3)
}

func HasTrait(c Card, code string) bool {
	for _, t := range c.Traits {
		if t == code {
			return true
		}
	}
	return false
}

func CardByID(cards []Card, id string) *Card {
	for i := range cards {
		if cards[i].ID == id {
			return &cards[i]
		}
	}
	return nil
}

func Keeper(cards []Card) *Card {
	for i := range cards {
		if cards[i].Role == RoleWK {
			return &cards[i]
		}
	}
	return nil
}

func ZoneFielder(fielding []Card, bowlerID string, zone Zone) *Card {
	// Fixed template: remaining 5 fielders (non-bowler, non-WK) cover 8 zones.
	// WK always covers keeper. Bowler covers pitch (caught-and-bowled).
	wk := Keeper(fielding)
	var others []Card
	for _, c := range fielding {
		if c.ID == bowlerID {
			continue
		}
		if wk != nil && c.ID == wk.ID {
			continue
		}
		others = append(others, c)
	}
	if len(others) == 0 {
		if wk != nil {
			return wk
		}
		return nil
	}
	idx := zoneIndex(zone) % len(others)
	return &others[idx]
}

func zoneIndex(z Zone) int {
	for i, z2 := range FieldZones {
		if z2 == z {
			return i
		}
	}
	return 0
}
