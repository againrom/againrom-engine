package sim

import (
	"maps"
	"slices"
)

func removePresence(w *World, x *unitLeave) {
	w.releaseFelledStep(x.i)
	w.releaseFootprint(x.i)
	w.leavePresenceCells(x.i)
	w.entities[x.i].OffMap = true
}

func endPresenceMotion(w *World, x *unitLeave) {
	w.invalidateActorMotion(x.id, "native removal supersedes original cell membership")
}

func rememberFallStep(w *World, x *unitLeave) {
	x.step = w.stepAtFall(x.i)
}

func stopFallMovement(w *World, x *unitLeave) {
	w.entities[x.i].Retreat = RetreatContinuation{}
	w.cancelStructureUse(x.id)
	w.invalidateActorMotion(x.id, "native death supersedes original movement")
	w.entities[x.i].clearTurn()
	w.clearOrder(x.i)
	w.entities[x.i].clearTransit()
	w.entities[x.i].clearGroupSpeed()
}

func endFallOrders(w *World, x *unitLeave)  { w.entities[x.i].clearAttack() }
func endFallCasting(w *World, x *unitLeave) { w.clearActorCast(x.i) }

func endFallPatrol(w *World, x *unitLeave) {
	w.entities[x.i].clearPatrol()
	w.clearEscort(x.i)
}

func keepFallStep(w *World, x *unitLeave) {
	w.holdFelledStep(x.i, x.step)
}

func releaseBodyCells(w *World, x *unitLeave) {
	if x.teardown.Release && x.fresh {
		w.releaseAtTeardown(x.i)
	}
}
func leaveBodyGroup(w *World, x *unitLeave) {
	if x.teardown.Detach {
		w.detachSavedMember(x.id)
	}
}
func rankBody(w *World, x *unitLeave) {
	if x.teardown.Rank && (!x.teardown.RankNew || w.entities[x.i].deadRank == 0) {
		w.joinDeadList(x.i)
	}
}

func expireLeavingBody(w *World, x *unitLeave) { w.expireBodyAttachments(x.id) }
func expireLeavingBodies(w *World, x *unitLeave) {
	for _, id := range x.requested {
		w.expireBodyAttachments(id)
	}
}

func leaveContracts(w *World, x *unitLeave) {
	if x.way == playerLeaves && (w.game.innContractEnd != x.way || len(w.inn.InnQuests) == 0) {
		return
	}
	w.inn.InnQuests = slices.DeleteFunc(slices.Clone(w.inn.InnQuests), func(q InnQuest) bool {
		return q.Owner == x.player && (x.way == seatReplaced || q.State != innOffered)
	})
}

// castsWhereLeft reports a World whose casts go on where the unit of a player
// who left stood: the first game's network session.
func (w *World) castsWhereLeft() bool { return w.networkSession && !w.game.blow.sparesOffMap }

// aimAtLastCell turns each cast at a unit about to go with his player into one
// cast at his cell (AI-1896). A spell for a unit then strikes nothing. A
// computer's cast that has not begun ends (DIV-3682).
func aimAtLastCell(w *World, x *unitLeave) {
	if !w.castsWhereLeft() {
		return
	}
	cx, cy := w.unitAimCell(&w.entities[x.i])
	for k := range w.bookCasts {
		c := &w.bookCasts[k]
		ci, f := indexOfEntity(w.entities, c.Caster), c.flight()
		if ci < 0 || w.entities[ci].Owner == x.player {
			continue
		}
		if c.Phase == bookCharging && !f.AtCell && f.Target == x.id {
			f = OrderCast(0, cx, cy, f.Spell, true)
			if c.HoldsFlight && (c.AtCell || c.Target != x.id) {
				c.Flight = f // the order is at another aim
				continue
			}
			c.Target, c.X, c.Y, c.Spell, c.AtCell = 0, cx, cy, f.Spell, true
			c.Retained, c.Repeats = false, false
			c.installFlight()
			continue
		}
		waits := c.Phase == bookApproach || c.Phase == bookRefused || c.Phase == bookPending
		if !waits || c.AtCell || c.Target != x.id || c.Repeats || !w.walkingCast(ci, *c) {
			continue
		}
		c.Target, c.X, c.Y, c.AtCell = 0, cx, cy, true
		if c.Phase == bookApproach && w.entities[ci].HasTarget {
			w.clearOrder(ci)
			w.walkCastApproach(ci, *c)
		}
	}
	for k := range w.scrollCasts {
		c := &w.scrollCasts[k]
		ci := indexOfEntity(w.entities, c.Caster)
		if !c.AtCell && c.Target == x.id && !c.FanPrepared && ci >= 0 && w.walksToCast(w.entities[ci]) {
			c.Target, c.X, c.Y, c.AtCell = 0, cx, cy, true
		}
	}
	for i := range w.entities {
		e := &w.entities[i]
		if p := e.PendingOrder; p.Kind == PendingActorCast && p.Target == x.id && !w.computerControlledUnit(*e) {
			e.PendingOrder.Kind, e.PendingOrder.Target, e.PendingOrder.X, e.PendingOrder.Y = PendingCellCast, 0, cx, cy
		}
	}
}

