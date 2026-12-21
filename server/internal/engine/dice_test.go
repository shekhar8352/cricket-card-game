package engine

import "testing"

func firstValues(d *dice, seed int64, innings, over, slot, n int) []int64 {
	r := d.at(seed, innings, over, slot)
	out := make([]int64, n)
	for i := range out {
		out[i] = r.Int63()
	}
	return out
}

// The same position always gives the same stream, even after other
// positions have been drawn in between.
func TestDiceSameKeySameStream(t *testing.T) {
	d := newDice()
	a := firstValues(d, 42, 1, 3, 2, 20)
	_ = firstValues(d, 99, 0, 0, 0, 5)
	b := firstValues(newDice(), 42, 1, 3, 2, 20)
	c := firstValues(d, 42, 1, 3, 2, 20)
	for i := range a {
		if a[i] != b[i] || a[i] != c[i] {
			t.Fatalf("value %d differs: %d %d %d", i, a[i], b[i], c[i])
		}
	}
}

// Changing any part of the position changes the stream.
func TestDiceKeysDiffer(t *testing.T) {
	d := newDice()
	keys := [][4]int64{{42, 1, 3, 2}, {42, 1, 4, 2}, {42, 0, 3, 2}, {43, 1, 3, 2}, {42, 1, 3, 3}, {42, 1, 3, slotBatCall}, {42, 1, 3, slotFieldCall}, {42, 1, 3, slotBatStroke}, {42, 1, 3, slotBowlStroke}}
	seen := map[int64][4]int64{}
	for _, k := range keys {
		v := d.at(k[0], int(k[1]), int(k[2]), int(k[3])).Int63()
		if prev, ok := seen[v]; ok {
			t.Fatalf("keys %v and %v give the same first value", prev, k)
		}
		seen[v] = k
	}
}

// Draws spread evenly across buckets.
func TestDiceUniform(t *testing.T) {
	d := newDice()
	var buckets [10]int
	for o := 0; o < 100; o++ {
		for k := 0; k < 1000; k++ {
			buckets[d.at(7, 0, o, k).Intn(10)]++
		}
	}
	for b, n := range buckets {
		if n < 9700 || n > 10300 {
			t.Errorf("bucket %d has %d draws, want 10000 ± 3%%", b, n)
		}
	}
}
