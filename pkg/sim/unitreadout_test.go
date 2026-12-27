package sim

import (
	"reflect"
	"slices"
	"testing"
)

func init() {
	worldMethods = append(worldMethods, "CommandOrder", "SackContents", "TriggerReadout", "UnitOrders", "UnitReadout")
	slices.Sort(worldMethods)
	id := reflect.ValueOf(EntityID(1))
	worldArgReaders["CommandOrder"] = []reflect.Value{reflect.ValueOf(Attack(1, 2))}
	worldArgReaders["SackContents"] = []reflect.Value{reflect.ValueOf(int32(1)), reflect.ValueOf(int32(1))}
	worldArgReaders["TriggerReadout"] = []reflect.Value{reflect.ValueOf(ScriptTrigger{})}
	worldArgReaders["UnitOrders"] = []reflect.Value{id, reflect.ValueOf([]UnitOrder(nil))}
	worldArgReaders["UnitReadout"] = []reflect.Value{id}
}

// The reader names the running act of a unit first and then what truly follows
// it, each order once: for a walk, an order the group has not read, a blow with
// a move or a pick-up behind it, a cast whose order a hit has changed, a
// retreat that waits, a patrol whose ring repeats a cell. It changes no byte of
// the World.
func TestUnitReadoutStatesOrderGoalAndQueue(t *testing.T) {
	w := storedOrderWorld(t, ScriptROM1)
	w.entities[0].Speed = 8
	at := func(o ShownOrder, x, y int32) UnitOrder { return UnitOrder{Order: o, Goal: GoalCell, X: x, Y: y} }
	read := func(what string, want ...UnitOrder) UnitReadout {
		t.Helper()
		before := w.Hash()
		r, ok := w.UnitReadout(1)
		if !ok || len(r.Orders) != len(want) {
			t.Fatalf("%s: %+v, want orders %+v", what, r, want)
		}
		for i := range want {
			if r.Orders[i] != want[i] {
				t.Errorf("%s: order %d is %+v, want %+v", what, i, r.Orders[i], want[i])
			}
		}
		if w.Hash() != before {
			t.Fatalf("%s: the reader changed the World", what)
		}
		return r
	}
	victim := func() UnitOrder {
		e, _ := w.Entity(2)
		return UnitOrder{Order: ShownAttack, Goal: GoalUnit, ID: 2, X: e.X, Y: e.Y}
	}
	read("idle", UnitOrder{Order: ShownStand})

	Step(w, []Command{MoveTo(1, CellPoint{X: 9, Y: 3})})
	if r := read("walk", UnitOrder{Order: ShownWalk, Goal: GoalCell, X: 9, Y: 3}); r.Phase != PhaseStep || r.Left == 0 || !r.Stepping {
		t.Errorf("walk: %+v", r)
	}

	Step(w, []Command{Attack(1, 2)})
	r := read("stored attack", victim())
	left := r.WaitCount
	if r.Wait != WaitPass || left < 1 || left > 16 {
		t.Fatalf("stored attack: %+v", r)
	}
	for ; left > 1; left-- {
		Step(w, nil)
	}
	if !w.entities[0].PendingOrder.Stored {
		t.Error("the order was read before the step the reader named")
	}
	if Step(w, nil); w.entities[0].PendingOrder.Stored {
		t.Error("the order was not read in the step the reader named")
	}
	for i := 0; i < 200 && w.entities[0].AttackPhase != AttackCharging; i++ {
		Step(w, nil)
	}
	if r = read("strike", victim()); r.Phase != PhaseStrike || r.Left == 0 {
		t.Errorf("strike: %+v", r)
	}
	Step(w, []Command{PickUp(1, CellPoint{X: 6, Y: 3})})
	read("waiting pick-up", victim(), at(ShownPickup, 6, 3))

	w, _ = abpWorld(t, nil)
	Step(w, []Command{Attack(abpHero, abpFoe)})
	for k := 0; k < 8 && laEnt(t, w, abpHero).AttackPhase == AttackReady; k++ {
		Step(w, nil)
	}
	Step(w, []Command{GroupMoveTo(abpHero, CellPoint{X: 20, Y: 30}, 1)})
	if o := w.UnitOrders(abpHero, nil); len(o) != 2 || o[0].Order != ShownAttack || o[1] != at(ShownWalk, 20, 30) {
		t.Errorf("a move behind a blow: %+v", o)
	}

	book, known := creatureBookOf(map[uint32]uint8{1: 7, 2: 7})
	w = creatureWorld(t, creatureAimRules(), creatureCertainSlot(1), known, book)
	engRun(w, 1)
	w.entities[w.indexOf(1)].CreatureSpells = creatureCertainSlot(2)
	w.orderAttack(w.indexOf(1), 2)
	if o := w.UnitOrders(1, nil); len(o) != 2 || o[0].Spell != 1 || o[0].ID != 2 || o[1].Spell != 2 || o[1].Goal != GoalCell {
		t.Errorf("a cast whose order has changed: %+v", o)
	}

	w = selectionWorld(t)
	e := &w.entities[0]
	e.ActorState, e.Retreat = actorStateRetreat, RetreatContinuation{Known: true, Pending: true, X: 17, Y: 20}
	read("waiting retreat", at(ShownRetreat, 17, 20))

	w = savedGroupWorld(t)
	w.entities[0].X, w.entities[0].Y, w.entities[0].ActorState = 8, 8, actorStatePatrol
	w.savedGroups.Groups[0].AI[0x20] = 0
	o := w.savedOrder(10)
	o.State, o.Patrol = uint32(actorStatePatrol), []uint16{0x0808, 0x0909, 0x0808, 0x0a0a}
	o.Raw[2], o.Raw[3] = 8, 8
	if got := w.UnitOrders(10, nil); len(got) != 2 || got[0] != at(ShownPatrol, 9, 9) || got[1] != at(ShownPatrol, 8, 8) {
		t.Errorf("a ring that repeats a cell: %+v", got)
	}
	w.entities[0].HP = 0
	if got := w.UnitOrders(10, nil); w.entities[0].Alive() || len(got) != 1 || got[0].Order != ShownDown {
		t.Errorf("a felled unit: %+v", got)
	}
}
