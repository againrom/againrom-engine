package sim

import (
	"slices"
	"testing"
)

// The second game's unit-level guard scans the constructor's movement block
// byte, 5 cells around the post, and a larger ScanRange does not widen it
// (R2-ENGINE-2875).
func TestSecondGameGuardBlockIgnoresScanRange(t *testing.T) {
	guard := withdrawalFighter(1, 2, 20, 20, 100)
	guard.ScanRange = 9
	near := withdrawalFighter(2, 3, 25, 20, 100)
	far := withdrawalFighter(3, 3, 26, 20, 100)
	w := engWorld(t, engRel(t, [3]uint32{2, 3, 1}), guard, near, far)
	w.rom2, w.game = &rom2ScriptState{}, newGameProfile(ScriptROM2)
	if got := w.postCandidates(0, cell{x: 20, y: 20}); !slices.Equal(got, []int{1}) {
		t.Fatalf("second-game guard block lists %v, want the hostile at 5 cells only", got)
	}
}
