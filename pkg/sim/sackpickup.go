package sim

import "fmt"

// A sack pickup is one actor taking one ground sack. This file is its one
// builder: the order's admission, the arrival test, the take, the quest
// documents moved to the starting hero and the completion. Drivers call
// OrderSackPickup, PickUpSackUnderfoot and CheatPickupAll; Step runs the
// order's own arm, stepSackPickup. TakeSack, MoveCarried, CompleteSackPickup
// and cancelSackPickup are reached in production only from here.

// SackDocuments is where a campaign's pickup sends the quest documents a sack holds: Code
// is the quest document's item code and Holder the starting hero. With Held
// false there is no starting hero, and a sack holding a document is refused.
type SackDocuments struct {
	Code   uint16
	Holder EntityID
	Held   bool
}

// SackPickup is what one pickup did, for the lines the player reads: the
// taker, the sack, each holder's pack before and after the take (the taker,
// then the documents' holder when he is another actor), and the local
// player's purse before and after, the pairs a script grant reports too.
// Order is the command a driver queues for SackPickupOrder, and for any
// outcome when Next is set: the collect order's next search.
type SackPickup struct {
	Taker   EntityID
	Sack    Sack
	Holders []ItemGrant
	Purse   PurseCredit
	Order   Command
	Next    bool
}

// pickupCollects is the Spell operand of CollectPickUp; pickupStoresIndex is
// MapPickUp's. pickupCollectsOn is a collect order's next search, which acts at
// once: the pass that searched has read the order (R2-ENGINE-3745).
const (
	pickupCollects    uint16 = 1
	pickupStoresIndex uint16 = 2
	pickupCollectsOn  uint16 = 3
)

// SackPickupOutcome is how one pickup call ended.
type SackPickupOutcome uint8

const (
	// SackPickupNone: no living taker on the map, or no sack to take.
	SackPickupNone SackPickupOutcome = iota
	// SackPickupWaiting: the taker has not arrived on the cell.
	SackPickupWaiting
	// SackPickupOrder: the taker is mid-strike; the driver queues Order, the
	// pickup order for the taker's own cell, instead of a take.
	SackPickupOrder
	// SackPickupRefused: the take was refused.
	SackPickupRefused
	// SackPickupTaken: the sack was taken; the completion runs on the next Step.
	SackPickupTaken
	// SackPickupAbsent: the order reached the World after the sack was gone and
	// was dropped; Order is that order (ITEM-250).
	SackPickupAbsent
)

// OrderSackPickup admits a pickup order: a sack stands at the cell and the
// taker is a living actor on the map (ITEM-PICK-016). It answers the order,
// which the driver queues beside any physical progress (AI-356) and the World
// stores for the group pass (storeOrder).
func (w *World) OrderSackPickup(taker EntityID, at CellPoint) (order Command, ok bool) {
	if !w.sackAt(at.X, at.Y) {
		return order, false
	}
	if i := indexOfEntity(w.entities, taker); i < 0 || !w.entities[i].Alive() || w.entities[i].OffMap {
		return order, false
	}
	return PickUp(taker, at), true
}

// OrderMapPickup is the map click's pickup order through the same admission.
// packIndex is the first pack cell the taker's strip shows (ITEM-246); the
// order stores it as the taker's pack insert index before the walk and leaves
// it there, so the take and later adds go before that element (ITEM-248,
// R2-ENGINE-2977).
func (w *World) OrderMapPickup(taker EntityID, at CellPoint, packIndex uint32) (order Command, ok bool) {
	if _, ok = w.OrderSackPickup(taker, at); ok {
		order = MapPickUp(taker, at, packIndex)
	}
	return order, ok
}

// OrderSackCollect plans one hero's collect key through the pickup admission:
// the collect pickup of the found sack; refused when the search finds none.
// afterCollect has it called again after each take. The centre takes
// the sack test alone; a ring cell also needs its footprint square clear of
// the taker's move-kind plane-two bits (R2-ENGINE-3011).
func (w *World) OrderSackCollect(taker EntityID) (order Command, ok bool) {
	if w.rules.PartyLoot() {
		if orders := w.CollectOrders([]EntityID{taker}, nil, false); len(orders) != 0 && orders[0].Kind == KindPickUp {
			return orders[0], true
		}
		return order, false
	}
	e, ok := w.collectTaker(taker)
	if !ok {
		return order, false
	}
	accept := func(at CellPoint) bool {
		_, ok := w.OrderSackPickup(taker, at)
		return ok && !w.restingRune(e.Owner, at)
	}
	if at := (CellPoint{X: e.X, Y: e.Y}); accept(at) {
		return CollectPickUp(taker, at), true
	}
	probe := func(x, y int64) bool {
		if x < 0 || y < 0 || x >= int64(w.bounds.Width) || y >= int64(w.bounds.Height) {
			return false
		}
		if !w.terrainOpenFootprint(e, int32(x), int32(y), secondMoveKindMasks[e.Domain]) {
			return false
		}
		at := CellPoint{X: int32(x), Y: int32(y)}
		accepted := accept(at)
		if accepted {
			order = CollectPickUp(taker, at)
		}
		return accepted
	}
	if walkCellRings(cellOf(&e), int64(e.SightWord(e.Humanoid)>>8), cellRingWalk{firstStep: true}, probe) {
		return order, true
	}
	return order, false
}

