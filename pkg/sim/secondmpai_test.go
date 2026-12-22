package sim

import (
	"fmt"
	"testing"
)

// A group's candidate list follows the world list, the order the actor
// traversal keeps and a save restores, so the first of two equal scores is the
// earlier one in that list, in both games (AI-1490, R2-ENGINE-2176).
func TestSecondGroupCandidatesFollowTheWorldListOrder(t *testing.T) {
	for _, tc := range []struct {
		name   string
		second bool
		want   string
	}{
		{"first game", false, "[2 1]"},
		{"second game", true, "[2 1]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			member := engFighter(1, 2, 20, 20)
			a, b := engFighter(2, SelfSlot, 20, 19), engFighter(3, SelfSlot, 20, 21)
			w := engWorld(t, engRel(t, [3]uint32{2, SelfSlot, 1}), member, a, b)
			if tc.second {
				secondProfileOf(w)
			}
			if err := w.RestoreActorTraversal([]EntityID{1, 3, 2}); err != nil {
				t.Fatal(err)
			}
			got := w.groupCandidates(aiGroup{owner: 2, members: []int{0}}, false)
			if s := fmt.Sprint(got); s != tc.want {
				t.Fatalf("candidates %s, want %s", s, tc.want)
			}
		})
	}
}

// A back-off casts Teleport at the caster's cell moved byte(ScanRange - 1)
// cells from the hostiles' mean point: a sight of 1 casts at its own cell,
// and a sight of 0 wraps to 255 cells and lands on the map's bound.
func TestSecondBackOffCastsAtTheByteBelowScanRange(t *testing.T) {
	for _, tc := range []struct {
		name         string
		sight        uint8
		wantX, wantY int32
	}{
		{"sight 1 casts at its own cell", 1, 20, 20},
		{"sight 0 wraps and lands on the bound", 0, 8, 21},
		{"sight 5 casts four cells away", 5, 16, 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := teleportWorld(t, true, true, 10, 30, 30, 0)
			w.entities[0].ScanRange = tc.sight
			regWithdrawalPass(w, nil)
			got := w.entities[0]
			if len(w.bookCasts) != 1 || !w.bookCasts[0].AtCell || w.bookCasts[0].X != tc.wantX || w.bookCasts[0].Y != tc.wantY || got.HasTarget {
				t.Fatalf("want a cast at (%d,%d), got casts %+v target (%d,%d,%t)", tc.wantX, tc.wantY, w.bookCasts, got.TargetX, got.TargetY, got.HasTarget)
			}
		})
	}
}
