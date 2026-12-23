package ui

import "time"

// cadence is the one rule of a presentation clock: the least time after a
// stamp at which the next step, flip or show is admitted. Every animated
// presentation asks its clock through due, step or reached and nowhere else;
// elapsed-time measurements (durations, timeouts, windows) are not cadences
// and stay where they are.
type cadence time.Duration

// past is the cadence of a clock that waits strictly longer than period.
func past(period time.Duration) cadence { return cadence(period + 1) }

// due reports whether the cadence admits at now, given the stamp last. A
// stamp in the future is not yet due.
func (c cadence) due(last, now time.Time) bool { return now.Sub(last) >= time.Duration(c) }

// step is due for a clock that keeps its stamp: an admitted step stamps now,
// and a clock with no stamp yet is admitted.
func (c cadence) step(last *time.Time, now time.Time) bool {
	if !last.IsZero() && !c.due(*last, now) {
		return false
	}
	*last = now
	return true
}

// reached reports whether now is at or past the deadline.
func reached(deadline, now time.Time) bool { return cadence(0).due(deadline, now) }
