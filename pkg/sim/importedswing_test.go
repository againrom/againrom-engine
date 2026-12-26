package sim

import "testing"

func TestLoadedStaffSwingReleasesSprayOnce(t *testing.T) {
	spray := SpellRule{ID: PrismaticSpellID, Damaging: true, TargetsUnit: true, DamageMin: 5, DamageMax: 5,
		MaxRange: 5, School: 3, Delivery: 2, EffectSpeed: 40}
	for _, tc := range []struct {
		name            string
		atStart, marked bool
	}{
		{"older swing", false, false},
		{"ray in flight before the marker", true, false},
		{"current swing", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			weapon := spray.ID
			if !tc.atStart {
				weapon = 1
			}
			w := spWorld(t, 7, []SpellRule{wpnRule(6, 6, 5), spray},
				wpnCaster(1, 0, 0, weapon, 30, 4, 2), spEnt(2, 1, 0))
			stepRead(w, []Command{cbOrder(1, 2)})
			a := actionCopy(t, w.Actions())
			c := a.Actors[0].Current
			if a.Actors[0].AttackPhase != AttackCasting || c.SprayAtStart != tc.atStart || (w.PendingSpellDeliveries() > 0) != tc.atStart {
				t.Fatal("wrong swing at save")
			}
			c.WeaponSpell, c.SprayAtStart = spray.ID, tc.marked
			if err := w.RestoreActions(a, nil); err != nil {
				t.Fatal(err)
			}
			w = restoreActionCut(t, w)
			for i := 0; i < 8 && spAt(t, w, 1).AttackPhase == AttackCasting; i++ {
				Step(w, nil)
			}
			if e := spAt(t, w, 1); e.AttackPhase != AttackRelaxing || e.HeldCastSpell != 0 || w.PendingSpellDeliveries() != 1 {
				t.Fatalf("phase %d, held %d, rays %d", e.AttackPhase, e.HeldCastSpell, w.PendingSpellDeliveries())
			}
		})
	}
}
