package sim

import "slices"

// stepPass names one pass of a step. A game's step is a list of them, walked
// by stepWorld; every pass runs once, over the whole World.
type stepPass uint8

const (
	// passScript, passGroups, passCellMoves, passPatrols, passWithdrawals and
	// passBuildings act only on the group phase of the cycle.
	passScript stepPass = iota
	passGroups
	passCellMoves
	passPatrols
	passWithdrawals
	passBuildings
	passRecount
	// passSessionWorld and passNativeWorld are the world phase of each clock.
	passSessionWorld
	passNativeWorld
	passUndying
	passStanding
	passMarks
	// passStarted notes the casts that stood before the group pass and the
	// commands; passHeld finds the ones begun since.
	passStarted
	passHeld
	// passInterrupts finds the casts the commands are about to replace, in a
	// step that advances casts before it takes commands.
	passInterrupts
	passCommands
	passScriptCasts
	passBuildingCasts
	passWorldEffects
	passActorEffects
	passPickups
	passPendingOrders
	passTurns
	passCasts
	passAutoCasts
	passSupport
	passOrders
	passWalk
	passStrikes
	passClose
)

// sessionStepOrder is the first game's step. It takes the commands after the
// effects and the casts of the step, where AI-371 and SESS-283 drain them
// before both (DIV-7052).
var sessionStepOrder = []stepPass{
	passPickups, passPendingOrders, passUndying,
	passScript, passGroups, passPatrols, passWithdrawals, passBuildings, passSessionWorld,
	passStanding, passMarks,
	passWorldEffects, passActorEffects, passScriptCasts, passBuildingCasts,
	passTurns, passInterrupts, passCasts, passCommands, passAutoCasts, passSupport,
	passOrders, passWalk, passStrikes, passClose,
}

// nativeStepOrder is the second game's step (R2-ENGINE-4980, R2-ENGINE-5136):
// the group turn or the world phase, the commands, the bodies that cast for a
// script or a building, the areas, then the actors, whose effects precede
// their orders.
var nativeStepOrder = []stepPass{
	passRecount, passUndying, passStanding, passMarks, passStarted,
	passScript, passGroups, passCellMoves, passBuildings, passNativeWorld,
	passCommands, passHeld,
	passScriptCasts, passBuildingCasts, passWorldEffects, passActorEffects,
	passPickups, passPendingOrders,
	passTurns, passCasts, passAutoCasts, passSupport,
	passOrders, passWalk, passStrikes, passClose,
}

// stepRun is what the passes of one step hand to each other. None of it
// outlives the step, so none of it is saved.
type stepRun struct {
	cmds        []Command
	tr          *ScriptTrace
	obs         *castObs
	withdrawals *withdrawalObs
	// phase is the place in the cycle the step began at.
	phase int32
	// standing names the actors whose death this step still has to award.
	standing      map[EntityID]bool
	pickedUp      []EntityID
	buildingCasts []scriptCast
	// started holds the book casts that stood at passStarted, and dueMarked
	// tells that the pass marked the pending script casts it found.
	started   []bookCast
	dueMarked bool
	// held names the casters whose cast does not advance in this step.
	held         map[EntityID]bool
	released     map[EntityID]bool
	claimed      map[EntityID]bool
	retreatHolds []bool
	cellHeld     []bool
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
			w.engagementPassTraced(r.obs, r.withdrawals)
		}
	case passCellMoves:
		if groupTurn {
			w.retryCellMoves()
		}
	case passPatrols:
		if groupTurn {
			w.actorPass()
		}
	case passWithdrawals:
		if groupTurn {
			w.withdrawalPassObserved(r.withdrawals)
		}
	case passBuildings:
		if groupTurn {
			r.buildingCasts = w.buildingCasterPicks()
		}
	case passRecount:
		// The mask is recounted at the head of the group turn, before any pass
		// reads it (AI-654, R2-ENGINE-1016, R2-ENGINE-4543). A World's first
		// Step keeps a count and stores no group byte: the byte is hashed.
		if groupTurn {
			w.recountROM2Activity()
		}
		if w.activityCache == nil {
			w.activityCache = w.rom2ActivityMask()
		}
	case passSessionWorld:
		w.runSessionWorldPhase(r.obs)
	case passNativeWorld:
		if r.phase == worldPassPhase {
			w.summonCapPass()
			w.periodicBuildings(r.obs)
		}
	case passUndying:
		// An undying unit has not died at any health, so a script pass that
		// clears it below zero starts a death this step awards (DIV-4009).
		for i := range w.entities {
			if w.entities[i].Undying {
				r.standing[w.entities[i].ID] = true
			}
		}
	case passStanding:
		// A world with no layer here has nothing to recompute for one first
		// present later in the step.
		if len(w.effects) == 0 && len(w.areaCosts) == 0 {
			w.areaCostLive = true
		}
		for i := range w.entities {
			if !w.entities[i].Dead() {
				r.standing[w.entities[i].ID] = true
			}
		}
	case passMarks:
		// The marks age before any pass sets one, so a mark stands its full
		// life in steps.
		w.decaySpellEffects()
	case passStarted:
		r.started, r.dueMarked = slices.Clone(w.bookCasts), true
		for i := range w.casts {
			w.casts[i].due = true
		}
	case passHeld:
		r.held = w.castsBegunSince(r.started)
	case passInterrupts:
		r.held = unionOfClaims(r.held, w.manualActionInterruptions(r.cmds))
	case passCommands:
		r.claimed = unionOfClaims(r.claimed, w.applyCommands(r.cmds, r.obs))
	case passScriptCasts:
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
	case passActorEffects:
		w.stepAttachedEffects()
	case passPickups:
		r.pickedUp = w.stepSackPickups(r.obs)
	case passPendingOrders:
		// A cast begun from the queue counts its wind-up from the next step, as
		// one begun by a command does (R2-ENGINE-1262, MAGIC-CASTTICK-030).
		before := slices.Clone(w.bookCasts)
		w.takePendingOrders(r.pickedUp)
		r.held = unionOfClaims(r.held, w.castsBegunSince(before))
	case passTurns:
		// An active turn takes the actor's one advance of the step before any
		// cast winds up.
		w.advanceTurns()
	case passCasts:
		// released names the casts that ended in this step: it keeps the
		// automatic cast away and holds recovery still for the release step.
		// A command's claim keeps only the automatic cast away.
		r.released = w.stepBookCasts(r.obs, r.held)
		r.released = unionOfClaims(r.released, w.stepScrollCasts(r.obs, r.held))
		r.claimed = unionOfClaims(r.released, r.claimed)
	case passAutoCasts:
		// An explicit attack or cast owns the actor and makes every automatic
		// candidate lose without cost or queueing (autoCastMoment).
		w.stepAutoCasts(r.claimed)
	case passSupport:
		w.stepComputerSupport(r.claimed)
	case passOrders:
		if r.tr != nil {
			r.tr.Won, r.tr.Lost, r.tr.Outcome = w.won, w.lost, w.outcome
		}
		w.stepPickupCompletions(r.pickedUp)
		r.retreatHolds = w.stepRetreatExecutors()
		w.pruneStructureUses()
		w.takePendingAttacks()
		w.syncFootprints()
	case passWalk:
		w.walkPass(r)
	case passStrikes:
		w.strikePass(r)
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
