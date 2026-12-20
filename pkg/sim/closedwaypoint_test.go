package sim

import (
	"slices"
	"testing"
)

// TestANearSearchSettlesBesideATerrainClosedWaypoint: a stored route whose
// waypoint the terrain has since closed still serves in the first game, whose
// near search never labels the closed cell and walks toward a labelled cell
// beside it (AI-1362); the second game still sends that tick to one far
// search (DIV-2048).
func TestANearSearchSettlesBesideATerrainClosedWaypoint(t *testing.T) {
	const side = 16
	closed := cell{4, 0}
	grid := make([]byte, side*side)
	grid[closed.y*side+closed.x] = blockGround
	route := []cell{{1, 0}, {2, 0}, {3, 0}, closed, {5, 0}, {6, 0}}
	for _, tc := range []struct {
		name string
		game ScriptDialect
		far  int
	}{{"first game", ScriptROM1, 0}, {"second game", ScriptROM2, 1}} {
		s, err := newScript(tc.game, nil, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		w, err := NewScriptedWorld(1, Bounds{Width: side, Height: side}, ModeCanonical, grid,
			[]Entity{{ID: 1, X: 0, Y: 0, TargetX: 6, TargetY: 0, HasTarget: true, Speed: 10, TokenSize: 1}}, s)
		if err != nil {
			t.Fatal(err)
		}
		w.routes[0] = slices.Clone(route)
		if got := sgFar(w); got != tc.far {
			t.Fatalf("%s: %d far search(es) due, want %d", tc.name, got, tc.far)
		}
		if tc.far != 0 {
			continue
		}
		for tick := 0; tick < 256 && w.entities[0].X == 0; tick++ {
			Step(w, nil)
		}
		if !slices.Contains(w.routes[0], closed) {
			t.Fatalf("%s: the stored route %v was replaced", tc.name, w.routes[0])
		}
		for range 256 {
			if e := w.entities[0]; e.X == closed.x && e.Y == closed.y {
				t.Fatalf("%s: the mover stands in the closed cell", tc.name)
			}
			Step(w, nil)
		}
		if e := w.entities[0]; e.X != 6 || e.Y != 0 {
			t.Fatalf("%s: the mover ended at (%d,%d), want (6,0)", tc.name, e.X, e.Y)
		}
	}
}
