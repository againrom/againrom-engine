package sim

import (
	"slices"
	"testing"
)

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
