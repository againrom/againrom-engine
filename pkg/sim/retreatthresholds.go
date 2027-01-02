package sim

// RetreatThresholds holds the absolute HP cutoffs for backing off and fleeing.
type RetreatThresholds struct {
	Withdraw, Wimpy int32
}

// BacksOff reports whether hp is low enough to back off.
func (t RetreatThresholds) BacksOff(hp int32) bool { return hp <= t.Withdraw }

// Flees reports whether hp is low enough to flee.
func (t RetreatThresholds) Flees(hp int32) bool { return hp <= t.Wimpy }

// RetreatThresholds returns the unit's current thresholds.
func (e *Entity) RetreatThresholds() RetreatThresholds {
	return RetreatThresholds{Withdraw: e.Withdraw, Wimpy: e.Wimpy}
}

// SetRetreatThresholds replaces both thresholds, including zeros.
func (e *Entity) SetRetreatThresholds(t RetreatThresholds) {
	e.Withdraw, e.Wimpy = t.Withdraw, t.Wimpy
}