// collectHeroType is the collect member test's type outside the persist band.
const collectHeroType = PersistLow - 1

// SackCollector reports whether taker passes the collect key's member test.
func (w *World) SackCollector(taker EntityID) bool {
	_, ok := w.collectTaker(taker)
	return ok
}

// collectTaker is the collect key's member test: a living hero of a human
// player on the map. The hero types of
// its member bit start one below the persist band (R2-ENGINE-805).
func (w *World) collectTaker(taker EntityID) (Entity, bool) {
	i := indexOfEntity(w.entities, taker)
	if i < 0 {
		return Entity{}, false
	}
	e := w.entities[i]
	return e, e.Alive() && !e.OffMap && w.HumanOwner(e.Owner) && (e.TypeID == collectHeroType || InPersistBand(e.TypeID))
}

// PickUpSackUnderfoot is the pickup key and the headless take: the taker takes
// the sack on its own cell once it has arrived there. A taker mid-strike or
// held in stone gets the pickup order for its cell instead, so the take waits.
func (w *World) PickUpSackUnderfoot(taker EntityID) (SackPickup, SackPickupOutcome) {
	i := indexOfEntity(w.entities, taker)
	if i < 0 {
		return SackPickup{}, SackPickupNone
	}
	e := &w.entities[i]
	if w.stoneHeld(i) || e.HasAttackTarget && e.AttackPhase != AttackReady && !(e.PendingOrder.Kind == PendingPickup && e.PendingOrder.RowAdmitted) {
		order, ok := w.OrderSackPickup(taker, CellPoint{X: e.X, Y: e.Y})
		if !ok {
			return SackPickup{}, SackPickupNone
		}
		return SackPickup{Taker: taker, Order: order}, SackPickupOrder
	}
	if !e.Alive() || e.OffMap {
		return SackPickup{}, SackPickupNone
	}
	if !w.sackPickupArrived(i) {
		return SackPickup{}, SackPickupWaiting
	}
	sack, ok := w.groundSackAt(e.X, e.Y)
	if !ok {
		return SackPickup{}, SackPickupNone
	}
	return w.pickUpSack(taker, sack, w.sackDocuments)
}

// SackPickupSettled is one pickup order a Step ended, and how.
type SackPickupSettled struct {
	SackPickup
	Outcome SackPickupOutcome
}

// SetSackDocuments names where the pickup order's take inside Step sends the
// quest documents. The mission build sets it from the party; a load keeps it
// (UnmarshalBinary decodes into a copy of the World).
func (w *World) SetSackDocuments(docs SackDocuments) { w.sackDocuments = docs }

