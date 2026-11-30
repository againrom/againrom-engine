package sim

import (
	"fmt"
	"testing"
)

// heroOutcome is what a hero shows after an order: where it stands, what it
// does and where its post is.
func heroOutcome(w *World, id EntityID) string {
	e := &w.entities[indexOfEntity(w.entities, id)]
	return fmt.Sprintf("at %d,%d state %d post %d,%d escort %d", e.X, e.Y, e.ActorState, e.PostX, e.PostY, e.EscortRange)
}

var mainHeroesOrders = []int32{1, 2, 3, 4, 5, 14, 17, 18}

// Each order through Main Heroes moves and holds both heroes as the same order
// to the authored group of exactly those heroes does, in both games.
func TestMainHeroesOrderActsAsTheAuthoredGroupOfThoseHeroesDoes(t *testing.T) {
	for _, second := range []bool{false, true} {
		for _, order := range mainHeroesOrders {
			control := valueOrderWorld(t, second)
			control.runInstant(valueOrderInstant(7, order))
			stepValueOrderWorld(control, 150)
			w := valueOrderWorld(t, second)
			w.runInstant(valueOrderInstant(partyGroup, order))
			stepValueOrderWorld(w, 150)
			for _, id := range []EntityID{1, 2} {
				if got, want := heroOutcome(w, id), heroOutcome(control, id); got != want {
					t.Errorf("second=%v order %d hero %d: Main Heroes %s, authored %s", second, order, id, got, want)
				}
			}
			if order == 2 || order == 4 {
				if got := heroOutcome(w, 1); got == heroOutcome(valueOrderWorld(t, second), 1) {
					t.Errorf("second=%v order %d: the hero was not ordered", second, order)
				}
			}
		}
	}
}

// The order moves the heroes out of their authored group into one new command
// Group of exactly the heroes, and no other unit changes Group.
func TestMainHeroesOrderMovesTheHeroesIntoOneNewGroup(t *testing.T) {
	for _, second := range []bool{false, true} {
		w := valueOrderWorld(t, second)
		w.runInstant(valueOrderInstant(partyGroup, 4))
		g1, g2 := w.savedGroupFor(1), w.savedGroupFor(2)
		if g1 == nil || g1 != g2 || g1.Selector == 7 || len(g1.Members) != 2 {
			t.Fatalf("second=%v: the heroes stand in %+v and %+v", second, g1, g2)
		}
		if g := w.savedGroupFor(10); g == nil || g.Selector != 20 || len(g.Members) != 2 {
			t.Errorf("second=%v: the other player's group changed to %+v", second, g)
		}
		for _, g := range w.savedGroups.Groups {
			if g.Selector == 7 && len(g.Members) != 0 {
				t.Errorf("second=%v: group 7 still holds %d members", second, len(g.Members))
			}
		}
	}
}

// A hero that is not a main hero keeps its Group and takes no order.
func TestMainHeroesOrderLeavesOtherUnitsOfThePlayerAlone(t *testing.T) {
	partyHeroesGames(t, func(t *testing.T, second bool) {
		w := partyHeroesWorld(t, second)
		before := heroOutcome(w, 6)
		w.runInstant(partyOrder(4, 30, 30))
		stepValueOrderWorld(w, 60)
		if got := heroOutcome(w, 6); got != before {
			t.Errorf("the mercenary changed from %s to %s", before, got)
		}
		if g := w.savedGroupFor(5); g == nil || len(g.Members) != 1 {
			t.Errorf("the enemy group member changed to %+v", g)
		}
	})
}

// An order through Main Heroes, a save between it and the arrival, and a load:
// the resumed world stays equal to the world that was not saved.
func TestMainHeroesOrderAcrossSaveAndLoad(t *testing.T) {
	for _, second := range []bool{false, true} {
		for _, order := range []int32{2, 4, 14} {
			straight := valueOrderWorld(t, second)
			straight.runInstant(valueOrderInstant(partyGroup, order))
			stepValueOrderWorld(straight, 150)
			w := valueOrderWorld(t, second)
			w.runInstant(valueOrderInstant(partyGroup, order))
			stepValueOrderWorld(w, 20)
			form, err := w.MarshalBinary()
			if err != nil {
				t.Fatal(err)
			}
			var back World
			if err := back.UnmarshalBinary(form); err != nil {
				t.Fatal(err)
			}
			back.SetMainHeroes([]EntityID{1, 2})
			stepValueOrderWorld(&back, 130)
			if back.Hash() != straight.Hash() {
				t.Errorf("second=%v order %d: the resumed world differs from the straight one", second, order)
			}
			for _, id := range []EntityID{1, 2} {
				if order != 14 && heroOutcome(&back, id) == heroOutcome(valueOrderWorld(t, second), id) {
					t.Errorf("second=%v order %d hero %d: the order was never carried out", second, order, id)
				}
				if got, want := heroOutcome(&back, id), heroOutcome(straight, id); got != want {
					t.Errorf("second=%v order %d hero %d: after LOAD %s, straight %s", second, order, id, got, want)
				}
			}
		}
	}
}
