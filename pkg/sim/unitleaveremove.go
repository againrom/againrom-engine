package sim

import "slices"

// remove compacts once, after the caller's walk. A plain removal runs only
// the common record policy. Refused roots leave their actor in place.
func (w *World) remove(gone []EntityID, cause ...*unitLeave) bool {
	if len(gone) == 0 {
		return true
	}
	var x *unitLeave
	if len(cause) == 0 {
		x = &unitLeave{way: recordRemoved}
	} else {
		x = cause[0]
	}
	x.requested, x.gone = gone, gone
	plan := leavePlans[x.way]
	plan.run(w, x, beforeRemoval)
	plan.run(w, x, collectHoldings)
	plan.run(w, x, retireRoots)
	for _, id := range x.gone {
		x.id = id
		x.i = indexOfEntity(w.entities, id)
		plan.run(w, x, detachActor)
		for i := range w.savedGroups.Orders {
			x.order = &w.savedGroups.Orders[i]
			plan.run(w, x, survivingOrder)
		}
	}
	plan.run(w, x, compactActors)
	plan.run(w, x, afterCompaction)
	if x.references {
		for i := range w.entities {
			if referencesActor(&w.entities[i]) {
				x.i = i
				plan.run(w, x, survivor)
			}
		}
	}
	plan.run(w, x, finishRemoval)
	return !x.refused
}

func holdLeavingItems(w *World, x *unitLeave) {
	x.held = make(map[EntityID]DeadBody, len(x.gone))
	for _, id := range x.gone {
		if i := indexOfEntity(w.entities, id); i >= 0 {
			x.held[id] = w.bodyHoldings(i)
		}
	}
}

func retireLeavingItems(w *World, x *unitLeave) {
	if w.savedObjects == nil {
		return
	}
	x.gone = slices.DeleteFunc(slices.Clone(x.gone), func(id EntityID) bool {
		if w.retireRemovedActorObjects(id) {
			return false
		}
		x.refused = true
		return true
	})
}

func releaseLeavingStep(w *World, x *unitLeave) {
	if x.i >= 0 {
		w.releaseFelledStep(x.i)
		w.releaseFootprint(x.i)
	}
}

func unlinkLeavingActor(w *World, x *unitLeave) { w.unlinkActorTraversal(x.id) }
func detachLeavingShots(w *World, x *unitLeave) { w.detachSavedProjectileTargets(x.id) }
func endLeavingMotion(w *World, x *unitLeave) {
	w.invalidateActorMotion(x.id, "native actor removal supersedes original movement")
	if x.way == classGone && w.savedMotion != nil {
		// Nothing of him stays for a SAVE to bind his walk to.
		w.savedMotion.Motions = slices.DeleteFunc(w.savedMotion.Motions, func(m SavedActorMotion) bool { return m.Entity == x.id })
	}
}
func detachLeavingSlots(w *World, x *unitLeave) {
	if x.way == classGone && x.i >= 0 {
		// A cell of the file that still names him would hold the cell for good.
		w.clearTerminalRegistry(map[EntityID]bool{x.id: true}, map[uint32]bool{w.entities[x.i].SourceBinding.Identity: true}, nil)
		return
	}
	w.detachTerminalRegistry(x.id, true)
}
func detachLeavingMember(w *World, x *unitLeave) { w.detachSavedMember(x.id) }
func retireLeavingCommand(w *World, x *unitLeave) {
	if !w.holdsOriginalBody(x.id) {
		w.dropSavedCommand(x.id)
	}
}

func retireLeavingOrders(w *World, x *unitLeave) {
	w.savedGroups.Orders = slices.DeleteFunc(w.savedGroups.Orders, func(o SavedActorOrder) bool { return o.Entity == x.id })
}

func forgetOrderTargets(w *World, x *unitLeave) {
	o := x.order
	if o.Strike.Attacker == x.id {
		o.Strike.Attacker = 0
	}
	if o.FallenSlot != 0 && o.FallenTarget == x.id {
		o.FallenSlot, o.FallenTarget = 0, 0
	}
}

func forgetOrderEscorts(w *World, x *unitLeave) {
	if o := x.order; o.EscortBound && o.EscortTarget == x.id {
		o.EscortTarget, o.EscortBound = 0, false
	}
}

func compactLeavingActors(w *World, x *unitLeave) {
	keep := make([]Entity, 0, len(w.entities))
	routes := make([][]cell, 0, len(w.routes))
	carried := make([][]ItemStack, 0, len(w.carried))
	equipment := make([][EquipSlots]ItemInstance, 0, len(w.equipment))
	for i := range w.entities {
		if containsID(x.gone, w.entities[i].ID) {
			x.i, x.id = i, w.entities[i].ID
			x.apply(w, archiveActor)
			continue
		}
		x.references = x.references || referencesActor(&w.entities[i])
		keep = append(keep, w.entities[i])
		routes = append(routes, w.routes[i])
		carried = append(carried, w.carried[i])
		equipment = append(equipment, w.equipment[i])
	}
	w.entities, w.routes, w.carried, w.equipment = keep, routes, carried, equipment
}

