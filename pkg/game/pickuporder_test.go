package game

import (
	"againrom/pkg/ui"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// standingPickupOrder is the pickup order the window holds for one actor.
type standingPickupOrder struct {
	id   sim.EntityID
	x, y int32
	set  bool
}

// standingPickup reads the pickup order the window holds: the last pickup
// queued, else the World's pending pickup of the first actor holding one, the
// order Step's pickup arm reads; either only while no later order for that
// actor is queued.
func standingPickup(mw *mapWorld) standingPickupOrder {
	overwritten := func(id sim.EntityID, queue []sim.Command) bool {
		for _, c := range queue {
			if c.Entity != id {
				continue
			}
			switch c.Kind {
			case sim.KindMoveTo, sim.KindPickUp, sim.KindGroupMoveTo, sim.KindGroupSwarmTo,
				sim.KindGroupStance, sim.KindGroupPatrolTo, sim.KindGroupDefend,
				sim.KindGroupRetreat, sim.KindAttack, sim.KindAttackStructure,
				sim.KindCast, sim.KindCastAt, sim.KindUseScroll, sim.KindUseScrollAt, sim.KindUseStructure:
				return true
			}
		}
		return false
	}
	for i := len(mw.pending) - 1; i >= 0; i-- {
		if c := mw.pending[i]; c.Kind == sim.KindPickUp {
			if overwritten(c.Entity, mw.pending[i+1:]) {
				return standingPickupOrder{}
			}
			return standingPickupOrder{id: c.Entity, x: c.X, y: c.Y, set: true}
		}
	}
	for _, e := range mw.world.EntityView() {
		if p := e.PendingOrder; p.Kind == sim.PendingPickup {
			if overwritten(e.ID, mw.pending) {
				return standingPickupOrder{}
			}
			return standingPickupOrder{id: e.ID, x: p.X, y: p.Y, set: true}
		}
	}
	return standingPickupOrder{}
}

// The two cells the cases below use.
const (
	poHeroID           = 7
	poHeroX, poHeroY   = 9, 9
	poSackX, poSackY   = 14, 9
	poEmptyX, poEmptyY = 20, 20
)

// poWorld is one hero at (poHeroX, poHeroY) and one sack at (poSackX, poSackY),
// with the sack carrying one code so the transfer is observable at the
// container.
func poWorld(t *testing.T) (*sim.World, *mapWorld) {
	t.Helper()
	w, err := sim.NewLootWorld(1, sim.Bounds{Width: worldFixtureW, Height: worldFixtureH}, sim.ModeCanonical, sim.Terrain{},
		[]sim.Entity{{ID: poHeroID, X: poHeroX, Y: poHeroY}}, nil, sim.Relations{},
		[]sim.Sack{{X: poSackX, Y: poSackY, Items: []uint16{eqSwordCode}}})
	if err != nil {
		t.Fatalf("NewLootWorld: %v", err)
	}
	return w, grabWorld(t, w, poHeroID, missionSource{})
}

// poRun ticks until the hero stands on the sack's cell or the bound is spent,
// then ticks once more, the step a pickup order takes on, and returns the tick
// it arrived on. The bound is generous and is not the subject of any
// assertion: what is measured is the world after it.
func poRun(mw *mapWorld, w *sim.World) int {
	for i := 1; i <= 400; i++ {
		mw.tick()
		if e, ok := mw.entity(poHeroID); ok && e.X == poSackX && e.Y == poSackY {
			mw.tick()
			return i
		}
	}
	return -1
}

// TestThePickupOrderWalksTheOrderedUnitToTheSackAndTakesItOnArrival is
// `ITEM-PICK-016`'s own arm, end to end.
//
// That claim reads order-space opcode `0x21` whole: it looks a sack up at an
// ARBITRARY cell, refuses when none stands there, then writes `actor+0x50 = 2`
// and `ord+0x0a = (row<<8)|col`. `AI-STATE-011` arm 2 compares `ord+0x0a`
// against the actor's own cell every tick -- not there walks, there sets
// `ord+0x08 = 7` -- and the take runs on the following tick. The owner's own
// account of the behaviour is quoted in that row.
//
// THE ASSERTIONS ARE ORDERED AS THE DEFECT WAS REPORTED: the unit must move,
// and then the sack must be taken. Round 3 failed both.
func TestThePickupOrderWalksTheOrderedUnitToTheSackAndTakesItOnArrival(t *testing.T) {
	w, mw := poWorld(t)

	mw.grab(poHeroID, poSackX, poSackY, ui.GrabAtCell)

	// NOTHING HAS MOVED YET. The order is a standing order, not an immediate
	// transfer: the sack is still on the ground and the container is empty
	// until the walk finishes.
	if got := len(w.Sacks()); got != 1 {
		t.Fatalf("after the order and before any tick, Sacks() = %d, want 1 still standing", got)
	}
	if codes, _ := w.Carried(poHeroID); len(codes) != 0 {
		t.Fatalf("after the order and before any tick, Carried = %v, want none", codes)
	}

	arrived := poRun(mw, w)
	if arrived < 0 {
		e, _ := mw.entity(poHeroID)
		t.Fatalf("the ordered unit never reached (%d,%d); it is at (%d,%d) -- the pick-up order issued no walk",
			poSackX, poSackY, e.X, e.Y)
	}

	if got := len(w.Sacks()); got != 0 {
		t.Errorf("Sacks() = %d after arrival, want 0 -- the sack must be taken on arrival", got)
	}
	codes, ok := w.Carried(poHeroID)
	if !ok || len(codes) != 1 || codes[0] != eqSwordCode {
		t.Errorf("Carried(%d) = %v,%v after arrival, want the sack's one code", poHeroID, codes, ok)
	}
	if standingPickup(mw).set {
		t.Error("the standing order is still armed after it completed")
	}
}

// TestThePickupOrderRefusesACellWithNoSackOnIt is the original's own refusal.
// `ITEM-PICK-016` reads the arm looking the named cell up in the world sack
// registry and refusing with the engine's "Sack not found at " string when it
// answers nothing. So no walk is started and nothing is armed: the unit is not
// sent across the map for a sack that is not there.
func TestThePickupOrderRefusesACellWithNoSackOnIt(t *testing.T) {
	w, mw := poWorld(t)

	mw.grab(poHeroID, poEmptyX, poEmptyY, ui.GrabAtCell)

	if standingPickup(mw).set {
		t.Error("a pick-up order naming a cell with no sack armed a standing order")
	}
	if got := len(mw.pending); got != 0 {
		t.Errorf("pending = %d command(s), want 0 -- a refused pick-up starts no walk", got)
	}
	e, _ := mw.entity(poHeroID)
	if e.X != poHeroX || e.Y != poHeroY {
		t.Errorf("the unit is at (%d,%d), want (%d,%d) -- it must not have been sent anywhere", e.X, e.Y, poHeroX, poHeroY)
	}
	_ = w
}

// TestALaterOrderCancelsAStandingPickup: `0x21` writes `actor+0x50 = 2` and
// every other order arm writes that same field (`AI-CMD-032`, `AI-STATE-011`),
// so a second order overwrites the pick-up rather than queuing behind it. Here
// the later order queued behind the pickup overwrites it in the World.
//
// THE UNIT IS WALKED TO THE SACK'S CELL ANYWAY, by a plain move order to the
// same cell, so the cancel is measured against a unit that DOES arrive. Without
// the cancel it would arrive and take the sack, which is the wrong behaviour
// this asserts against.
func TestALaterOrderCancelsAStandingPickup(t *testing.T) {
	w, mw := poWorld(t)

	mw.grab(poHeroID, poSackX, poSackY, ui.GrabAtCell)
	if !standingPickup(mw).set {
		t.Fatal("setup: the standing order did not arm")
	}
	mw.enqueue(poHeroID, poSackX, poSackY)
	if standingPickup(mw).set {
		t.Fatal("a later order left the standing pick-up armed")
	}

	if arrived := poRun(mw, w); arrived < 0 {
		t.Fatal("setup: the unit never reached the sack's cell under the plain move order")
	}
	if got := len(w.Sacks()); got != 1 {
		t.Errorf("Sacks() = %d, want the sack still standing -- a cancelled pick-up must not fire on arrival", got)
	}
	if codes, _ := w.Carried(poHeroID); len(codes) != 0 {
		t.Errorf("Carried(%d) = %v, want none", poHeroID, codes)
	}
}

// vanishedSackRun orders the hero to the sack and, after the order's first
// tick, lets a second body standing on the sack's cell take it (taken) or
// leave it there; it walks that body away and
// ticks until the hero's pickup order has ended and two further ticks have run.
// It returns the hero then and the tick of the take (actor state 2).
func vanishedSackRun(t *testing.T, taken bool) (*sim.World, *mapWorld, sim.Entity, int) {
	t.Helper()
	const other = poHeroID + 1
	w, err := sim.NewLootWorld(1, sim.Bounds{Width: worldFixtureW, Height: worldFixtureH}, sim.ModeCanonical, sim.Terrain{},
		[]sim.Entity{{ID: poHeroID, X: poHeroX, Y: poHeroY}, {ID: other, X: poSackX, Y: poSackY}},
		nil, sim.Relations{},
		[]sim.Sack{{X: poSackX, Y: poSackY, Items: []uint16{eqSwordCode}}})
	if err != nil {
		t.Fatalf("NewLootWorld: %v", err)
	}
	mw := grabWorld(t, w, poHeroID, missionSource{})
	mw.grab(poHeroID, poSackX, poSackY, ui.GrabAtCell)
	mw.tick()
	if e, _ := mw.entity(poHeroID); !standingPickup(mw).set || e.PendingOrder.Kind != sim.PendingPickup {
		t.Fatal("setup: the standing order did not arm")
	}
	if taken {
		if err := w.TakeSack(other, poSackX, poSackY); err != nil {
			t.Fatalf("setup: the competing take failed: %v", err)
		}
	}
	mw.enqueue(uint32(other), poSackX, poSackY+6)
	completed, after := -1, -1
	for i := 2; i <= 400 && (after < 0 || i <= after+2); i++ {
		mw.tick()
		e, _ := mw.entity(poHeroID)
		if completed < 0 && e.ActorState == 2 {
			if taken && (!w.ScriptPassJustRan() || e.PendingOrder.Kind != sim.PendingPickup || !e.PendingOrder.RowAdmitted) {
				t.Fatalf("tick %d: missing action 2 on the group pass: %+v", i, e.PendingOrder)
			}
			completed = i
		}
		if after < 0 && e.PendingOrder.Kind != sim.PendingPickup && !standingPickup(mw).set {
			after = i
		}
	}
	if after < 0 || taken && after != completed+1 {
		t.Fatalf("pickup ended on %d, action on %d, sack gone %v", after, completed, taken)
	}
	e, _ := mw.entity(poHeroID)
	return w, mw, e, completed
}

// TestAPickupWhoseSackWentCompletesWithoutATransfer: a sack another body takes
// before the ordered unit arrives is not tested on the walk. The unit reaches
// the cell and the pickup completes as a taken sack's does, without the
// transfer; the next AI pass acquires (AI-645).
func TestAPickupWhoseSackWentCompletesWithoutATransfer(t *testing.T) {
	_, _, control, controlDone := vanishedSackRun(t, false)
	w, mw, got, done := vanishedSackRun(t, true)

	if codes, _ := w.Carried(poHeroID); len(codes) != 0 {
		t.Errorf("Carried(%d) = %v, want none -- there was no sack to transfer", poHeroID, codes)
	}
	if codes, _ := w.Carried(poHeroID + 1); len(codes) != 1 {
		t.Errorf("Carried(%d) = %v, want the competing body's one code", poHeroID+1, codes)
	}
	if got.X != poSackX || got.Y != poSackY {
		t.Fatalf("the hero is at (%d,%d), want the sack's cell (%d,%d)", got.X, got.Y, poSackX, poSackY)
	}
	if done < controlDone || done >= controlDone+16 {
		t.Errorf("empty action on tick %d, want the first group pass from tick %d", done, controlDone)
	}
	if got.ActorState != 0xc || got.PostX != poSackX || got.PostY != poSackY || got.PendingOrder.Kind != sim.PendingNone || got.HasTarget {
		t.Errorf("end state: actor state %#x post (%d,%d) pending %d target %v, want acquire 0xc, post at the cell, no pending order, no walk",
			got.ActorState, got.PostX, got.PostY, got.PendingOrder.Kind, got.HasTarget)
	}
	if got.ActorState != control.ActorState || got.PostX != control.PostX || got.PostY != control.PostY ||
		got.PendingOrder != control.PendingOrder || got.HasTarget != control.HasTarget || got.CommandGroup != control.CommandGroup {
		t.Errorf("end state differs from a completed pickup's: got %+v, control %+v", got, control)
	}
	if standingPickup(mw).set {
		t.Error("the standing order is still armed after it completed")
	}
}

// TestThePickupOrderTakesForTheORDEREDUnitAndNotTheInventorySubject is
// the case the case a fixture whose subject and whose
// ordered unit are the same entity cannot see.
//
// `AI-CURSOR-242` gates the `pickup` cursor on exactly one SELECTED object, so
// the cursor names one unit; `AI-CLICK-050` gives the click under it opcode
// `0x21`, which `ITEM-PICK-016` reads as acting for the ORDERED actor. Through
// round 3 MapGrab took no entity at all and the far side answered the "which
// character" question once, for the inventory window's subject. Here the two
// are deliberately different entities.
func TestThePickupOrderTakesForTheORDEREDUnitAndNotTheInventorySubject(t *testing.T) {
	const subjectID, orderedID = 7, 8
	w, err := sim.NewLootWorld(1, sim.Bounds{Width: worldFixtureW, Height: worldFixtureH}, sim.ModeCanonical, sim.Terrain{},
		[]sim.Entity{{ID: subjectID, X: poHeroX, Y: poHeroY}, {ID: orderedID, X: poHeroX + 1, Y: poHeroY}},
		nil, sim.Relations{},
		[]sim.Sack{{X: poSackX, Y: poSackY, Items: []uint16{eqSwordCode}}})
	if err != nil {
		t.Fatalf("NewLootWorld: %v", err)
	}
	m := worldFixtureMap()
	ms := &Mission{Number: 1, Map: m, World: w,
		Party: []mapload.PartyMember{{PlayerCharacter: true, StartingHero: true}, {PlayerCharacter: true}},
		Start: mapload.Start{IDs: []sim.EntityID{subjectID, orderedID}}}
	mw := openMission(ms, nil, nil, worldFixtureViewer(t, m), missionSource{}, nil, nil)

	if !mw.invSubjectSet || mw.invSubject.ID != subjectID {
		t.Fatalf("setup: inventory subject = %v,%v, want %d — this case needs the two to differ",
			mw.invSubject.ID, mw.invSubjectSet, subjectID)
	}

	mw.grab(orderedID, poSackX, poSackY, ui.GrabAtCell)
	arrived := -1
	for i := 1; i <= 400; i++ {
		mw.tick()
		if e, ok := mw.entity(orderedID); ok && e.X == poSackX && e.Y == poSackY {
			arrived = i
			break
		}
	}
	if arrived < 0 {
		t.Fatal("setup: the ordered unit never reached the sack's cell")
	}
	mw.tick()

	codes, ok := w.Carried(orderedID)
	if !ok || len(codes) != 1 || codes[0] != eqSwordCode {
		t.Errorf("Carried(%d) = %v,%v, want the sack's one code — the take must act for the ORDERED unit",
			orderedID, codes, ok)
	}
	if got, _ := w.Carried(subjectID); len(got) != 0 {
		t.Errorf("Carried(%d) = %v, want none — the inventory window's subject did not take this sack",
			subjectID, got)
	}
}

// A SAV written between a pickup order's arrival and its take keeps the order:
// the cold LOAD takes the sack on its first step, as the saving window does.
func TestASAVBetweenPickupArrivalAndTakeLoadsAndTakes(t *testing.T) {
	f := castOrderFront(t)
	w := f.live.world
	if err := w.ReplaceGroundSacks([]sim.Sack{{X: 10, Y: 13, Gold: 500}}); err != nil {
		t.Fatal(err)
	}
	purse := w.Purse(1)
	f.live.grab(1, 10, 13, ui.GrabAtCell)
	arrived := false
	for n := 0; n < 200 && !arrived; n++ {
		f.live.tick()
		e, _ := w.Entity(1)
		arrived = e.X == 10 && e.Y == 13 && w.SackPickupArrived(1)
	}
	if e, _ := w.Entity(1); !arrived || len(w.Sacks()) != 1 || e.PendingOrder.Kind != sim.PendingPickup {
		t.Fatalf("arrival cut: arrived %v, sacks %v, hero %+v, want the order held and the sack left", arrived, w.Sacks(), e)
	}
	raw, _, _ := saveCurrentEffect(t, f)
	cold := openCurrentEffectSave(t, f, raw)
	assertCurrentWorldEqual(t, w, cold.live.world, "pickup arrival SAVE cut")
	for _, mw := range []*FrontEnd{f, cold} {
		mw.live.tick()
		e, _ := mw.live.world.Entity(1)
		if len(mw.live.world.Sacks()) != 0 || mw.live.world.Purse(1) != purse+500 || e.PendingOrder.Kind != sim.PendingNone || e.ActorState != 2 {
			t.Fatalf("take after the cut: sacks %v, purse %d, hero %+v", mw.live.world.Sacks(), mw.live.world.Purse(1), e)
		}
	}
	assertCurrentWorldEqual(t, w, cold.live.world, "pickup take after LOAD")
}
