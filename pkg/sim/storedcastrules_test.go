package sim

import "testing"

// Four rules of a cast hold whichever way it comes: from a LOAD, a scroll or
// a weapon as from the book.
func TestStoredScrollAndWeaponCastsKeepTheRulesOfADirectCast(t *testing.T) {
	timed := SpellRule{ID: 17, Radius: 1, TargetsUnit: true, EffectKind: EffectScanRange, EffectMode: EffectDuration, EffectDuration: 64}
	payload := SavedEffect{Class: "Effect", E0C: 17, E3C: 19, E3D: 1, E40: 1 | 64<<16}
	world := func(t *testing.T, second bool, rule SpellRule) *World {
		a, b, c := effectMage(1, 2, 2, 0), spEnt(2, 6, 6), spEnt(3, 7, 6)
		b.Owner, c.Owner, b.ScanRange = 7, 7, 8
		w := spWorld(t, 1, []SpellRule{rule}, a, b, c)
		setTestGame(w, second)
		return w
	}
	for _, tc := range []struct {
		name string
		run  func(t *testing.T, second bool)
	}{
		{"a stored area credits its caster", func(t *testing.T, second bool) {
			area := timed
			area.Area = true
			w := world(t, second, area)
			for _, known := range []bool{false, true} {
				w.applyAreaCells(cellEffect{Key: cellKey(6, 6), Spell: 17, Mode: areaModeRing, Caster: 1, HasCaster: known,
					Current: &CurrentAreaPayload{Payload: payload}}, area, []uint16{cellKey(6, 6)})
				// Row 17 is Darkness, which in the second game stores no credit
				// (R2-ENGINE-985).
				want := known && !second
				if e := w.entities[1]; e.HasKillCredit != want || want && (e.KillCreditSource != 1 || e.KillCreditSpell != 17) {
					t.Errorf("caster known %v: the kill goes to %d/%v spell %d", known, e.KillCreditSource, e.HasKillCredit, e.KillCreditSpell)
				}
			}
		}},
		{"a scroll to a cell asks the rune", func(t *testing.T, second bool) {
			if !second {
				return // the first game has no rune
			}
			teleport := SpellRule{ID: 26, Arm: 26, MaxRange: 8}
			for _, unit := range []int{0, 1} {
				w := world(t, second, teleport)
				carrier := w.entities[unit].Owner
				w.build = BuildRules{SessionRounds: true, SessionMap: true, GameType: GameTeamplay, FlagScore: 5,
					StartCells: [2]CellPoint{{X: 2, Y: 2}, {X: 12, Y: 12}}}
				w.score.Runes[1] = runeState{Laid: true, Held: true, Carrier: carrier}
				if !w.hasRunes() {
					t.Fatal("fixture: no runes")
				}
				w.releaseScroll(0, ScrollCast{Caster: 1, AtCell: true, X: 9, Y: 9}, teleport, 30, nil)
				if moved := w.entities[0].X == 9; moved != (unit != 0) {
					t.Errorf("rune with the player of unit %d: the reader moved %v", unit+1, moved)
				}
			}
		}},
		{"a weapon lays the area of a changed row 14", func(t *testing.T, second bool) {
			area := SpellRule{ID: 14, Arm: 14, Area: true, Radius: 1, Damaging: true, TargetsUnit: true, DamageMin: 10, DamageMax: 10, MaxRange: 8}
			w := world(t, second, area)
			w.entities[2].Owner = w.entities[0].Owner
			if !w.weaponSpellApply(0, 1, area, 30, nil) || w.entities[1].HP == 100 || w.entities[2].HP == 100 {
				t.Errorf("the struck unit has %d and his neighbour, whom no ray takes, %d", w.entities[1].HP, w.entities[2].HP)
			}
		}},
		{"a stored point marks a target with no owner", func(t *testing.T, second bool) {
			w := world(t, second, timed)
			w.entities[1].Owner = 0
			w.applyFrozenPoint(0, 1, timed, &payload, 0)
			if e := w.entities[1]; e.SpellFX == 0 || e.SpellFXSpell != 17 || len(w.attached) != 0 {
				t.Errorf("mark %d of spell %d and effects %v, want the mark alone", e.SpellFX, e.SpellFXSpell, w.attached)
			}
		}},
	} {
		for _, second := range []bool{false, true} {
			t.Run(tc.name, func(t *testing.T) { tc.run(t, second) })
		}
	}
}
