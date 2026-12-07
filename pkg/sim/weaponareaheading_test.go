package sim

import "testing"

// A weapon-borne release of an area row takes its direction from the sector
// of the caster's cell to the struck cell, not from the releaser's facing
// (MAGIC-571), in the first game as in the second.
func TestWeaponBorneAreaDirectionIsTheCellSectorNotTheFacing(t *testing.T) {
	for _, second := range []bool{false, true} {
		w, err := NewSpelledWorld(0x1001, Bounds{Width: 40, Height: 40}, ModeCanonical, nil,
			[]Entity{effectMage(1, 20, 20, 1<<9), spEnt(2, 22, 21)}, nil, []SpellRule{acidStreamRule()})
		if err != nil {
			t.Fatalf("NewSpelledWorld: %v", err)
		}
		if second {
			w.rom2, w.game = &rom2ScriptState{}, newGameProfile(ScriptROM2)
		}
		w.entities[0].Facing = facingOfDir(0)
		if !w.weaponSpellApply(0, 1, acidStreamRule(), 10, nil) {
			t.Fatalf("second=%v: release refused", second)
		}
		if got := w.effects[len(w.effects)-1].Direction; got != 3 {
			t.Errorf("second=%v: direction %d, want 3", second, got)
		}
	}
}
