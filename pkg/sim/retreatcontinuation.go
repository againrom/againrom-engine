package sim

// RetreatContinuation separates the pending policy order from current progress.
type RetreatContinuation struct {
	Known, Pending, Failure, Complete bool
	X, Y                              int32
	Progress, Counter                 uint8
}

func (w *World) executorProgress(i int) uint8 {
	return uint8(w.admission(i).arm)
}

// retreatContinuationOf is the action a Retreat order finds unit i in: its
// progress, the passes since its install and whether it has ended
// (AI-RETREAT-272, AI-364).
func (w *World) retreatContinuationOf(i int, progress, passes uint8) RetreatContinuation {
	e := &w.entities[i]
	complete := e.AttackPhase == AttackBoundaryOne ||
		e.HeldOrder.Kind == HeldOrderResidue && e.HeldOrder.Complete != 0
	return RetreatContinuation{Known: true, Progress: progress, Counter: passes, Complete: complete}
}

// orderPasses is the count of passes since unit i's strike or cast was
// installed, the byte +0x15 of its order (AI-1512).
func (w *World) orderPasses(i int, progress uint8) uint8 {
	switch progress {
	case 1:
		if o := w.savedOrder(w.entities[i].ID); o != nil {
			return o.Raw[0x15]
		}
	case 2:
		if s := w.orderStateAt(i); s.booked() {
			return w.bookCasts[s.bookAt].Progress
		}
	}
	return 0
}

func (w *World) restoreRetreat(i int, o *SavedActorOrder) bool {
	if w.savedRawRetreatIssue(i, *o) != "" {
		return false
	}
	e := &w.entities[i]
	e.ActorState = actorStateRetreat
	if !e.Retreat.Known {
		progress := o.Raw[9]
		if progress == 0 {
			progress = w.executorProgress(i)
		}
		e.Retreat = w.retreatContinuationOf(i, progress, o.Raw[0x15])
		if to := o.walkCell(); o.Raw[8] == 1 && to.x < w.bounds.Width && to.y < w.bounds.Height {
			e.Retreat.Pending, e.Retreat.X, e.Retreat.Y = true, to.x, to.y
		}
	}
	return true
}

func (w *World) ensureRetreatContinuation(i int) {
	e := &w.entities[i]
	if !e.Retreat.Known {
		e.Retreat = RetreatContinuation{Known: true, Progress: w.executorProgress(i)}
	}
}

func (w *World) retreatExecutorActive(i int) bool {
	return w.executorActive(i, w.entities[i].Owner != 0)
}

// groupSleeps excludes the first game's owner-zero actors.
func (w *World) groupSleeps(i int) bool {
	return (w.game.activity == activityByMask || w.computerControlledUnit(w.entities[i])) && !w.executorActive(i, true)
}

// executorActive gates entry at zero progress. The first game keeps
// the saved group count even for a human player. The second exempts
// human players from its activity mask.
func (w *World) executorActive(i int, ungrouped bool) bool {
	e := w.entities[i]
	if w.safeMode || w.game.activity == activityByMask && w.HumanOwner(e.Owner) {
		return true
	}
	if a := w.rom2ActivityMask(); a != nil {
		return a.actorActive(&e)
	}
	if g := w.savedGroupFor(e.ID); g != nil {
		return w.groupAwake(g)
	}
	return ungrouped
}

func (w *World) dispatchRetreatPending(i int) {
	e := &w.entities[i]
	if !e.Retreat.Pending {
		return
	}
	x, y := e.Retreat.X, e.Retreat.Y
	e.Retreat.Pending = false
	e.clearAttack()
	w.clearOrder(i)
	e.TargetX, e.TargetY, e.HasTarget = x, y, true
	w.answerRefusedFlee(i)
	if e.HasAttackTarget {
		e.Retreat.restartStrike()
	}
}

// AI-365. A supplied active failure is consumed independently of pending dispatch.
func (w *World) retreatFailureTail(i int) {
	e := &w.entities[i]
	if !e.Retreat.Failure {
		return
	}
	e.Retreat.Failure = false
	e.Retreat.Pending = false
	w.answerRefusedRoute(i, refusedRetreatFailure)
}