// stepSackPickup is the pickup order's own arm for unit i. The Step that left
// the taker at rest on the cell was his arrival; this one takes and the next
// completes (AI-STATE-011 arm 2, ITEM-PICK-016). A dead or off-map taker's
// order is cancelled. With no sack he stands until the group pass admits
// action 2, which keeps the order for one step; only then does he look for a
// victim (AI-645, AI-1092, R2-ENGINE-7566). It reports a step spent on the
// pickup.
func (w *World) stepSackPickup(i int, scratch *routeScratch, obs *castObs) (completed bool) {
	e := w.entities[i]
	if e.PendingOrder.Kind != PendingPickup && e.PendingOrder.Kind != PendingCollect {
		return completed
	}
	if !e.Alive() || e.OffMap {
		w.cancelSackPickup(e.ID)
		return completed
	}
	if w.stoneHeld(i) || e.PendingOrder.Stored {
		return completed
	}
	if e.PendingOrder.Kind == PendingCollect {
		if tickClocks[w.game.tickClock].scriptPassStep(w) {
			w.cancelSackPickup(e.ID)
			obs.recordSackPickup(SackPickupSettled{w.collectNext(SackPickup{Taker: e.ID}), SackPickupNone})
		}
		return completed
	}
	if !w.sackPickupArrived(i) {
		return completed
	}
	p := e.PendingOrder
	there := e.X == p.X && e.Y == p.Y
	var sack Sack
	var ok bool
	if there {
		sack, ok = w.groundSackAt(p.X, p.Y)
	} else {
		present := w.sackAt(p.X, p.Y)
		wait := e.HasTarget || present
		if p.Collect && w.rules.PartyLoot() {
			scratch.settle(w, i)
			wait = present && e.HasTarget && !w.destinationBlocked(scratch, i, cell{p.X, p.Y})
		}
		if wait {
			return completed
		}
	}
	if !ok && there && e.ActorState != actorStatePickupComplete {
		actor := &w.entities[i]
		if !tickClocks[w.game.tickClock].scriptPassStep(w) {
			return true
		}
		w.clearOrder(i)
		actor.clearActiveAttack()
		actor.clearGroupSpeed()
		actor.PendingOrder.RowAdmitted = true
		actor.ActorState = actorStatePickupComplete
		o := w.ensureSavedOrder(i)
		w.syncSavedOrderState(i)
		o.Raw[8], o.Raw[9] = 7, 0
		return true
	}
	if !ok || e.ActorState == actorStatePickupComplete {
		if w.CompleteSackPickup(e.ID) {
			completed = true
			if there {
				w.stepPickupCompletion(i)
				w.stopTargetOrder(i)
			}
		}
		obs.recordSackPickup(SackPickupSettled{w.afterCollect(i, e.PendingOrder, SackPickup{Taker: e.ID}), SackPickupNone})
		return completed
	}
	taken, outcome := w.pickUpSack(e.ID, sack, w.sackDocuments)
	w.cancelSackPickup(e.ID)
	if outcome == SackPickupTaken {
		completed = true
		taken = w.afterCollect(i, e.PendingOrder, taken)
	} else {
		w.latchPost(i) // Every end of a pickup posts the unit where it stands (AI-645).
		w.syncSavedPost(i)
	}
	obs.recordSackPickup(SackPickupSettled{taken, outcome})
	return completed
}

// collectRule selects when a collect order searches again after a take.
type collectRule uint8

const (
	collectAtOnce collectRule = iota
	collectAtPass
)

// collectRuleBody holds how a collectRule goes on after the pickup done of
// taker i and answers taken.
type collectRuleBody struct {
	next func(w *World, i int, done PendingOrder, taken SackPickup) SackPickup
}

// collectBodies: the first game searches at once (DIV-6571); the second lets
// the order stand until the group pass (R2-ENGINE-3745).
var collectBodies = [...]collectRuleBody{
	collectAtOnce: {next: func(w *World, _ int, _ PendingOrder, taken SackPickup) SackPickup { return w.collectNext(taken) }},
	collectAtPass: {next: (*World).collectAgain},
}

// afterCollect ends the pickup done of taker i and answers taken.
func (w *World) afterCollect(i int, done PendingOrder, taken SackPickup) SackPickup {
	if !done.Collect {
		return taken
	}
	return collectBodies[w.game.orders.collect].next(w, i, done, taken)
}

// collectAgain leaves taker i the collect order of done for the group pass.
func (w *World) collectAgain(i int, done PendingOrder, taken SackPickup) SackPickup {
	e := &w.entities[i]
	if !e.Alive() || e.OffMap {
		return taken
	}
	if e.PendingOrder.Kind == PendingPickupComplete {
		e.clearActiveAttack()
		e.Retreat = RetreatContinuation{}
	}
	e.PendingOrder = PendingOrder{Kind: PendingCollect, X: done.X, Y: done.Y}
	return taken
}

// collectNext answers a collect order's next search from the taker's cell;
// CollectOrder states what a failed search does.
func (w *World) collectNext(taken SackPickup) SackPickup {
	if w.rules.PartyLoot() {
		// All collectors due this step must see the same settled positions and sacks.
		taken.Next = true
		return taken
	}
	taken.Order, taken.Next = w.CollectOrder(taken.Taker)
	if taken.Order.Kind == KindPickUp {
		taken.Order.Spell = pickupCollectsOn
	}
	return taken
}

