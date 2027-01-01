package sim

import "testing"

// A Drain Life roll that takes no health leaves its arm before the blow hook:
// no remembered attacker cell and no relation change (AI-826 for the first
// game, R2-ENGINE-1892 for the second). A roll that takes health runs the
// hook in the second game alone (AI-1915).
func TestDrainLifeThatTakesNoHealthRunsNoBlowHook(t *testing.T) {
	for _, tc := range []struct {
		name    string
		second  bool
		none    SpellRule
		noneRes int32
		noneHP  int32
		control SpellRule
	}{
		// The first game's roll does not wrap and asks no resistance
		// (DIV-3002), so the cap at health+10 is what cuts it to nothing, on a
		// victim the spell still reaches there.
		{"first game", false, SpellRule{ID: 11, School: 5, DamageMin: 40, DamageMax: 60, TargetsUnit: true}, 0, -10,
			SpellRule{ID: 11, School: 5, DamageMin: 40, DamageMax: 60, TargetsUnit: true}},
		// The second game's roll is cut to nothing by a full Astral resistance.
		{"second game", true, secondRow(SpellRule{ID: 26, School: 5, DamageMin: 40, DamageMax: 60, TargetsUnit: true}), 100, 100,
			secondRow(SpellRule{ID: 26, School: 5, DamageMin: 40, DamageMax: 60, TargetsUnit: true})},
	} {
		build := func(astral int32, rule SpellRule) *World {
			caster, victim := spEnt(1, 3, 3), spEnt(2, 4, 3)
			caster.Owner, victim.Owner = 1, 2
			victim.Protection[4] = astral
			if tc.second {
				return spSecondWorld(t, 9, []SpellRule{rule}, caster, victim)
			}
			return spWorld(t, 9, []SpellRule{rule}, caster, victim)
		}
		w := build(tc.noneRes, tc.none)
		w.entities[1].HP, w.entities[1].Undying = tc.noneHP, tc.noneHP < 0
		forward, backward := w.relations.Byte(1, 2), w.relations.Byte(2, 1)
		if !w.ordinaryEffectPayload(0, 1, tc.none, 0) {
			t.Fatalf("%s: Drain Life did not land", tc.name)
		}
		if got := w.entities[1].HP; got != tc.noneHP {
			t.Fatalf("%s: victim health %d, want %d (a roll that takes none)", tc.name, got, tc.noneHP)
		}
		if n := w.attackNoticeAt(1); n.Cell != 0 {
			t.Errorf("%s: remembered attacker cell %#x, want none", tc.name, n.Cell)
		}
		if w.relations.Byte(1, 2) != forward || w.relations.Byte(2, 1) != backward {
			t.Errorf("%s: relation bytes %#x %#x, want %#x %#x unchanged", tc.name,
				w.relations.Byte(1, 2), w.relations.Byte(2, 1), forward, backward)
		}
		if w.entities[1].HasKillCredit {
			t.Errorf("%s: killer written by a roll that took no health", tc.name)
		}

		open := build(0, tc.control)
		if !open.ordinaryEffectPayload(0, 1, tc.control, 0) || open.entities[1].HP >= 100 {
			t.Fatalf("%s: control Drain Life took no health", tc.name)
		}
		want := uint16(0)
		if tc.second {
			want = 0x0303
		}
		if n := open.attackNoticeAt(1); n.Cell != want {
			t.Errorf("%s: control remembered cell %#x, want %#x", tc.name, n.Cell, want)
		}
		turned := open.relations.Byte(1, 2) != forward || open.relations.Byte(2, 1) != backward
		if turned != tc.second {
			t.Errorf("%s: control relation turned %v, want %v", tc.name, turned, tc.second)
		}
		if open.entities[1].HasKillCredit != tc.second {
			t.Errorf("%s: control kill credit %v, want %v", tc.name, open.entities[1].HasKillCredit, tc.second)
		}
	}
}
