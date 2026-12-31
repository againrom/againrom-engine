package sim

import "slices"

// stepPass names one pass of a step. A game's step is a list of them, walked
// by stepWorld; every pass runs once, over the whole World.
type stepPass uint8

const (
	// passScript, passGroups, passCellMoves and passBuildings act only on the
	// group phase of the cycle.
	passScript stepPass = iota
	passGroups
	passCellMoves
	passBuildings
	passRecount
	// passWorld is the world phase of the World's clock.
	passWorld
	passMarks
	// passStarted notes the casts that stood before the group pass and the
	// commands; passHeld finds the ones begun since.
	passStarted
	passHeld
	passCommands
	passScriptCasts
	passBuildingCasts
	passWorldEffects
	// passUnits is the walk of the units, each whole (unitOrder).
	passUnits
	// passFacts tells the scripts the health the step has taken and the units
	// its spells have reached.
	passFacts
	// passHands is the weapon decision of a mod, on the units as they acted.
	passHands
	passClose
)

// stepOrder is the step of both games (AI-371, SESS-283, R2-ENGINE-4980,
// R2-ENGINE-5136): the group turn or the world phase, the commands, the bodies
// that cast for a script or a building, the areas (MOVE-473), then the units.
var stepOrder = []stepPass{
	passRecount, passMarks, passStarted,
	passScript, passGroups, passCellMoves, passBuildings, passWorld,
	passCommands, passHeld,
	passScriptCasts, passBuildingCasts, passWorldEffects, passUnits, passFacts, passHands, passClose,
}

// stepRun is what the passes of one step hand to each other. None of it
// outlives the step, so none of it is saved.
type stepRun struct {
	cmds        []Command
	tr          *ScriptTrace
	obs         *castObs
	withdrawals *withdrawalObs
	// phase is the place in the cycle the step began at.
	phase         int32
	buildingCasts []scriptCast
	// started holds the book casts that stood at passStarted, and dueMarked
	// tells that the pass marked the pending script casts it found. deliveries
	// is the number of spells in flight there.
	started    []bookCast
	dueMarked  bool
	deliveries int
	// held names the casters whose cast does not advance in this step.
	held map[EntityID]bool
	// claimed names the units a command of the step owns.
	claimed map[EntityID]bool
}

func (w *World) runStepPass(p stepPass, r *stepRun) {
	groupTurn := r.phase == scriptPassPhase
	switch p {
	case passScript:
		if groupTurn {
			if r.tr != nil {
				r.tr.Pass = true
			}
			w.scriptPassObserved(r.tr, r.obs)
		}
	case passGroups:
		if groupTurn {
			w.readStoredOrders()
			w.engagementPassTraced(r.obs, r.withdrawals)
		}
	case passCellMoves:
		if groupTurn {
			w.retryCellMoves()
		}
	case passBuildings:
		if groupTurn {
			r.buildingCasts = w.buildingCasterPicks()
		}
	case passRecount:
		// The activity is recounted at the head of the group turn, before any
		// pass reads it (AI-654, R2-ENGINE-1016, R2-ENGINE-4543). A World's
		// first Step keeps a mask and stores no group byte: the byte is hashed.
		if groupTurn {
			groupActivities[w.game.activity].recount(w)
		}
		if w.activityCache == nil {
			w.activityCache = w.rom2ActivityMask()
		}
	case passWorld:
		tickClocks[w.game.tickClock].worldPhase(w)
	case passMarks:
		// A world with no layer here has nothing to recompute for one first
		// present later in the step.
		if len(w.effects) == 0 && len(w.areaCosts) == 0 {
			w.areaCostLive = true
		}
		// The marks age before any pass sets one, so a mark stands its full
		// life in steps.
		w.decaySpellEffects()
	case passStarted:
		r.started, r.dueMarked, r.deliveries = slices.Clone(w.bookCasts), true, len(w.deliveries)
		for i := range w.casts {
			w.casts[i].due = true
		}
	case passHeld:
		r.held = w.castsBegunSince(r.started)
		for i := r.deliveries; i < len(w.deliveries); i++ {
			w.deliveries[i].fresh = true
		}
	case passCommands:
		if w.weaponTurn != nil {
			w.weaponTurn.orders = nil
		}
		r.claimed = unionOfClaims(r.claimed, w.applyCommands(r.cmds, r.obs))
	case passScriptCasts:
		w.walk.waits = true
		w.landScriptCasts(r.dueMarked, r.obs)
	case passBuildingCasts:
		// The building casts join behind the release of the pending ones, so
		// each lands a step later (AI-1579, R2-ENGINE-1262).
		w.queueCasts(r.buildingCasts)
	case passWorldEffects:
		// The shared effect list precedes the actors' attachments
		// (MAGIC-POISONPHASE-159). Root and append order determine whether a
		// released child runs this pass.
		w.stepSavedWorldEffects(r.obs)
	case passUnits:
		if r.tr != nil {
			r.tr.Won, r.tr.Lost, r.tr.Outcome = w.won, w.lost, w.outcome
		}
		if ready := w.walkUnits(r); len(ready) != 0 {
			var search collectSearch
			orders := search.orders(w, ready, nil, true)
			if r.obs != nil {
				r.obs.collect = search
			}
			for i := range orders {
				orders[i].Group = uint32(i + 1)
			}
			w.applyCommands(orders, r.obs)
			search.resumeWalks(w, orders)
		}
	case passFacts:
		w.tellFacts()
	case passHands:
		w.stepHandRule(r)
	case passClose:
		w.closeStep(r)
	}
}

// castsBegunSince names the casters whose wind-up began after before was
// taken. A cast begun at step s first counts down at s+1 (R2-ENGINE-1262).
func (w *World) castsBegunSince(before []bookCast) map[EntityID]bool {
	var begun map[EntityID]bool
	for i := range w.bookCasts {
		c := &w.bookCasts[i]
		if c.Phase != bookCharging {
			continue
		}
		at := slices.IndexFunc(before, func(b bookCast) bool { return b.Caster == c.Caster })
		if at >= 0 && before[at].Phase == bookCharging && before[at].Remaining == c.Remaining && before[at].flight() == c.flight() {
			continue
		}
		if begun == nil {
			begun = make(map[EntityID]bool)
		}
		begun[c.Caster] = true
	}
	return begun
}
