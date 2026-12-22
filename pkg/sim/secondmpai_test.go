package sim

import (
	"fmt"
	"testing"
)

// The second game's search asks its stop questions once per pair of half
// passes in every arm: the near search and a larger unit's far search keep no
// test before the second half pass of a pair, as the one-cell far search does
// not.
func TestSecondSearchStopsOncePerPairInEveryArm(t *testing.T) {
	b := Bounds{Width: 7, Height: 5}
	route := func(second bool, r relation, half int32, rule budgetRule) string {
		w := csWorld(t, b, ModeCanonical, openGrid(b), farSearchCost, DomainGround, 0, 2)
		if second {
			secondProfileOf(w)
		}
		got, ok := w.canonicalRoute(newRouteScratch(w), 0, r, half, rule, exactGoal, 3, 4)
		return fmt.Sprint(got, ok)
	}
	const pairRoute = "[{1 2} {2 2} {3 2} {4 3} {3 4}] true"
	for _, tc := range []struct {
		name string
		r    relation
		half int32
		rule budgetRule
	}{
		{"larger unit far search", terrainRelation, noWindow, largeBudget},
		{"near search", unitRelation, dynamicWindow, scaledBudget},
	} {
		t.Run(tc.name, func(t *testing.T) {
			first, second := route(false, tc.r, tc.half, tc.rule), route(true, tc.r, tc.half, tc.rule)
			if first != "[{1 2} {2 2} {2 3} {3 4}] true" {
				t.Fatalf("first game route %s, want its test before every generation", first)
			}
			if second != pairRoute {
				t.Fatalf("second game route %s, want %s", second, pairRoute)
			}
		})
	}
}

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