func retireLeavingIdentity(w *World, x *unitLeave) {
	w.entityIDFloor = max(w.entityIDFloor, uint64(x.id)+1)
	if x.way == classGone {
		// No record says that he fell: a script reads him as never there.
		w.originalDead = slices.DeleteFunc(slices.Clone(w.originalDead), func(d originalDeadRecord) bool { return d.ID == x.id })
		w.currentTerminalActors = slices.DeleteFunc(slices.Clone(w.currentTerminalActors), func(d CurrentTerminalActor) bool { return d.ID == x.id })
		return
	}
	w.retireOriginalDead(x.id)
}

func keepLeavingBody(w *World, x *unitLeave) {
	w.retainRemovedNativeBasis(w.entities[x.i])
	w.keepDeadBody(x.i, x.held[x.id])
}

func retireLeavingPositions(w *World, x *unitLeave) { w.SetPositions(x.id, nil) }

func retireLeavingDiaries(w *World, x *unitLeave) {
	gone := func(d SavedDiary) bool { return d.Owner.IsActor() && containsID(x.gone, d.Owner.Actor) }
	if slices.ContainsFunc(w.savedDiaries, gone) {
		w.savedDiaries = slices.DeleteFunc(cloneSavedDiaries(w.savedDiaries), gone)
	}
}

func retireLeavingSettings(w *World, x *unitLeave) {
	if len(w.liveSettings) == 0 {
		return
	}
	fields := w.rules.LiveFields()
	gone := func(r LiveSetting) bool {
		return r.Field >= 0 && int(r.Field) < len(fields) && fields[r.Field].Hero && containsID(x.gone, r.Actor)
	}
	if slices.ContainsFunc(w.liveSettings, gone) {
		w.liveSettings = slices.DeleteFunc(slices.Clone(w.liveSettings), gone)
	}
}

func retireLeavingDolls(w *World, x *unitLeave) {
	gone := func(d MissionDoll) bool { return containsID(x.gone, d.Unit) }
	if slices.ContainsFunc(w.missionDolls, gone) {
		w.missionDolls = slices.DeleteFunc(slices.Clone(w.missionDolls), gone)
		if len(w.missionDolls) == 0 {
			w.missionDolls = nil
		}
	}
}

func retireLeavingMovers(w *World, x *unitLeave) { w.dropMovers() }

func retireLeavingUses(w *World, x *unitLeave) {
	gone := func(u StructureUse) bool { return containsID(x.gone, u.Entity) }
	if slices.ContainsFunc(w.structureUses, gone) {
		w.structureUses = slices.DeleteFunc(slices.Clone(w.structureUses), gone)
	}
}

func retireLeavingBooks(w *World, x *unitLeave) {
	gone := func(c bookCast) bool { return containsID(x.gone, c.Caster) }
	if slices.ContainsFunc(w.bookCasts, gone) {
		w.bookCasts = slices.DeleteFunc(slices.Clone(w.bookCasts), gone)
	}
}

func retireLeavingScrolls(w *World, x *unitLeave) {
	if x.way == playerLeaves && w.turnStepScope {
		return
	}
	cloned := false
	for i := len(w.scrollCasts) - 1; i >= 0; i-- {
		id := w.scrollCasts[i].Caster
		if x.way == absentWalk {
			if indexOfEntity(w.entities, id) >= 0 {
				continue
			}
		} else {
			if !containsID(x.gone, id) {
				continue
			}
			if !cloned {
				w.scrollCasts = slices.Clone(w.scrollCasts)
				cloned = true
			}
		}
		w.destroyScroll(i)
	}
}

func retireLeavingHands(w *World, x *unitLeave) {
	// passHands settles items first, including those a returning hero still owns.
	// A unit a script removed leaves after that pass.
	if w.turnStepScope && x.way != classGone {
		return
	}
	gone := func(s handSet) bool { return containsID(x.gone, s.actor) }
	if slices.ContainsFunc(w.handSets, gone) {
		w.handSets = slices.DeleteFunc(slices.Clone(w.handSets), gone)
		w.dropStrayMarks()
	}
}

func referencesActor(e *Entity) bool {
	return e.HasPendingAttackTarget || e.HasAttackTarget || e.HasKillCredit || e.Pursuit.Held
}

func forgetLeavingVictim(w *World, x *unitLeave) {
	e := &w.entities[x.i]
	if e.HasPendingAttackTarget && e.PendingAttackTargetKind == AttackTargetUnit && indexOfEntity(w.entities, e.PendingAttackTarget) < 0 {
		e.clearPendingAttack()
	}
	if e.HasAttackTarget && e.AttackTargetKind == AttackTargetUnit && indexOfEntity(w.entities, e.AttackTarget) < 0 {
		if e.clearingPath() {
			w.endClearPath(x.i)
			return
		}
		e.clearActiveAttack()
	}
}

func forgetLeavingCredit(w *World, x *unitLeave) {
	e := &w.entities[x.i]
	if e.HasKillCredit && indexOfEntity(w.entities, e.KillCreditSource) < 0 {
		e.clearKillCredit()
	}
}

// The raw mover retains an unmatched source key (SAV-1465).
func forgetLeavingSearch(w *World, x *unitLeave) {
	e := &w.entities[x.i]
	if e.Pursuit.Held && containsID(x.gone, e.Pursuit.Victim) {
		e.Pursuit = PursuitSearch{}
	}
}
