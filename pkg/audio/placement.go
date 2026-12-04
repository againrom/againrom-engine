package audio

// GainUnit is the fixed-point unit every gain and pan term in this package is
// expressed over. It is a DECODED value and not a round number chosen for
// convenience: spec.md's Terms section ties it directly to the original —
// "the unit is 10000 because that is the clamp the original applies to both
// of its own positional terms" — so a Placement's Left and Right are integers
// in [0, GainUnit] by the same rule the original enforces on its own two
// values.
const GainUnit = 10000

// Placement is one play's left and right gains, each an integer in
// [0, GainUnit] (spec Terms). It carries no sample and no position of its
// own: SpatialPlacement is the one function that produces one, and Stereo is
// the one function that consumes one.
type Placement struct {
	Left, Right int
}

// clampGain folds a computed gain back into [0, GainUnit]. The placement
// algebra can carry a term as high as 2*gain into this division — a fully
// panned nearby sound scales gain by up to 2*GainUnit on its near side — so
// the upper clamp is reached in that ordinary case and not only on malformed
// input.
func clampGain(g int64) int {
	switch {
	case g < 0:
		return 0
	case g > GainUnit:
		return GainUnit
	default:
		return int(g)
	}
}
