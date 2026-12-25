package ui

import "testing"

// A held key changes the pointer of a cast chosen in the book and leaves a
// key-armed cast as it is (AI-CURSOR-229).
func TestHeldKeyLeavesAKeyArmedCast(t *testing.T) {
	a, v := castCursorApp(t)
	pressPanelKey(t, a, "space")
	chooseSpell(t, v, castArea)
	x, y := cellPoint(v, castCells.ground[0], castCells.ground[1])
	for _, held := range []struct {
		key                string
		ctrl, alt, shift   bool
		bookChosen, armKey string
	}{
		{"ctrl", true, false, false, "swarm", "cast"},
		{"alt", false, true, false, "move", "cast"},
		{"shift", false, false, true, "select", "cast"},
	} {
		v.armBookSpell()
		v.ctrlLatch, v.altLatch, v.shiftLatch = held.ctrl, held.alt, held.shift
		if got := v.gestureCursorAt(x, y); got != held.bookChosen {
			t.Fatalf("%s over a book-chosen cast: %q, want %q", held.key, got, held.bookChosen)
		}
		v.armCast()
		if got := v.gestureCursorAt(x, y); got != held.armKey {
			t.Fatalf("%s over a key-armed cast: %q, want %q", held.key, got, held.armKey)
		}
	}
}
