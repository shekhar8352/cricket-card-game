package engine

// mul is a * b, rounded before anything is added to it. Some processors
// (Apple silicon, other arm64) otherwise work out a*b + c in one step and
// round once, which can change the last digit. At an exact threshold that is
// enough to change a captain's call, so the same seed would play a different
// match on a Mac than on the server. Use it for any product added to or
// subtracted from something else that decides how a match plays.
func mul(a, b float64) float64 { return float64(a * b) }
