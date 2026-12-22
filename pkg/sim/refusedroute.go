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

// refusedNone is what a refused route leaves when the reach pick names no
// victim, or, in the second game, names one for a suppressed acquirer.
type refusedNone uint8

const (
	// noneStays writes nothing: the actor stays where the walk ended.
	noneStays refusedNone = iota
	// noneIdle idles the pursuit and leaves the victim field as it was.
	noneIdle
	// noneClear clears the pending order and the victim.
	noneClear
)

// refusedAnswer is one row of the refused-route answer.
type refusedAnswer struct {
	// none is the outcome with no victim in reach.
	none refusedNone
	// failedIsNone takes the none outcome when the picked victim's order is
	// not written either.
	failedIsNone bool
	// progress restarts a Retreat actor's strike progress once it holds a
	// victim (AI-365: R0005 writes progress 1 and counter 0).
	progress bool
	// keepPhase restores the action phase and countdown the order rewrote.
	keepPhase bool
}

// refusedAnswers is the one table of refused-route answers. The pick is the
// hostile nearest within reach for every row (reacquisitionVictim, AI-327,
// AI-360, AI-361, AI-ROUTE-045); the rows differ in what the walk state leaves
// without one.
var refusedAnswers = [...]refusedAnswer{
	// The failure exit idles the order and never writes the victim (AI-328).
	refusedPursuit: {none: noneIdle, failedIsNone: true},
	// A walk with no victim stays with none in reach (AI-648, AI-649).
	refusedWalk: {none: noneStays},
	// A refused flee clears the order and the victim (AI-ROUTE-045, AI-328).
	refusedFlee: {none: noneClear, progress: true},
	// State 0x16's failure tail reinstalls strike progress, phase kept (AI-365).
	refusedRetreatFailure: {none: noneClear, progress: true, keepPhase: true},
}

// answerRefusedRoute is the order machine's answer to a refused route for
// actor i in walk state r: the reach pick becomes its acquisition order, and
// the row of refusedAnswers decides the rest.
func (w *World) answerRefusedRoute(i int, r refusedRoute) {
	a := refusedAnswers[r]
	e := &w.entities[i]
	phase, countdown := e.AttackPhase, e.AttackCountdown
	if o := w.savedOrder(e.ID); o != nil {
		emptyRouteRules[w.game.orders.emptyRoute].clearPick(o)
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
	if victim < 0 || emptyRouteRules[w.game.orders.emptyRoute].suppresses(w, *e) {
		w.answerRefusedNone(i, a.none)
		return
	}
	if w.KeepsQueuedVictim() && !(e.HasAttackTarget && e.AttackTargetKind == AttackTargetUnit && e.AttackTarget == w.entities[victim].ID) {
		// The tail installs its pick as the active victim at once: it does
		// not wait behind a running strike (UNIT-625).
		e.AttackPhase, e.AttackCountdown = AttackReady, 0
	}
	if !w.orderAcquire(i, w.entities[victim].ID) {
		if a.failedIsNone {
			w.answerRefusedNone(i, a.none)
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

type emptyRouteRule uint8

const (
	emptyRouteLegacy emptyRouteRule = iota
	emptyRouteRepicks
)

type emptyRouteRow struct {
	walkArm        func(w *World, i int) walkArm
	reacquireReach func(w *World, i int) int64
	answerNone     func(w *World, i int, none refusedNone)
	// clearPick clears a saved order's pick byte when the walk is refused.
	clearPick func(o *SavedActorOrder)
	// suppresses reports whether a suppressed acquirer takes the none answer.
	suppresses func(w *World, e Entity) bool
	// pickOrder writes the reach into a saved order after an idle pick.
	pickOrder func(w *World, i int, o *SavedActorOrder)
	// vetoes reports whether the pick drops the candidate the preference
	// table vetoes; the second game's re-pick calls no scorer and reads no
	// preference table (R2-ENGINE-4423).
	vetoes func(w *World, i, ci int) bool
}

var emptyRouteRules = [...]emptyRouteRow{
	emptyRouteLegacy: {
		walkArm:        (*World).legacyRefusedWalkArm,
		reacquireReach: (*World).entityReach,
		answerNone:     (*World).answerRefusedNoneByRow,
		clearPick:      func(*SavedActorOrder) {},
		suppresses:     (*World).suppressedAcquirer,
		pickOrder:      func(*World, int, *SavedActorOrder) {},
		vetoes:         (*World).targetVetoed,
	},
	emptyRouteRepicks: {
		walkArm:        (*World).repickRefusedWalkArm,
		reacquireReach: (*World).attackRange,
		answerNone:     (*World).answerRefusedNoneRepick,
		clearPick:      func(o *SavedActorOrder) { o.Raw[8] = 0 },
		suppresses:     func(*World, Entity) bool { return false },
		vetoes:         func(*World, int, int) bool { return false },
		pickOrder: func(w *World, i int, o *SavedActorOrder) {
			o.Raw[0x14] = uint8(w.attackRange(i))
			w.syncCurrentActorOrder(i)
		},
	},
}

func (w *World) answerRefusedNone(i int, none refusedNone) {
	emptyRouteRules[w.game.orders.emptyRoute].answerNone(w, i, none)
}

func (w *World) answerRefusedNoneByRow(i int, none refusedNone) {
	e := &w.entities[i]
	switch none {
	case noneIdle:
		e.PursuitIdle = true
	case noneClear:
		w.clearOrder(i)
		e.clearAttack()
	}
	if o := w.savedOrder(e.ID); o != nil {
		o.Raw[8] = 0
		if w.computerControlledUnit(*e) {
			o.Raw[8] = 0xb
		}
	}
	if w.computerControlledUnit(*e) && !e.Turning() {
		w.stepIdleTurn(i)
	}
}

func (w *World) answerRefusedNoneRepick(i int, _ refusedNone) {
	e := &w.entities[i]
	w.clearOrder(i)
	e.AcquirePursuit = false
	e.PursuitIdle = e.HasAttackTarget && e.AttackTargetKind == AttackTargetUnit
	if o := w.savedOrder(e.ID); o != nil {
		o.Raw[8] = 0
		if w.computerControlledUnit(*e) {
			o.Raw[8] = 0xb
			w.stepIdleTurn(i)
		}
	}
}

// restartStrike is the one writer of the retreat strike progress reset:
// progress 1, counter 0 and the completion latch cleared (AI-365).
func (r *RetreatContinuation) restartStrike() {
	r.Progress, r.Counter, r.Complete = 1, 0, false
}