func (w *World) stepRetreatExecutor(i int) bool {
	e := &w.entities[i]
	if e.PendingOrder.Kind != PendingNone && e.Retreat.Known {
		if !e.Alive() || e.OffMap {
			return false
		}
		cleared := w.consumeRetreatProgress(i)
		return cleared || e.Retreat.Progress != 0 && e.AttackPhase == AttackReady
	}
	if e.ActorState != actorStateRetreat {
		e.Retreat = RetreatContinuation{}
		return false
	}
	if !e.Alive() || e.OffMap {
		return false
	}
	w.ensureRetreatContinuation(i)
	entered := e.Retreat.Progress
	if entered == 0 && !w.retreatExecutorActive(i) {
		return false
	}
	if m := w.motionFor(e.ID); m != nil && m.Current && m.Mover[0x98] != 0 {
		e.Retreat.Failure = true
		clearRetreatFailure(&m.Mover)
	}
	cleared := false
	if entered != 0 {
		if w.consumeRetreatProgress(i) {
			cleared = true
			if (e.Retreat.Pending || w.orderRow(*e) != QueuedTurns) && e.AttackPhase == AttackReady {
				e.clearActiveAttack()
			}
		}
	} else {
		w.dispatchRetreatPending(i)
		turns := w.orderRow(*e) == QueuedTurns
		if !e.Retreat.Pending && !turns {
			e.clearActiveAttack()
		}
		if !e.Retreat.Pending && e.HasAttackTarget && turns {
			e.Retreat.restartStrike()
		}
	}
	w.retreatFailureTail(i)
	return cleared && e.Retreat.Progress == 0
}

// retreatStrikeEnded reports a completed strike, or none left to complete.
func (w *World) retreatStrikeEnded(i int) bool {
	e := w.entities[i]
	return e.Retreat.Complete || e.HeldOrder.Kind == HeldOrderResidue && e.HeldOrder.Complete != 0 ||
		e.PendingOrder.Kind == PendingNone && !e.HasAttackTarget && e.AttackPhase == AttackReady
}

// consumeRetreatProgress is one executor pass over the retained progress. Only
// a strike and a cast raise the counter (AI-RETREAT-272, AI-534,
// R2-ENGINE-553).
func (w *World) consumeRetreatProgress(i int) bool {
	e := &w.entities[i]
	if e.Retreat.Progress == 0 {
		return false
	}
	if e.Retreat.Progress == 1 || e.Retreat.Progress == 2 {
		e.Retreat.Counter++
	}
	complete := false
	switch e.Retreat.Progress {
	case 1:
		complete = w.retreatStrikeEnded(i) && e.Retreat.Counter > 2
	case 2:
		complete = !w.castHolds(i, waitRetreatProgress) && e.Retreat.Counter > 2
	case 3:
		complete = e.Transit == 0 && !w.motionActive(e.ID)
	case 4:
		complete = !w.stoneCursed(i)
	}
	if complete {
		e.Retreat.Progress, e.Retreat.Complete = 0, false
	}
	return complete
}

// stepRetreat runs unit i's retreat executor and reports that the retreat
// holds it from its walk and its strike in this step.
func (w *World) stepRetreat(i int) bool {
	hold := w.stepRetreatExecutor(i)
	e := &w.entities[i]
	return hold || e.PendingOrder.Kind == PendingNone && e.ActorState == actorStateRetreat && e.Retreat.Known && e.Retreat.Progress == 0 && e.HasAttackTarget && (e.Retreat.Pending || w.orderRow(*e) != QueuedTurns)
}

func (w *World) observeRetreatCompletion(i int) {
	e := &w.entities[i]
	if (e.ActorState == actorStateRetreat || e.PendingOrder.Kind != PendingNone) && e.Retreat.Known && e.Retreat.Progress == 1 &&
		(e.AttackPhase == AttackBoundaryOne || e.AttackPhase == AttackReady && e.PendingOrder.Kind == PendingNone) {
		e.Retreat.Complete = true
	}
}
