package mapload_test

import (
	"testing"

	"againrom/pkg/formats/alm"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// A record a script wrote over a map trap with the same spell and power keeps
// its whole power after a LOAD: only the map's own six bytes are capped.
func TestCapCellTailsLeavesAScriptTrapWhole(t *testing.T) {
	m := &alm.Map{Enchantments: []alm.Enchantment{{X: 20, Y: 20, SpellRaw: 2 | 170<<16,
		Elements: []alm.EnchantmentElement{{Kind: 20, Low: 20}, {Kind: 20, Low: 20}}}}}
	w, err := sim.NewWorld(1, sim.Bounds{Width: 40, Height: 40}, sim.ModeCanonical, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := mapload.CapCellTails(m, w, []sim.CellTail{
		{X: 20, Y: 20, Bytes: [6]byte{2, 170, 20, 20, 20, 20}},
		{X: 20, Y: 20, Bytes: [6]byte{2, 170, 0, 20, 0, 20}},
	})
	if !got[0].Capped || got[1].Capped {
		t.Fatalf("map trap capped %v, script trap capped %v", got[0].Capped, got[1].Capped)
	}
}
