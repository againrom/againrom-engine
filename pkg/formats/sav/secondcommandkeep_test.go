package sav

import "testing"

// An order reset after a cast stores the range a reset stores; a live cast's
// range and an unordered block's loaded one are kept.
func TestCommandKeepWritesTheRangeOfItsOrder(t *testing.T) {
	loaded := make([]byte, secondCreatureSpells.width)
	for i := range loaded {
		loaded[i] = byte(i + 1)
	}
	loaded[commandRange] = 9
	for name, c := range map[string]struct {
		fresh   byte
		ordered bool
		loaded  []byte
		want    byte
	}{
		"a loaded block":       {1, false, loaded, 9},
		"a live cast":          {7, true, loaded, 7},
		"a cast, then a reset": {1, true, loaded, 3},
		"a new block":          {0, false, nil, 3},
	} {
		fresh := make([]byte, secondCreatureSpells.width)
		fresh[commandRange] = c.fresh
		got := CommandKeep{Loaded: c.loaded, Ordered: c.ordered, Reach: 1, Range: 3}.write(fresh)
		if got[commandRange] != c.want {
			t.Errorf("%s: range %d, want %d", name, got[commandRange], c.want)
		}
		if reset := got[8] == 0 && got[0x60] == 0 && u32(got, 0x50) == 0; c.loaded != nil && reset != c.ordered {
			t.Errorf("%s: the order fields % x % x", name, got[8], got[0x50:0x61])
		}
	}
}
