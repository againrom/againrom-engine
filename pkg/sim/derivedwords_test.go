package sim

import "testing"

// A script's defence and absorption stand on a person until an effect derives
// him, through the byte form too; a creature keeps them (UNIT-786,
// R2-ENGINE-7100).
func TestAScriptsDefenceOnAPersonEndsAtHisNextDerive(t *testing.T) {
	eachGame(t, scriptDefenceUntilDerive)
}

func scriptDefenceUntilDerive(t *testing.T, second bool) {
	var s *Script
	if second {
		s = secondGameScript(t, nil, nil, nil)
	}
	person := Entity{ID: 1, Owner: 1, X: 5, Y: 5, TokenSize: 1, HP: 50, MaxHP: 50, Humanoid: true, Capacity: 10, Spirit: 16, Defence: 15, Absorption: 2}
	creature := Entity{ID: 2, Owner: 1, X: 9, Y: 9, TokenSize: 1, HP: 50, MaxHP: 50, Defence: 15, Absorption: 2}
	built, err := NewStockedSpelledWorld(1, Bounds{Width: 16, Height: 16}, ModeCanonical, Terrain{}, []Entity{person, creature}, s, Relations{}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, unit := range []EntityID{1, 2} {
		laNode(built, ScriptInstant{Op: ScriptInstantProperty, Unit: unit, HasUnit: true, Args: [scriptParams]int32{propertyDefence, 90}})
		laNode(built, ScriptInstant{Op: ScriptInstantProperty, Unit: unit, HasUnit: true, Args: [scriptParams]int32{propertyAbsorption, 200}})
	}
	w := cloneWorld(t, built)
	want := func(when string, i int, defence, absorption int32) {
		t.Helper()
		if e := w.entities[i]; e.Defence != defence || e.Absorption != absorption {
			t.Errorf("%s unit %d has defence %d and absorption %d, want %d and %d", when, e.ID, e.Defence, e.Absorption, defence, absorption)
		}
	}
	want("after the script", 0, 90, 200)
	want("after the script", 1, 90, 200)
	for i := range w.entities {
		w.applyEffectDelta(i, EffectAbsorption, 5)
	}
	want("under the effect", 0, 15, 7)
	want("under the effect", 1, 90, 205)
	for i := range w.entities {
		w.applyEffectDelta(i, EffectAbsorption, -5)
	}
	want("after the effect", 0, 15, 2)
	want("after the effect", 1, 90, 200)
}

// A placed Human holds the values of his map record until his first derive,
// which the first effect runs at its delivery, after its own duration is
// computed; a creature holds them for good (UNIT-321, UNIT-351, UNIT-389,
// MAGIC-482).
func TestAPlacedHumanHoldsHisMapValuesUntilHisFirstDerive(t *testing.T) {
	curse := SpellRule{ID: 20, TargetsUnit: true, SpellDuration: 10, EffectKind: EffectAbsorption, EffectMode: EffectDuration, EffectMagnitude: 5}
	heal := SpellRule{ID: 6, TargetsUnit: true, Restorative: true, DamageMin: 10, DamageMax: 10}
	hundreds, skills := [5]int32{100, 100, 100, 100, 100}, [skillSlots]int32{0, 90, 0, 0, 0, 0}
	derived := DerivedWords{Present: true, Defence: 15, Absorption: 2, Skill: [skillSlots]int32{0, 55, 20, 5, 6, 7}, Protection: [5]int32{8, 8, 8, 8, 8}}
	build := func(t *testing.T, hp int32) *World {
		t.Helper()
		human := Entity{ID: 1, Owner: 1, X: 5, Y: 5, TokenSize: 1, HP: hp, MaxHP: 50, HealthRegenPeriod: 100, Humanoid: true, Capacity: 10, Spirit: 16,
			Defence: 60, Absorption: 240, Protection: hundreds, Skill: skills, Derived: derived}
		if hp <= 0 {
			human.Decay, human.Dwell, human.Defence = DecayFallen, 40, 30
		}
		creature := Entity{ID: 2, Owner: 1, X: 9, Y: 9, TokenSize: 1, HP: 50, MaxHP: 50, HealthRegenPeriod: 100,
			Defence: 60, Absorption: 240, Protection: hundreds, Skill: skills}
		w, err := NewStockedSpelledWorld(1, Bounds{Width: 16, Height: 16}, ModeCanonical, Terrain{},
			[]Entity{human, creature}, nil, Relations{}, nil, nil, []SpellRule{heal, curse})
		if err != nil {
			t.Fatal(err)
		}
		cold := cloneWorld(t, w)
		if cold.entities[0].Derived != derived || cold.entities[1].Derived.Present {
			t.Fatalf("the byte form holds %+v and %+v", cold.entities[0].Derived, cold.entities[1].Derived)
		}
		return cold
	}
	holds := func(t *testing.T, e Entity, absorption int32) {
		t.Helper()
		if e.Derived.Present || e.Defence != derived.Defence || e.Absorption != absorption || e.Skill != derived.Skill || e.Protection != derived.Protection {
			t.Fatalf("defence %d absorption %d skill %v protection %v, still held %v; want the derived %+v with absorption %d",
				e.Defence, e.Absorption, e.Skill, e.Protection, e.Derived.Present, derived, absorption)
		}
	}
	stands := func(t *testing.T, e Entity, defence, absorption int32) {
		t.Helper()
		if e.Defence != defence || e.Absorption != absorption || e.Skill != skills || e.Protection != hundreds {
			t.Fatalf("defence %d absorption %d skill %v protection %v, want the map's", e.Defence, e.Absorption, e.Skill, e.Protection)
		}
	}
	t.Run("effect", func(t *testing.T) {
		w := build(t, 50)
		w.castAtUnit(unitNode(1, 1, curse.ID, 0, 1))
		w.castAtUnit(unitNode(1, 1, curse.ID, 0, 2))
		w.landScriptCasts(false, nil)
		holds(t, w.entities[0], derived.Absorption+5)
		stands(t, w.entities[1], 60, 245)
		// Both curses read the map's protection of 100: the floor of one tick.
		if len(w.attached) != 2 || w.attached[0].Remaining != 1 || w.attached[1].Remaining != 1 {
			t.Fatalf("effects %+v, want one tick on each", w.attached)
		}
		for range 2 {
			Step(w, nil)
		}
		if len(w.attached) != 0 {
			t.Fatalf("effects %+v after two ticks", w.attached)
		}
		holds(t, w.entities[0], derived.Absorption)
		stands(t, w.entities[1], 60, 240)
		// The next curse reads the derived 8: 160 ticks less 8 of 100.
		w.castAtUnit(unitNode(1, 1, curse.ID, 0, 1))
		w.landScriptCasts(false, nil)
		if len(w.attached) != 1 || w.attached[0].Remaining != 147 {
			t.Fatalf("second curse %+v, want 147 ticks", w.attached)
		}
	})
	t.Run("load", func(t *testing.T) {
		w := build(t, 50)
		take := func(weight int32) {
			before := w.beginLoadMutation(0)
			w.carried[0] = append(w.carried[0], StackItem(ItemInstance{Code: 1, Weight: weight, WeightPresent: true}, 1))
			w.finishLoadMutation(0, before)
		}
		take(4)
		stands(t, w.entities[0], 60, 240)
		take(40)
		holds(t, w.entities[0], derived.Absorption)
	})
	t.Run("armour", func(t *testing.T) {
		w := build(t, 50)
		w.AddArmourBlock(1, 3, 1)
		stands(t, w.entities[0], 63, 241)
		w.deriveAuthored(0)
		if e := w.entities[0]; e.Defence != derived.Defence+3 || e.Absorption != derived.Absorption+1 {
			t.Fatalf("defence %d absorption %d, want the derived ones with the armour", e.Defence, e.Absorption)
		}
	})
	t.Run("revive", func(t *testing.T) {
		w := build(t, -3)
		stands(t, w.entities[0], 30, 240)
		w.castAtUnit(unitNode(1, 1, heal.ID, 50, 1))
		w.landScriptCasts(false, nil)
		if !w.entities[0].Alive() {
			t.Fatal("Heal did not raise the body")
		}
		holds(t, w.entities[0], derived.Absorption)
	})
}

func TestLightAndDarknessDeriveOnlyInTheSecondGame(t *testing.T) {
	for _, second := range []bool{false, true} {
		for _, dark := range []bool{false, true} {
			rule := darkSightRow(second, dark)
			hero := darkSightHero(2)
			hero.Defence, hero.Absorption = 15, 2
			w := darkSightWorld(t, second, rule, hero)
			write := func() {
				laNode(w, ScriptInstant{Op: ScriptInstantProperty, Unit: 2, HasUnit: true, Args: [scriptParams]int32{propertyDefence, 90}})
				laNode(w, ScriptInstant{Op: ScriptInstantProperty, Unit: 2, HasUnit: true, Args: [scriptParams]int32{propertyAbsorption, 200}})
			}
			check := func(at string) {
				t.Helper()
				d, a := int32(90), int32(200)
				if second {
					d, a = 15, 2
				}
				if e := laEnt(t, w, 2); e.Defence != d || e.Absorption != a {
					t.Fatalf("second %v dark %v %s: defence %d absorption %d, want %d and %d", second, dark, at, e.Defence, e.Absorption, d, a)
				}
			}
			write()
			if !w.attachEffect(2, 1, rule, EffectScanRange, -2, 16, EffectDuration) {
				t.Fatal("effect refused")
			}
			check("start")
			write()
			if !w.removeAttachedAt(0) {
				t.Fatal("removal refused")
			}
			check("end")
			w.entities[1].ActorLoad = ActorLoad{Present: true, ContainerPresent: true, Source: SourceActor{Class: 2, Sight: 6 << 8}}
			w.entities[1].Capacity = 100
			calls := 0
			w.BindSourceDerive(func(s SourceActor, _ int32, _ Rules) (SourceActor, error) { calls++; return s, nil })
			for i := 0; i < 2; i++ {
				if !w.attachEffect(2, 1, rule, EffectScanRange, -2, 16, EffectDuration) {
					t.Fatal("source effect refused")
				}
				if !second && dark && w.entities[1].ScanRange != 4 {
					t.Fatalf("darkness left sight %d", w.entities[1].ScanRange)
				}
			}
			if !w.removeAttachedAt(0) || (calls != 0) != second || w.entities[1].ScanRange != 6 {
				t.Fatalf("second %v dark %v: source derive calls %d, sight %d", second, dark, calls, w.entities[1].ScanRange)
			}
		}
	}
}
