package engine

import "math/rand"

// Randomness is keyed by position in the match: (match seed, innings, over,
// slot). Each delivery draws from its own stream (slot = its index within the
// over, extras included) and each of an over's decisions (the batting call,
// the field, either masterstroke) from a slot of its own. A paused innings
// therefore needs no random state to resume, the calls made in one over never
// shift the luck of later overs, and a call made one way or another never
// changes the other side's luck, so alternatives can be compared on the same
// luck.
const (
	slotBatCall = 1000 + iota
	slotFieldCall
	slotBatStroke
	slotBowlStroke
	slotBatHand  // over 0 only: dealing the batting side's hand
	slotBowlHand // over 0 only: dealing the bowling side's hand
	slotBatCard
	slotBowlCard
)

// slotReview + the over's delivery index: a close call's review dice.
const slotReview = 2000

// splitMix is a SplitMix64 generator. Its whole state is one word, so it can
// be reset to any position cheaply.
type splitMix struct{ s uint64 }

func (m *splitMix) Uint64() uint64 {
	m.s += 0x9E3779B97F4A7C15
	return mix64(m.s)
}

func (m *splitMix) Int63() int64 { return int64(m.Uint64() >> 1) }

func (m *splitMix) Seed(seed int64) { m.s = uint64(seed) }

// mix64 is the SplitMix64 finaliser.
func mix64(z uint64) uint64 {
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	return z ^ (z >> 31)
}

// dice hands out the random stream for a position. It is not safe for
// concurrent use; each innings in play owns one.
type dice struct {
	src splitMix
	r   *rand.Rand
}

func newDice() *dice {
	d := &dice{}
	d.r = rand.New(&d.src)
	return d
}

// at resets the stream to a position and returns it. The returned *rand.Rand
// is shared: a later call to at moves it to the new position.
func (d *dice) at(seed int64, innings, over, slot int) *rand.Rand {
	h := mix64(uint64(seed))
	h = mix64(h ^ (uint64(innings)+1)*0xD6E8FEB86659FD93)
	h = mix64(h ^ (uint64(over)+1)*0xA0761D6478BD642F)
	h = mix64(h ^ (uint64(slot)+1)*0xE7037ED1A0B428DB)
	d.src.s = h
	return d.r
}
