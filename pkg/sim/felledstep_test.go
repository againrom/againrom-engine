package sim

import (
	"slices"
	"testing"
)

// A unit felled in a step holds both cells of it, before the border and after
// it (MOVE-641): another unit goes round them, the mover words a SAVE writes
// give a loaded body the same two, and both open when the body goes.
func TestABodyFelledInAStepHoldsBothCellsUntilItGoes(t *testing.T) {
	left, entered := cell{5, 5}, cell{6, 5}
	for _, after := range []bool{false, true} {
		body, claim := left, entered
		if after {
			body, claim = entered, left
		}
		w := mustWorld(t, 1, Bounds{Width: 16, Height: 16}, []Entity{
			{ID: 1, X: 5, Y: 5, Speed: 16, HP: 10, MaxHP: 10, DyingTime: 6},
			{ID: 2, X: 9, Y: 5, Speed: 16, HP: 10, MaxHP: 10},
		})
		Step(w, []Command{MoveTo(1, CellPoint{X: 10, Y: 5})})
		for n := 0; n < 64 && !(w.entities[0].stepping() && cellOf(&w.entities[0]) == body); n++ {
			Step(w, nil)
		}
		if e := w.entities[0]; !e.stepping() || cellOf(&e) != body {
			t.Fatalf("after %v: the walker is not in the step: %+v", after, e)
		}
		Step(w, []Command{Damage(1, 110)})
		held := func(w *World) bool {
			s := newRouteScratch(w)
			return !w.enterable(s, 1, left.x, left.y) && !w.enterable(s, 1, entered.x, entered.y)
		}
		if at, ok := w.entities[0].heldCell(); w.entities[0].Alive() || !ok || at != claim || !held(w) {
			t.Fatalf("after %v: the body holds %v (%v), want %v", after, at, ok, claim)
		}
		route, ok := w.searchRoute(newRouteScratch(w), 1, unitRelation, noWindow, flatBudget, exactGoal, 3, 5)
		if !ok || slices.Contains(route, left) || slices.Contains(route, entered) {
			t.Fatalf("after %v: the way past the body is %v (%v)", after, route, ok)
		}

		m, err := w.ProjectMotion(w.entities[0], SavedActorMotion{Entity: 1}, true)
		if err != nil {
			t.Fatal(err)
		}
		want := [2]uint16{packedCell(entered.x, entered.y), packedCell(claim.x, claim.y)}
		if got := moverClaimWords(&m.Mover); got != want {
			t.Fatalf("after %v: the saved words are %#x, want %#x", after, got, want)
		}
		fromWords := cloneWorld(t, w)
		fromWords.entities[0].clearStride()
		fromWords.savedMotion = &savedActorMotionState{Motions: []SavedActorMotion{m}}
		fromWords.clearRestoredFelledActions(0)
		if fromWords.entities[0].Stride != w.entities[0].Stride || !held(fromWords) {
			t.Fatalf("after %v: the words give the body %+v", after, fromWords.entities[0].Stride)
		}

		loaded := cloneWorld(t, w)
		for n := 0; n < 32 && indexOfEntity(w.entities, 1) == 0 && !w.entities[0].CorpseRemoved(); n++ {
			Step(w, nil)
			Step(loaded, nil)
			if w.Hash() != loaded.Hash() {
				t.Fatalf("after %v: the loaded World parts at step %d", after, n)
			}
		}
		s, walker := newRouteScratch(w), indexOfEntity(w.entities, 2)
		if !w.enterable(s, walker, left.x, left.y) || !w.enterable(s, walker, entered.x, entered.y) {
			t.Fatalf("after %v: a cell stays closed when the body has gone", after)
		}
	}
}
