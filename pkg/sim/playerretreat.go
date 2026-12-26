package sim

// commandRetreat gives the listed units the Retreat order (AI-RETREAT-270).
func (w *World) commandRetreat(members []int) {
	w.replaceMemberDestinations(members)
	w.newSavedCommandGroup(members, rowGate, groupValues{}, false, w.savedCommandContainer(members), true)
	for _, i := range members {
		// A reserved walk-to-cast is the superseded destination, not started
		// cast progress. Refund it through the existing consumable seam.
		// A started scroll keeps its wind-up and recovery before Retreat runs.
		if !w.orderState(&w.entities[i]).scrollBegun() {
			w.cancelScroll(i)
		}
		w.dropCastApproach(i)
		e := &w.entities[i]
		e.clearPatrol()
		w.clearEscort(i)
		e.PendingOrder = PendingOrder{}
		e.ActorState = actorStateRetreat
		progress := w.executorProgress(i)
		e.Retreat = w.retreatContinuationOf(i, progress, w.orderPasses(i, progress))
		e.clearGroupSpeed()
		// The already committed crossing and loaded attack/cast survive. Only
		// the old pending destination is cancelled (AI-RETREAT-271/272).
		w.clearOrder(i)
		if !w.castHolds(i, waitCastAction) {
			e.clearTurn()
		}
		if e.AttackPhase == AttackReady {
			e.clearAttack()
		}
		w.syncSavedActorCommand(i)
		w.syncSavedHold(i, scriptStand)
	}
}

func (w *World) retreatProgressBusy(i int) bool {
	e := w.entities[i]
	if e.Retreat.Known {
		return e.Retreat.Progress != 0
	}
	return e.Transit != 0 || e.AttackPhase != AttackReady || w.castHolds(i, waitCastAction) || w.stoneCursed(i)
}

// retreatHostiles is the hostile list the Retreat state's flee helper reads and
// whether a living unit stands in it. With none living the state runs the
// ordinary acquisition (AI-RETREAT-273).
func (w *World) retreatHostiles(i int) ([]int, bool) {
	hostile := w.withdrawalHostiles(i, w.fleeTestRadius(i))
	return hostile, anyLiving(w, hostile)
}

// retreatFleeing reports a unit under Retreat that a living hostile keeps
// walking away; only then does the state hold the unit's automatic casts back.
func (w *World) retreatFleeing(i int) bool {
	if w.entities[i].ActorState != actorStateRetreat {
		return false
	}
	_, alive := w.retreatHostiles(i)
	return alive
}

// armRetreat is state 0x16's persistent full-tick decision. Arrival alone
// never clears it. Policy writes pending coordinates independently of progress.
// A flee cell no route serves takes the reacquisition of route failure
// (AI-RETREAT-273) and the state stays Retreat.
func (w *World) armRetreat(i int) {
	e := w.entities[i]
	if e.OffMap || e.Owner == 0 || e.PendingOrder.Kind != PendingNone {
		return
	}
	w.ensureRetreatContinuation(i)
	hostile, alive := w.retreatHostiles(i)
	if !alive {
		if !w.retreatProgressBusy(i) {
			w.acquireStanding(i)
		}
		return
	}
	if w.teleportEscape(i, hostile, int64(e.ScanRange)+1, true) {
		return
	}
	x, y, ok := w.fleeCell(i, hostile)
	if ok {
		self := &w.entities[i]
		self.Retreat.Pending, self.Retreat.X, self.Retreat.Y = true, x, y
		if self.Retreat.Progress == 0 && w.retreatExecutorActive(i) {
			w.dispatchRetreatPending(i)
		}
	}
}