// CollectOrder is a collect search's order: the found sack's pickup, else
// Stand Ground (R2-ENGINE-4397, R2-ENGINE-4952); false for no collector.
func (w *World) CollectOrder(taker EntityID) (Command, bool) {
	if order, ok := w.OrderSackCollect(taker); ok {
		return order, true
	}
	return GroupStance(taker, OrderStandGround, 0), w.SackCollector(taker)
}

// CheatPickupAll is #pickup all: every ground sack, first to last, is the
// hero's pickup (MENU-108, R2-ENGINE-301), and told hears each take. Without a
// starting hero the hero holds the documents. A refused take stops it.
func (w *World) CheatPickupAll(hero EntityID, told func(SackPickup)) error {
	docs := w.sackDocuments
	if !docs.Held {
		docs.Holder, docs.Held = hero, true
	}
	return w.cheatPickupEach(hero, func(sack Sack) error {
		taken, outcome := w.pickUpSack(hero, sack, docs)
		if outcome != SackPickupTaken {
			return fmt.Errorf("sim: cheat pickup refused the sack at (%d,%d)", sack.X, sack.Y)
		}
		if told != nil {
			told(taken)
		}
		return nil
	})
}

// SackPickupArrived is the arrival test: the actor has finished its crossing,
// its cycle and its order progress and stands at its cell's centre. Only the
// pickup calls it in production.
func (w *World) SackPickupArrived(id EntityID) bool {
	i := indexOfEntity(w.entities, id)
	return i >= 0 && w.sackPickupArrived(i)
}

func (w *World) sackPickupArrived(i int) bool {
	e := &w.entities[i]
	if e.Transit != 0 || e.AttackPhase != AttackReady && !(e.PendingOrder.Kind == PendingPickup && e.PendingOrder.RowAdmitted) || w.ActorOrderProgress(e.ID) != 0 {
		return false
	}
	x, y, present := w.ActorFinePosition(e.ID)
	return !present || x == 128 && y == 128
}

// groundSackAt is the first ground sack at (x, y) as Sacks answers it.
func (w *World) groundSackAt(x, y int32) (Sack, bool) {
	if i := w.savedGroundIndex(x, y); i >= 0 {
		return publicSack(w.sacks[i]), true
	}
	return Sack{}, false
}

// pickUpSack is the take of one sack: the transfer, the items that act on the
// taker instead (sackActs), the quest documents moved to their holder, and
// the completion on the next Step. A sack with documents
// and no holder able to carry them is refused before anything moves.
func (w *World) pickUpSack(taker EntityID, sack Sack, docs SackDocuments) (SackPickup, SackPickupOutcome) {
	owner := uint32(0)
	if i := indexOfEntity(w.entities, taker); i >= 0 {
		owner = w.entities[i].Owner
	}
	// On a network map the sack goes whole into the taker's pack (SAV-1390).
	if w.visits {
		docs.Holder, docs.Held = taker, true
	}
	taken := SackPickup{Taker: taker, Sack: sack, Purse: PurseCredit{Player: owner, Before: w.Balance(owner)}}
	holders := []EntityID{taker}
	if docs.Held && docs.Holder != taker {
		holders = append(holders, docs.Holder)
	}
	for _, holder := range holders {
		before, _ := w.CarriedStacks(holder)
		taken.Holders = append(taken.Holders, ItemGrant{Holder: holder, Before: before})
	}
	var documents uint32
	for _, code := range sack.Items {
		if code == docs.Code {
			documents++
		}
	}
	refused := SackPickup{Taker: taker, Sack: sack}
	if documents > 0 && !docs.Held {
		return refused, SackPickupRefused
	}
	live := w
	if documents > 0 && taker != docs.Holder {
		i := indexOfEntity(w.entities, docs.Holder)
		if i < 0 || !w.hasActorContainer(i) {
			return refused, SackPickupRefused
		}
		// MoveCarried can still refuse after TakeSack has credited the gold.
		next := w.sourceMutationCopy(i)
		w = &next
	}
	if err := w.TakeSack(taker, sack.X, sack.Y); err != nil {
		return refused, SackPickupRefused
	}
	items, _ := sackItems(sack)
	w.applySackActs(taker, w.sackActs(items))
	if w != live {
		if err := w.MoveCarried(taker, docs.Holder, docs.Code, documents); err != nil {
			return refused, SackPickupRefused
		}
		*live = *w
		w = live
	}
	w.CompleteSackPickup(taker)
	for k := range taken.Holders {
		taken.Holders[k].After, _ = w.CarriedStacks(taken.Holders[k].Holder)
	}
	taken.Purse.After = w.Balance(owner)
	return taken, SackPickupTaken
}
