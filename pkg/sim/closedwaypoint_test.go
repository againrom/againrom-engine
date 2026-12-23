package sim

import (
	"slices"
	"testing"
)

// TestANearSearchSettlesBesideATerrainClosedWaypoint: a stored route whose
// waypoint the terrain has since closed still serves: the near search never
// labels the closed cell and walks toward a labelled cell beside it, in both
// games (AI-1362, R2-ENGINE-5704).
func TestANearSearchSettlesBesideATerrainClosedWaypoint(t *testing.T) {
	const side = 16
	closed := cell{4, 0}
	route := []cell{{1, 0}, {2, 0}, {3, 0}, closed, {5, 0}, {6, 0}}
	walkStepGames(t, func(t *testing.T, second bool) {
		grid := make([]byte, side*side)
		grid[closed.y*side+closed.x] = blockGround
		w := mustWorldGrid(t, 1, Bounds{Width: side, Height: side}, ModeCanonical, grid,
			[]Entity{walkStepUnit(1, 0, 0, 16)})
		if second {
			secondProfileOf(w)
		}
		Step(w, []Command{MoveTo(1, CellPoint{X: 6, Y: 0})})
		w.routes[0] = slices.Clone(route)
		if got := sgFar(w); got != 0 {
			t.Fatalf("%d far search(es) due, want none", got)
		}
		for tick := 0; tick < 256 && w.entities[0].X == 0; tick++ {
			Step(w, nil)
		}
		if !slices.Contains(w.routes[0], closed) {
			t.Fatalf("the stored route %v was replaced", w.routes[0])
		}
		for range 256 {
			if e := w.entities[0]; e.X == closed.x && e.Y == closed.y {
				t.Fatal("the mover stands in the closed cell")
			}
			Step(w, nil)
		}
		if e := w.entities[0]; e.X != 6 || e.Y != 0 {
			t.Fatalf("the mover ended at (%d,%d), want (6,0)", e.X, e.Y)
		}
	})
}
