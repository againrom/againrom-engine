package sim

import (
	"slices"
	"testing"
)

func TestLoadedAttackNeedsOneNeighbourAfterTheTurn(t *testing.T) {
	for _, route := range [][]uint16{nil, {0x100f}, {0x100d}, {0x100e, 0x100d}, {0x100e}} {
		w := savedTurnWorldForTest(t, 149, 192, 17, 1, 0)
		w.motionFor(7).DynamicRoute = route
		before := w.Hash()
		a := w.Actions()
		a.Actors[0].MotionIssue = attackAfterTurnAndStep
		err := w.RestoreActions(a, nil)
		if len(route) == 1 && route[0] == 0x100e {
			if err != nil {
				t.Fatal(err)
			}
		} else if err == nil || w.Hash() != before {
			t.Fatalf("route %x was not rejected atomically: %v", route, err)
		}
	}
}

// SAV-2219: an order given over a loaded turn lets it take one more step, and
// the turn to the new side starts from there.
func TestOrderOverALoadedTurnStartsFromOneMoreStep(t *testing.T) {
	w := savedTurnWorldForTest(t, 60, 128, 15, 1, 4)
	cold := retreatRoundTrip(t, w)
	e := w.entities[0]
	order := []Command{MoveTo(e.ID, CellPoint{X: e.X, Y: e.Y - 3})}
	var got []uint8
	for range 6 {
		Step(w, order)
		Step(cold, order)
		order = nil
		got = append(got, w.entities[0].Facing)
		if w.Hash() != cold.Hash() {
			t.Fatal("cold turn continuation differs")
		}
	}
	if want := []uint8{75, 60, 45, 30, 15, 0}; !slices.Equal(got, want) {
		t.Fatalf("facings %v, want %v", got, want)
	}
}

// SAV-2223: an attack on a unit behind, given over a loaded turn, lets the turn
// and the old walk's step end, and only then turns to the victim.
func TestAnAttackOverALoadedTurnEndsTheTurnAndStepFirst(t *testing.T) {
	w, m, cells, blocks := savedMotionFixture(t, 128, 128, 0, 0, 0, 0, 0,
		Entity{ID: 9, Owner: 2, ActorState: actorStateAcquire, Reach: 1, X: 16, Y: 16, HP: 100, MaxHP: 100, Speed: 1000})
	m.StaticRoute, m.DynamicRoute = []uint16{0x100e, 0x100d}, []uint16{0x100e, 0x100d}
	m.Mover[0], m.Mover[1], m.Mover[10], m.Mover[0xa0] = 149, 192, 17, 1
	w.savedOrder(7).Raw[8], w.savedOrder(7).Raw[9] = 1, 0
	importSavedMotion(t, w, m, cells, blocks)

	order := []Command{Attack(7, 9)}
	var facings []uint8
	var cold *World
	for tick := range 12 {
		Step(w, order)
		if cold != nil {
			Step(cold, order)
			if w.Hash() != cold.Hash() {
				t.Fatalf("tick %d: cold turn continuation differs", tick)
			}
		}
		order = nil
		if tick == 0 {
			cold = retreatRoundTrip(t, w)
		}
		facings = append(facings, w.entities[0].Facing)
		if e := w.entities[0]; e.Facing != 192 && tick > 2 {
			if e.X != 14 || e.Transit != 0 {
				t.Fatalf("turned to the victim at x %d, transit %d, facings %v", e.X, e.Transit, facings)
			}
			break
		}
	}
	if want := []uint8{166, 183, 192}; len(facings) < 4 || !slices.Equal(facings[:3], want) || facings[len(facings)-1] == 192 {
		t.Fatalf("facings %v, want %v, the step and the turn to the victim", facings, want)
	}
}
