package sim

import "testing"

// A cast at a fallen body acts until the teardown, at health -10 and below
// too, in both games (MAGIC-872, R2-ENGINE-3819).
func TestASpellActsOnABodyUntilItsTeardown(t *testing.T) {
	damage := SpellRule{ID: 13, School: 1, TargetsUnit: true, Damaging: true, DamageMin: 5, DamageMax: 5}
	buff := SpellRule{ID: 5, Defensive: true, TargetsUnit: true, SpellDuration: 30, EffectKind: EffectProtectionFire, EffectMode: EffectDuration, EffectMagnitude: 5}
	heal := SpellRule{ID: 6, TargetsUnit: true, Restorative: true, DamageMin: 10, DamageMax: 10}
	for _, tc := range []struct {
		name                     string
		second                   bool
		hp                       int32
		torn                     bool
		wantHit, wantBuff, raise bool
	}{
		{"first game, fallen", false, -3, false, true, true, true},
		{"first game, below -10 in its fall", false, -20, false, true, true, false},
		{"first game, torn down", false, -20, true, false, false, false},
		{"second game, fallen", true, -3, false, true, true, true},
		{"second game, below -10 in its fall", true, -20, false, true, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var script *Script
			if tc.second {
				script = &Script{dialect: ScriptROM2}
			}
			land := func(rule SpellRule) (*World, Entity) {
				body := Entity{ID: 2, Owner: 1, X: 5, Y: 5, TokenSize: 1, HP: tc.hp, MaxHP: 50, HealthRegenPeriod: 100, Decay: DecayFallen, Dwell: 40}
				if tc.torn {
					body.Decay, body.Dwell, body.CorpseDecayed = DecayBones, 0, true
				}
				w, err := NewStockedSpelledWorld(1, Bounds{Width: 16, Height: 16}, ModeCanonical, Terrain{},
					[]Entity{body}, script, Relations{}, nil, nil, []SpellRule{damage, buff, heal})
				if err != nil {
					t.Fatal(err)
				}
				w.castAtUnit(unitNode(1, 1, rule.ID, 50, 2))
				raw, err := w.MarshalBinary()
				if err != nil {
					t.Fatal(err)
				}
				var cold World
				if err := cold.UnmarshalBinary(raw); err != nil {
					t.Fatal(err)
				}
				if cold.Hash() != w.Hash() || len(cold.casts) != len(w.casts) {
					t.Fatalf("spell %d: the pending cast at the body did not survive a byte form", rule.ID)
				}
				landPendingCasts(&cold)
				e, _ := cold.Entity(2)
				return &cold, e
			}
			if _, e := land(damage); (e.HP < tc.hp) != tc.wantHit {
				t.Errorf("damage left health %d of %d, want a hit %v", e.HP, tc.hp, tc.wantHit)
			}
			if _, e := land(heal); (e.HP > tc.hp) != tc.raise {
				t.Errorf("Heal left health %d of %d, want a rise %v", e.HP, tc.hp, tc.raise)
			}
			w, _ := land(buff)
			if got := len(w.attached) == 1; got != tc.wantBuff {
				t.Fatalf("the lasting effect attached = %v, want %v", got, tc.wantBuff)
			}
			if tc.wantBuff && tc.hp < decayBonesHP {
				w.castAtUnit(unitNode(1, 1, damage.ID, 50, 2))
				// The pass that ends the dwell only leaves; the next tears down.
				w.entities[0].Dwell = 1
				w.runDecayPass(sessionDecayWalk, decayClock{})
				w.runDecayPass(sessionDecayWalk, decayClock{})
				if len(w.attached) != 0 || len(w.casts) != 0 {
					t.Errorf("the teardown left %d effects and %d casts at the body", len(w.attached), len(w.casts))
				}
			}
		})
	}
}

// A Fire Sacrifice no actor casts has the pair of a caster with 30 health and
// no mana: 30 to 30 + power in the first game (MAGIC-873).
func TestFireSacrificeWithoutAnActorTakesThirtyHealth(t *testing.T) {
	rule := SpellRule{ID: 4, Area: true, Distribution: distributionStaged, School: 1, Damaging: true, DamageMin: 1, DamageMax: 1}
	for _, tc := range []struct {
		second   bool
		min, max int32
	}{{false, 30, 130}, {true, 1, 1}} {
		var script *Script
		if tc.second {
			script = &Script{dialect: ScriptROM2}
		}
		w := structureAreaWorld(t, nil, spEnt(1, 1, 1))
		if tc.second {
			w.game = newGameProfile(script.dialect)
		}
		w.spells = []SpellRule{rule}
		w.casts = []scriptCast{{FromX: 1, FromY: 1, ToX: 16, ToY: 16, Spell: 4, Power: 100}}
		landPendingCasts(w)
		if len(w.effects) != 1 {
			t.Fatalf("second=%v: %d areas, want one", tc.second, len(w.effects))
		}
		e := w.effects[0]
		if !tc.second && (e.DamageMin != tc.min || e.DamageMax != tc.max) || tc.second && (e.DamageMin != 0 || e.DamageMax != 0) {
			t.Errorf("second=%v: pair %d to %d", tc.second, e.DamageMin, e.DamageMax)
		}
		if w.entities[0].HP != 100 {
			t.Errorf("an actor paid for the cast: %d", w.entities[0].HP)
		}
	}
}
