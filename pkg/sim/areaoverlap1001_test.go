package sim

import "testing"

// TestAreaEffectHitsTheSlotHolderOfAContestedCell: a 2x2 actor at (6,6) covers
// (7,7), where a 1x1 actor stands, a state only a file can hold. The cell's
// ground slot holds one actor (TERR-CELLREC-146), the first to enter
// (MOVE-088), so every mode reaches the 2x2 actor alone. Fire Ball (rule 2)
// takes its own arm of applyAreaCells. Where the World keeps the slot table,
// the slot's own holder is hit.
func TestAreaEffectHitsTheSlotHolderOfAContestedCell(t *testing.T) {
	for _, tc := range []struct {
		name  string
		spell uint16
		mode  uint8
		slot  bool
	}{
		{"blast", 1, areaModeBlast, false},
		{"ring", 1, areaModeRing, false},
		{"cloud", 1, areaModeCloud, false},
		{"fire ball", 2, areaModeBlast, false},
		{"held slot", 1, areaModeBlast, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rule := SpellRule{ID: tc.spell, DamageMin: 10, DamageMax: 10, Damaging: true, TargetsUnit: true}
			big := Entity{ID: 1, X: 6, Y: 6, HP: 100, MaxHP: 100, TokenSize: 2}
			small := Entity{ID: 2, X: 7, Y: 7, HP: 100, MaxHP: 100, TokenSize: 1}
			w := mustWorld(t, 0x1001, Bounds{Width: 40, Height: 40}, []Entity{big, small})
			if tc.slot {
				w.cellRecords = []SavedActorCell{{Cell: cellKey(7, 7), Ground: SavedActorSlot{Entity: 2, Bound: true}}}
			}

			w.applyAreaCells(cellEffect{Spell: tc.spell, Power: 30, Mode: tc.mode}, rule, []uint16{cellKey(7, 7)})

			if hit := w.entities[0].HP < 100; hit == tc.slot {
				t.Errorf("the 2x2 actor's health is %d, hit %v", w.entities[0].HP, hit)
			}
			if hit := w.entities[1].HP < 100; hit != tc.slot {
				t.Errorf("the 1x1 actor's health is %d, hit %v", w.entities[1].HP, hit)
			}
		})
	}
}

// The same production path that used to create the overlap now refuses it
// before mana, recovery or position changes.
func TestTeleportDoesNotCreateAnOccupiedCellOverlap(t *testing.T) {
	caster := effectMage(1, 1, 1, 1<<26)
	other := Entity{ID: 2, X: 5, Y: 5, HP: 100, MaxHP: 100, TokenSize: 1}
	teleport := SpellRule{ID: 26, ManaCost: 20, School: 5, MaxRange: 16}
	w := hlWorld(t, 0x1003, Relations{}, []SpellRule{teleport}, caster, other)

	before := spAt(t, w, 1)
	spRunCast(w, Command{Kind: KindCastAt, Entity: 1, X: 5, Y: 5, Spell: 26})
	after := spAt(t, w, 1)
	if after.X != before.X || after.Y != before.Y || after.Mana != before.Mana-20 || after.CastWait == 0 {
		t.Fatalf("occupied Teleport changed caster from (%d,%d), mana %d to (%d,%d), mana %d, recovery %d",
			before.X, before.Y, before.Mana, after.X, after.Y, after.Mana, after.CastWait)
	}
}
