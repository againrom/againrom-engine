package sim

import "testing"

// snWorld stands a computer unit (id asFoeA, sight 2, reach 6) alone and
// puts the party's hero four cells off, outside the sight and inside the
// reach, then lets the hero's blow stamp the remembered attacker cell.
func snWorld(t *testing.T, second bool) *World {
	t.Helper()
	hero := asFighter(asHero, SelfSlot, 30, 44)
	victim := asFoe(asFoeA, 30, 40)
	victim.ScanRange, victim.Reach = 2, 6
	w := asWorld(t, second, hero, victim)
	w.flipOnBlow(0, 1, blowDirect)
	return w
}

func snCandidates(w *World, i int) []int {
	live, _ := w.actorCandidates(i)
	return live
}

// An isolated standing unit's target scan adds the occupants of its remembered
// attacker cell to its own sight for 21 scans, then drops the cell
// (AI-983, R2-ENGINE-2190).
func TestStandingScanAddsTheRememberedAttackerCell(t *testing.T) {
	for _, second := range []bool{false, true} {
		w := snWorld(t, second)
		for scan := 1; scan <= 21; scan++ {
			if got := snCandidates(w, 1); len(got) != 1 || got[0] != 0 {
				t.Fatalf("second %v scan %d: candidates %v, want the attacker", second, scan, got)
			}
		}
		if got := snCandidates(w, 1); len(got) != 0 {
			t.Errorf("second %v: the expired cell still adds %v", second, got)
		}
	}
}

// The cell is the one stored at the blow: an attacker that has left it is not
// found through it, and a unit of a human owner takes no stamp.
func TestStandingScanFollowsTheStoredCellAndTheOwnerCondition(t *testing.T) {
	for _, second := range []bool{false, true} {
		w := snWorld(t, second)
		w.entities[0].Y = 45
		if got := snCandidates(w, 1); len(got) != 0 {
			t.Errorf("second %v: an attacker off the stored cell was found %v", second, got)
		}
		w = snWorld(t, second)
		w.entities[1].Y = 60
		w.setAttackNotice(0, attackNotice{Cell: uint16(w.entities[1].Y)<<8 | uint16(w.entities[1].X)})
		if got := snCandidates(w, 0); len(got) != 0 {
			t.Errorf("second %v: a human owner's unit took the stamp %v", second, got)
		}
	}
}

// The cell adds a candidate and never widens the reach: a unit on it beyond
// the reach is a candidate the choice then refuses.
func TestStandingScanKeepsTheReachLimit(t *testing.T) {
	for _, second := range []bool{false, true} {
		w := snWorld(t, second)
		w.entities[1].Reach = 2
		live := snCandidates(w, 1)
		if len(live) != 1 {
			t.Fatalf("second %v: candidates %v, want the attacker as a candidate", second, live)
		}
		if at := w.chooseTarget(1, live, orderStandGround, w.game.orders.idleRanking); at >= 0 {
			t.Errorf("second %v: the choice took %d beyond the reach", second, at)
		}
	}
}