func leavePlayerActor(w *World, x *unitLeave) {
	w.takeOffMap(x.i)
	e := &w.entities[x.i]
	x.humanoids = append(x.humanoids, e.Humanoid)
	e.Undying = false
	e.setCurrentHealth(leftUnitHealth)
	e.Decay = DecayStage(consumedCorpseStage)
	fall := unitLeave{way: fallNow, i: x.i, id: x.id}
	fall.apply(w, leaveActor)
	w.clearInvalidTargetReferences(x.id)
}

func leaveInnGuests(w *World, x *unitLeave) {
	w.inn.InnGuests = slices.DeleteFunc(slices.Clone(w.inn.InnGuests), func(v BuildingVisit) bool { return containsID(x.gone, v.Entity) })
}
func leaveShopGuests(w *World, x *unitLeave) { w.leaveShops(x.gone...) }

func poolLeavingPlayers(w *World, x *unitLeave) {
	for i, id := range x.requested {
		if indexOfEntity(w.entities, id) >= 0 {
			continue
		}
		w.expireBodyAttachments(id)
		if w.spellRow().armRows {
			w.clearPoolBody(id)
			w.joinReuseList(id, x.humanoids[i])
		} else {
			w.takePooledDead(id)
		}
	}
}

// forgetLeavingPersons drops the rows of the persons who are gone: a LOAD has
// none for them, and the reuse list gives an id to others.
func forgetLeavingPersons(w *World, x *unitLeave) {
	gone := func(id EntityID) bool {
		_, held := w.diary.persons[id]
		return held && indexOfEntity(w.entities, id) < 0
	}
	if !slices.ContainsFunc(x.requested, gone) {
		return
	}
	w.diary.persons = maps.Clone(w.diary.persons)
	for _, id := range x.requested {
		if gone(id) {
			delete(w.diary.persons, id)
		}
	}
}

func rememberHero(w *World, x *unitLeave) {
	x.positions, x.settings, x.dolls = PlainPositions(w.positions[x.requested[0]]), w.liveSettings, w.missionDolls
}

func restoreLeavingHero(w *World, x *unitLeave) {
	w.liveSettings, w.missionDolls = x.settings, x.dolls
	x.refused = !w.SetPositions(x.requested[0], x.positions)
}

func unpoolReturningActor(w *World, x *unitLeave) {
	if !x.refused {
		w.takePooledDead(x.id)
	}
}

func discardPlacementBodies(w *World, x *unitLeave) {
	if x.refused && x.way == loadUnbound {
		return
	}
	for _, id := range x.requested {
		w.dropDeadBody(id)
	}
}

func consumeRaisedBody(w *World, x *unitLeave) {
	ti := x.i
	corpse := w.corpseAt(ti)
	if ti >= len(w.entities) {
		w.originalDead[ti-len(w.entities)].finishHeldBody()
	} else {
		w.entities[ti].setCurrentHealth(controlSpiritCorpseHP)
		w.entities[ti].Decay = DecayStage(consumedCorpseStage)
		if w.sessionHeroHeld(&corpse, true) && w.mainBody(corpse) {
			w.entities[ti].Decay, w.entities[ti].CorpseDecayed = decayLast, true
		} else if !w.remove([]EntityID{corpse.ID}, x) {
			w.entities[ti] = corpse
			x.refused = true
		}
	}
}

func chooseRaisedIdentity(w *World, x *unitLeave) {
	*x.creation = w.poolCreation(*x.creation)
}

func replaceTerminalRows(w *World, x *unitLeave) {
	if len(x.constructors) == 0 || x.refused {
		return
	}
	ids := make(map[EntityID]bool, len(x.constructors))
	for _, row := range x.constructors {
		ids[row.ID] = true
	}
	w.currentTerminalActors = slices.DeleteFunc(w.currentTerminalActors, func(row CurrentTerminalActor) bool { return ids[row.ID] })
}
