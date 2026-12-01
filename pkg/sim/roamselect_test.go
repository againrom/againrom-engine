package sim

import "testing"

// Selecting the second game's patrol programme sets the group's point to the
// first member's cell and its tick counter to zero (R2-ENGINE-2192,
// R2-ENGINE-1726). The first game's command leaves the counter as it was.
func TestSelectingTheRoamProgrammeZeroesTheSecondGamesCounter(t *testing.T) {
	for _, second := range []bool{false, true} {
		m := asFoe(asFoeA, 20, 20)
		m.Group = 10
		w := asWorld(t, second, asFighter(asHero, SelfSlot, 5, 5), m)
		g := regFind(w, asSide, 10)
		if g == nil {
			t.Fatalf("second %v: no registry group", second)
		}
		g.AI[0x15] = 40
		w.cmdGroupRoam(10)
		want := uint8(40)
		if second {
			want = 0
		}
		if g.AI[0x20] != orderRoam || g.AI[10] != 20 || g.AI[11] != 20 || g.AI[0x15] != want {
			t.Errorf("second %v: programme %d point (%d,%d) counter %d, want 17 (20,20) %d",
				second, g.AI[0x20], g.AI[10], g.AI[11], g.AI[0x15], want)
		}
	}
}
