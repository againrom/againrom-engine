package sim

import (
	"encoding/binary"
	"testing"
)

// A search a LOAD adopted, then a walk to another cell, then an attack
// order at the held victim: the order drops the walk's route with the
// search, so the World stays one a cold LOAD reads back
// equal.
func TestAnAttackOrderAfterAWalkKeepsNoRouteForTheAdoptedSearch(t *testing.T) {
	w := importedPursuitLine(t, map[EntityID]EntityID{1: 2})
	if !cbAt(t, w, 1).Pursuit.Held {
		t.Fatal("the fixture needs an adopted search")
	}
	adopted := cbAt(t, w, 1).Pursuit
	adopted.Count, adopted.Passes = 8, 3
	Step(w, []Command{MoveTo(1, CellPoint{X: 8, Y: 14})})
	// A group walk leaves the adopted search held; the single walk drops it,
	// so the fixture puts it back.
	w.entities[indexOfEntity(w.entities, 1)].Pursuit = adopted
	if e := cbAt(t, w, 1); !e.HasTarget || e.TargetX != 8 || e.TargetY != 14 || len(w.Route(1)) == 0 {
		t.Fatalf("the walk left target %v (%d,%d)", e.HasTarget, e.TargetX, e.TargetY)
	}
	if !w.orderAttack(indexOfEntity(w.entities, 1), 2) {
		t.Fatal("the order was refused")
	}
	for k := 0; k < 6; k++ {
		Step(w, nil)
		raw, err := w.MarshalBinary()
		if err != nil {
			t.Fatalf("step %d: the World does not round trip: %v", k, err)
		}
		var cold World
		if err := cold.UnmarshalBinary(raw); err != nil {
			t.Fatalf("step %d: LOAD refused the form: %v", k, err)
		}
		if cold.Hash() != w.Hash() {
			t.Fatalf("step %d: cold LOAD hash %x, live %x", k, cold.Hash(), w.Hash())
		}
	}
}

// A dying actor's loaded +0x7c key stays as read when it holds no search:
// LOAD maps a key only for an actor at stage zero, so clearing it at SAVE
// would change the World a LOAD builds.
func TestADyingActorsLoadedSearchKeySurvivesTheMoverWriter(t *testing.T) {
	w := importedPursuitLine(t, nil)
	key := func(id EntityID) uint32 { return 0x5000 + uint32(id) }
	known := func(k uint32) bool { return k == 0x5002 }
	e := cbAt(t, w, 1)
	var m [MoverLen]byte
	binary.LittleEndian.PutUint32(m[0x7c:], 0x5002)
	live := m
	w.ProjectPursuit(e, &live, key, known)
	if binary.LittleEndian.Uint32(live[0x7c:]) != 0 {
		t.Fatal("a living actor's key naming an actor was kept")
	}
	dying := e
	dying.Decay = DecayFallen
	dead := m
	w.ProjectPursuit(dying, &dead, key, known)
	if binary.LittleEndian.Uint32(dead[0x7c:]) != 0x5002 {
		t.Fatalf("a dying actor's key became %x", binary.LittleEndian.Uint32(dead[0x7c:]))
	}
}
