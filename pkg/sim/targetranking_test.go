package sim

import "testing"

// The turn, idle-distance and idle-reserve rankings differ in what leads the
// key (turn arc, or edge distance), in the reach cut and in a flier's extra
// cell; each keeps the later of two equal keys.
func TestTargetRankingsLeadWithTheirOwnKey(t *testing.T) {
	t.Parallel()
	self := asFighter(asHero, SelfSlot, 30, 40)
	self.Facing, self.Reach = 64, 3
	south, east := asFoe(asFoeA, 30, 41), asFoe(asFoeB, 32, 40)
	w := asWorld(t, false, self, south, east)
	arc := func(ci int) int32 {
		return facingArc(w.entities[0].Facing, w.headingBetween(w.entities[0], w.entities[ci]))
	}
	if w.targetEdgeDistance(w.entities[0], w.entities[1]) >= w.targetEdgeDistance(w.entities[0], w.entities[2]) || arc(2) >= arc(1) {
		t.Fatalf("fixture: want foe 1 nearer and foe 2 better faced, got distances %d %d arcs %d %d",
			w.targetEdgeDistance(w.entities[0], w.entities[1]), w.targetEdgeDistance(w.entities[0], w.entities[2]), arc(1), arc(2))
	}
	for _, tc := range []struct {
		ranking targetRanking
		want    int
	}{{targetTurn, 2}, {targetIdleDistance, 1}, {targetIdleReserve, 1}} {
		if got := w.chooseTarget(0, []int{1, 2}, orderStandGround, tc.ranking); got != tc.want {
			t.Errorf("ranking %d chose %d, want %d", tc.ranking, got, tc.want)
		}
	}

	far := asFoe(asFoeA, 30, 46)
	w = asWorld(t, false, self, far)
	for _, tc := range []struct {
		ranking targetRanking
		want    int
	}{{targetTurn, 1}, {targetIdleDistance, -1}, {targetIdleReserve, -1}} {
		if got := w.chooseTarget(0, []int{1}, orderStandGround, tc.ranking); got != tc.want {
			t.Errorf("past reach: ranking %d chose %d, want %d", tc.ranking, got, tc.want)
		}
	}

	ground, flier := asFoe(asFoeA, 31, 41), asFoe(asFoeB, 31, 39)
	flier.Domain = DomainAir
	w = asWorld(t, false, self, ground, flier)
	for _, tc := range []struct {
		ranking targetRanking
		want    int
	}{{targetIdleDistance, 1}, {targetIdleReserve, 2}, {targetTurn, 2}} {
		if got := w.chooseTarget(0, []int{1, 2}, orderStandGround, tc.ranking); got != tc.want {
			t.Errorf("flier tie: ranking %d chose %d, want %d", tc.ranking, got, tc.want)
		}
	}
}
