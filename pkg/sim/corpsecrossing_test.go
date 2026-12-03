package sim

import "testing"

func TestRouteThroughReleasedCorpseCell(t *testing.T) {
	for _, name := range []string{"fresh", "saved planes"} {
		t.Run(name, func(t *testing.T) {
			actors := dwnPair()
			overlap := actors[1]
			overlap.ID = 3
			w := mustWorld(t, 1, dwnCorridor, append(actors, overlap))
			if name == "saved planes" {
				base := &SavedCellPlanes{Costs: [11]byte{255}}
				if err := w.ConstructSavedCellPlanes(CellPlaneStart{Base: base}); err != nil {
					t.Fatal(err)
				}
			}
			fell := func(id EntityID) {
				Step(w, []Command{Damage(id, 110)})
				if w.enterable(newRouteScratch(w), 0, 2, 0) {
					t.Fatal("body released during its fall (HERO-DEATH-026)")
				}
				for range dwnDwell {
					Step(w, nil)
				}
			}
			fell(2)
			if w.enterable(newRouteScratch(w), 0, 2, 0) {
				t.Fatal("the living unit sharing the corpse cell lost its place")
			}
			fell(3)
			route, ok := w.searchRoute(newRouteScratch(w), 0, unitRelation, noWindow, flatBudget, exactGoal, 4, 0)
			if !ok || len(route) != 4 {
				t.Fatalf("route through both bodies: %v, found %t", route, ok)
			}
			Step(w, []Command{MoveTo(1, CellPoint{X: 2, Y: 0})})
			for range 16 {
				Step(w, nil)
			}
			if e := w.entities[0]; e.X != 2 || e.Y != 0 {
				t.Fatalf("walker stopped at (%d,%d)", e.X, e.Y)
			}
		})
	}
}

func TestLoadedCorpseCellReleasesOnlyUnclaimedBit(t *testing.T) {
	actors := []Entity{
		{ID: 1, X: 2, Y: 2, HP: -203, MaxHP: 10, Decay: DecayStage(4)},
		{ID: 2, X: 3, Y: 2, HP: 10, MaxHP: 10},
	}
	w := cellPlaneSlotWorld(t, actors, nil)
	key := cellKey(2, 2)
	w.savedCellPlanes.Dynamic[key] = 0xe0
	w.entities[1].HasTarget = true
	w.entities[1].Walk = WalkRefresh{Listed: true, NextX: 2, NextY: 2}
	w.ReconcileTerminalActorRegistry(nil)
	if got := w.savedCellPlanes.Dynamic[key]; got != 0xe0 {
		t.Fatalf("reserved cell changed to %#x", got)
	}
	w.clearOrder(1)
	w.ReconcileTerminalActorRegistry(nil)
	if got := w.savedCellPlanes.Dynamic[key]; got != 0xa0 {
		t.Fatalf("released cell flags %#x, want 0xa0", got)
	}
}

func TestTakenSackCellOpensAfterTheTakerLeaves(t *testing.T) {
	w := cellPlaneSlotWorld(t, []Entity{
		{ID: 1, X: 2, Y: 2, HP: 10, MaxHP: 10},
		{ID: 2, X: 3, Y: 3, HP: 10, MaxHP: 10},
	}, []Sack{{X: 2, Y: 2, Gold: 5}})
	w.registerPlacedSackCell(2, 2)
	if err := w.TakeSack(1, 2, 2); err != nil {
		t.Fatal(err)
	}
	key := cellKey(2, 2)
	if c := w.motionCell(key); c == nil || !cellSlotTaken(c.Ground) || w.savedCellPlanes.Dynamic[key]&0x40 == 0 {
		t.Fatalf("the taker lost the cell: %+v", c)
	}
	Step(w, []Command{MoveTo(1, CellPoint{X: 2, Y: 5})})
	for range 64 {
		Step(w, nil)
	}
	if e := w.entities[0]; e.X != 2 || e.Y != 5 {
		t.Fatalf("taker at (%d,%d)", e.X, e.Y)
	}
	if got := w.savedCellPlanes.Dynamic[key]; got&0x40 != 0 {
		t.Fatalf("cell stays occupied: flags %#x", got)
	}
	if s := newRouteScratch(w); !w.cellsOpen(s, 1, 2, 2, 0, true) {
		t.Fatal("cell closed to a route")
	}
}
