package sim

import "testing"

// TestHeldWeaponSpellSurvivesWeaponChangeMidCast keeps a begun staff cast on
// its old spell after an equipment command swaps in a spell-less weapon, and
// carries the held pair through the World byte form mid-cast (ANIM-775).
func TestHeldWeaponSpellSurvivesWeaponChangeMidCast(t *testing.T) {
	rule := wpnRule(6, 6, 5) // id 1: 12 damage at power 30
	caster := wpnCaster(1, 0, 0, 0, 0, 4, 2)
	caster.DamageBase, caster.AlwaysHits = 900, true
	victim := spEnt(2, 1, 0)
	staff := sourceEquipmentWeapon(0x0102, 2, 5, 7, 6, 1)
	staff.Effects = staffEffects(1, 30)
	staff.SourceEquipment.Spell = SourceItemSpell{Present: true, ID: 1, Range: 5, ManaCost: 5}
	sword := sourceEquipmentWeapon(0x0103, 3, 4, 5, 1, 1)
	w, err := NewStockedSpelledWorld(7, Bounds{Width: 16, Height: 16}, ModeCanonical, Terrain{},
		[]Entity{caster, victim}, nil, Relations{}, nil,
		[]Stock{{ID: 1, ItemInstances: []ItemInstance{sword}, EquippedItems: [EquipSlots]ItemInstance{0: staff}}},
		[]SpellRule{rule})
	if err != nil {
		t.Fatal(err)
	}
	if e := spAt(t, w, 1); e.WeaponSpell != 1 || e.WeaponSpellLevel != 30 || e.WeaponSpellSource != WeaponSpellItem {
		t.Fatalf("fixture weapon spell = %d/%d source %d, want 1/30 Item", e.WeaponSpell, e.WeaponSpellLevel, e.WeaponSpellSource)
	}

	stepRead(w, []Command{cbOrder(1, 2)})
	if e := spAt(t, w, 1); e.AttackPhase != AttackCasting || e.AttackCountdown == 0 {
		t.Fatalf("fixture attack cycle = %v/%d, want a begun AttackCasting", e.AttackPhase, e.AttackCountdown)
	}
	Step(w, []Command{{Kind: KindEquip, Entity: 1, X: 0, Y: 1}})
	if e := spAt(t, w, 1); e.AttackPhase != AttackCasting || e.WeaponSpell != 0 || e.WeaponSpellLevel != 0 ||
		e.HeldCastSpell != 1 || e.HeldCastLevel != 30 {
		t.Fatalf("after the weapon swap: phase %v, worn %d/%d, held %d/%d; want AttackCasting, worn none, held 1/30",
			e.AttackPhase, e.WeaponSpell, e.WeaponSpellLevel, e.HeldCastSpell, e.HeldCastLevel)
	}

	form, err := w.MarshalBinary()
	if err != nil {
		t.Fatalf("MarshalBinary mid-cast: %v", err)
	}
	if form[0] != heldCastFormVersion {
		t.Fatalf("mid-cast form version = %d, want %d", form[0], heldCastFormVersion)
	}
	var cold World
	if err := cold.UnmarshalBinary(form); err != nil {
		t.Fatalf("mid-cast round trip: %v", err)
	}
	if cold.Hash() != w.Hash() || spAt(t, &cold, 1).HeldCastSpell != 1 || spAt(t, &cold, 1).HeldCastLevel != 30 {
		t.Fatal("mid-cast round trip lost the held spell pair or the digest")
	}

	for tick := 0; tick < 8 && spAt(t, w, 1).AttackPhase == AttackCasting; tick++ {
		Step(w, nil)
		Step(&cold, nil)
		if w.Hash() != cold.Hash() {
			t.Fatalf("loaded world diverged at tick %d", tick)
		}
	}
	for name, world := range map[string]*World{"live": w, "loaded": &cold} {
		if hp := spAt(t, world, 2).HP; hp != 100-12 {
			t.Errorf("%s: victim HP = %d, want %d — the old spell's 12, not the 900 melee blow",
				name, hp, 100-12)
		}
		if e := spAt(t, world, 1); e.AttackPhase != AttackRelaxing {
			t.Errorf("%s: phase after release = %v, want AttackRelaxing", name, e.AttackPhase)
		}
	}
}
