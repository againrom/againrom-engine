package sim

import (
	"slices"
	"testing"
)

// wideAlly is a damaged 2 by 2 ally of the mage at (2, 2) whose anchor is
// (0, 0): its cell (1, 1) lies in ring 1 and the other three in ring 2.
func wideAlly() Entity {
	w := ownUnit(2, 0, 0, 40)
	w.TokenSize = 2
	return w
}

// The Heal list holds a wide ground unit once per footprint cell in the square
// (AI-697, R2-ENGINE-1188, R2-ENGINE-1530).
func TestComputerHealListHoldsAWideAllyOncePerCellInTheSquare(t *testing.T) {
	for _, second := range []bool{false, true} {
		t.Run(map[bool]string{false: "first game", true: "second game"}[second], func(t *testing.T) {
			w, _, _, _ := drawWorld(t, second, 60, wideAlly(), ownUnit(3, 3, 2, 40))
			got := w.areaListOrder(0, []int{1, 2}, 6, true)
			if want := []int{1, 2, 1, 1, 1}; !slices.Equal(got, want) {
				t.Fatalf("list %v, want %v", got, want)
			}
		})
	}
}

// Heal goes to the first wounded entry: the wide ally's cell (1, 1) lies in ring 1.
func TestComputerHealGoesToTheWideAllyWhoseCellComesFirst(t *testing.T) {
	for _, second := range []bool{false, true} {
		t.Run(map[bool]string{false: "first game", true: "second game"}[second], func(t *testing.T) {
			w, heal, _, _ := drawWorld(t, second, 11, wideAlly(), ownUnit(3, 3, 2, 40))
			casts := mageCasts(w, 100)
			if len(casts) != 1 || casts[0].Spell != heal || casts[0].Target != 2 {
				t.Fatalf("casts %+v, want one Heal at the wide ally", casts)
			}
		})
	}
}
