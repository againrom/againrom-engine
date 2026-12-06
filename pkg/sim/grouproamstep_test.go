package sim

import "testing"

// A Roam step is drawn as the original's: the eight offsets of the claim
// table, one draw of 0..7 per attempt, twenty cells along the drawn offset
// (R2-ENGINE-2877). The step the first admissible draw gives is the one
// returned, with no draw spent past it.
func TestGroupRoamStepUsesTheOriginalOffsetsAndDrawOrder(t *testing.T) {
	dx := [8]int32{0, 1, 1, 1, 0, -1, -1, -1}
	dy := [8]int32{-1, -1, 0, 1, 1, 1, 0, -1}
	for r := range savedRoamDirections {
		if savedRoamDirections[r].x != dx[r] || savedRoamDirections[r].y != dy[r] {
			t.Fatalf("offset %d = %v, want (%d,%d)", r, savedRoamDirections[r], dx[r], dy[r])
		}
	}
	w, err := NewWorld(17, Bounds{Width: 80, Height: 80}, ModeCanonical, nil, []Entity{
		{ID: 1, Owner: 9, Group: 19, X: 30, Y: 30, HP: 100, MaxHP: 100},
	})
	if err != nil {
		t.Fatal(err)
	}
	probe := w.rng
	r := probe.aiRange(8)
	want := cell{30 + 20*dx[r], 30 + 20*dy[r]}
	got, counter, ok := w.rollRoamCell(cell{30, 30}, []int{0}, 51)
	if !ok || counter != 0 || got != want || w.rng != probe {
		t.Fatalf("step %v counter %d ok %t, want %v after exactly one draw", got, counter, ok, want)
	}
}
