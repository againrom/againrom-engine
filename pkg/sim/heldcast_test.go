package sim

import "testing"

// TestAStaffSwingCastsByTheStaffWornAtItsRelease changes the staff in the
// wind-up. The rays of Prismatic Spray leave as the swing begins and its release
// casts none, so Spray to another staff gives both spells and the reverse
// neither (ANIM-789). A pair an older save holds loads and changes nothing.
func TestAStaffSwingCastsByTheStaffWornAtItsRelease(t *testing.T) {
	bolt := wpnRule(6, 6, 5) // id 1: 12 damage at power 30
	spray := SpellRule{ID: PrismaticSpellID, Damaging: true, TargetsUnit: true, DamageMin: 5, DamageMax: 5,
		MaxRange: 5, School: 3, Delivery: 2, EffectSpeed: 40}
	staff := func(code uint16, spell uint32) ItemInstance {
		s := sourceEquipmentWeapon(code, 2, 5, 7, 6, 1)
		s.Effects = staffEffects(spell, 30)
		s.SourceEquipment.Spell = SourceItemSpell{Present: true, ID: uint8(spell), Range: 5, ManaCost: 5}
		return s
	}
	for _, tc := range []struct {
		name       string
		worn, next uint32
		rays, hp   int32
	}{
		{"spray to bolt casts both", uint32(spray.ID), 1, 1, 100 - 12},
		{"bolt to spray casts neither", 1, uint32(spray.ID), 0, 100},
	} {
		t.Run(tc.name, func(t *testing.T) {
			caster := wpnCaster(1, 0, 0, 0, 0, 4, 2)
			w, err := NewStockedSpelledWorld(7, Bounds{Width: 16, Height: 16}, ModeCanonical, Terrain{},
				[]Entity{caster, spEnt(2, 1, 0)}, nil, Relations{}, nil,
				[]Stock{{ID: 1, ItemInstances: []ItemInstance{staff(0x0103, tc.next)}, EquippedItems: [EquipSlots]ItemInstance{0: staff(0x0102, tc.worn)}}},
				[]SpellRule{bolt, spray})
			if err != nil {
				t.Fatal(err)
			}
			stepRead(w, []Command{cbOrder(1, 2)})
			if e := spAt(t, w, 1); e.AttackPhase != AttackCasting || uint32(e.WeaponSpell) != tc.worn || w.PendingSpellDeliveries() != int(tc.rays) {
				t.Fatalf("begun swing: phase %v, spell %d, %d rays; want AttackCasting, %d, %d",
					e.AttackPhase, e.WeaponSpell, w.PendingSpellDeliveries(), tc.worn, tc.rays)
			}
			Step(w, []Command{Equip(1, 0, 1)})
			if e := spAt(t, w, 1); e.AttackPhase != AttackCasting || uint32(e.WeaponSpell) != tc.next || e.HeldCastSpell != 0 {
				t.Fatalf("after the change: phase %v, worn %d, held %d", e.AttackPhase, e.WeaponSpell, e.HeldCastSpell)
			}

			w.entities[0].HeldCastSpell, w.entities[0].HeldCastLevel = uint16(tc.worn), 30
			form, err := w.MarshalBinary()
			if err != nil {
				t.Fatal(err)
			}
			var cold World
			if err := cold.UnmarshalBinary(form); err != nil || form[0] != heldCastFormVersion || cold.Hash() != w.Hash() {
				t.Fatalf("the form %d of a held pair loads with %v", form[0], err)
			}
			for tick := 0; tick < 8 && spAt(t, &cold, 1).AttackPhase == AttackCasting; tick++ {
				Step(&cold, nil)
			}
			if e := spAt(t, &cold, 1); e.AttackPhase != AttackRelaxing || e.HeldCastSpell != 0 {
				t.Fatalf("after the release: phase %v, held %d; want AttackRelaxing and none", e.AttackPhase, e.HeldCastSpell)
			}
			if hp, rays := spAt(t, &cold, 2).HP, cold.PendingSpellDeliveries(); hp != tc.hp || rays != int(tc.rays) {
				t.Errorf("at the release: victim HP %d and %d rays, want %d and %d", hp, rays, tc.hp, tc.rays)
			}
		})
	}
}
