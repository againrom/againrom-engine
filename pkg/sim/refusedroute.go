package sim

// refusedRoute names the walk a refused route ends: the order machine reads the
// actor's walk state when it consumes the route-failure flag, and each state
// has one row of refusedAnswers.
type refusedRoute uint8

const (
	refusedPursuit refusedRoute = iota
	refusedWalk
	refusedFlee
	refusedRetreatFailure
)

// refusedAnswer is one row of the refused-route answer.
type refusedAnswer struct {
	// failedIsNone takes the no-victim outcome when the picked victim's order
	// is not written either.
	failedIsNone bool
	// progress restarts a Retreat actor's strike progress once it holds a
	// victim (AI-365: R0005 writes progress 1 and counter 0).
	progress bool
	// keepPhase restores the action phase and countdown the order rewrote.
	keepPhase bool
}

// refusedAnswers is the one table of refused-route answers. The pick is the
// hostile nearest within reach for every row (reacquisitionVictim, AI-327,
// AI-360, AI-361, AI-ROUTE-045), and so is the answer without one
// (answerRefusedNone); the rows differ in what a victim does to the strike.
var refusedAnswers = [...]refusedAnswer{
	refusedPursuit: {failedIsNone: true},
	refusedWalk:    {},
	refusedFlee:    {progress: true},
	// State 0x16's failure tail reinstalls strike progress, phase kept (AI-365).
	refusedRetreatFailure: {progress: true, keepPhase: true},
}

// answerRefusedRoute is the order machine's answer to a refused route for
// actor i in walk state r: the reach pick becomes its acquisition order, and
// the row of refusedAnswers decides the rest.
func (w *World) answerRefusedRoute(i int, r refusedRoute) {
	a := refusedAnswers[r]
	e := &w.entities[i]
	phase, countdown := e.AttackPhase, e.AttackCountdown
	if o := w.savedOrder(e.ID); o != nil {
		o.Raw[8] = 0
	}
	victim := w.reacquisitionVictim(i)
	if victim >= 0 && w.engageRefused(i, true) {
		// The pick is written before the suppression idles the order, and
		// the strike setter is not reached (AI-542).
		w.idlePick(i, w.entities[victim].ID)
		if a.keepPhase {
			e.AttackPhase, e.AttackCountdown = phase, countdown
		}
		return
	}
	if victim < 0 {
		w.answerRefusedNone(i)
		return
	}
	if w.KeepsQueuedVictim() && !(e.HasAttackTarget && e.AttackTargetKind == AttackTargetUnit && e.AttackTarget == w.entities[victim].ID) {
		// The tail installs its pick as the active victim at once: it does
		// not wait behind a running strike (UNIT-625).
		e.AttackPhase, e.AttackCountdown = AttackReady, 0
	}
	if !w.orderAcquire(i, w.entities[victim].ID) {
		if a.failedIsNone {
			w.answerRefusedNone(i)
			return
		}
		if w.KeepsQueuedVictim() {
			e.AttackPhase, e.AttackCountdown = phase, countdown
		}
	}
	if !e.HasAttackTarget {
		return
	}
	if a.keepPhase {
		e.AttackPhase, e.AttackCountdown = phase, countdown
		w.noteStruck(e.ID, StruckVictim{Target: e.AttackTarget, Kind: e.AttackTargetKind})
	}
	if a.progress && e.ActorState == actorStateRetreat {
		e.Retreat.restartStrike()
	}
}

// answerRefusedNone is the re-pick's answer with no victim in range: the walk
// ends, the victim field keeps what it holds with the order idle over it, and
// a computer's unit looks around (AI-328, AI-542, R2-ENGINE-1019).
func (w *World) answerRefusedNone(i int) {
	e := &w.entities[i]
	w.clearOrder(i)
	e.AcquirePursuit = false
	e.PursuitIdle = e.HasAttackTarget && e.AttackTargetKind == AttackTargetUnit
	computer := w.computerControlledUnit(*e)
	if o := w.savedOrder(e.ID); o != nil {
		o.Raw[8] = 0
		if computer {
			o.Raw[8] = 0xb
		}
	}
	if computer {
		w.stepIdleTurn(i)
	}
}

// restartStrike is the one writer of the retreat strike progress reset:
// progress 1, counter 0 and the completion latch cleared (AI-365).
func (r *RetreatContinuation) restartStrike() {
	r.Progress, r.Counter, r.Complete = 1, 0, false
}
