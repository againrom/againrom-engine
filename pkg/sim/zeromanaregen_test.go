package sim

import "testing"

// A unit with mana regeneration 0 has no pool and the mana pass leaves it and
// its hundredths alone (R2-ENGINE-2006).
func TestSecondGameZeroManaRegenerationUnitKeepsNoPool(t *testing.T) {
	w, _, _, _ := drawWorld(t, true, 60, ownUnit(2, 3, 2, 100))
	e := w.entities[1]
	if e.MaxMana != 0 || e.Mana != 0 || e.ManaRegenPeriod != 0 {
		t.Fatalf("fixture holds mana %d/%d period %d, want a zero pool", e.Mana, e.MaxMana, e.ManaRegenPeriod)
	}
	for range 64 {
		Step(w, nil)
	}
	if e := w.entities[1]; e.Mana != 0 || e.MaxMana != 0 || e.ManaHundredths != 0 {
		t.Fatalf("pool %d/%d with %d hundredths, want 0/0 with none", e.Mana, e.MaxMana, e.ManaHundredths)
	}
}

// A unit whose mana regeneration period is 0 keeps its mana below the maximum
// in either game and on the source-current profile: the pass skips the mana
// arm rather than dividing by the period (DIV-6536).
func TestZeroManaRegenerationPeriodSkipsManaAndKeepsPool(t *testing.T) {
	for _, tc := range []struct {
		name   string
		second bool
	}{
		{"first game", false},
		{"second game", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			subject := ownUnit(2, 3, 2, 100)
			subject.Mana, subject.MaxMana, subject.ManaRegenPeriod = 10, 100, 0
			w, _, _, _ := drawWorld(t, tc.second, 60, subject)
			for range 512 {
				Step(w, nil)
			}
			e := occEntity(t, w, 2)
			if e.Mana != 10 || e.ManaHundredths != 0 || e.MaxMana != 100 || e.ManaRegenPeriod != 0 {
				t.Fatalf("mana %d/%d with %d hundredths and period %d, want 10/100 with none",
					e.Mana, e.MaxMana, e.ManaHundredths, e.ManaRegenPeriod)
			}
		})
	}
	t.Run("source-current profile", func(t *testing.T) {
		w := rgWorld(t, Entity{ID: 1, X: 1, Y: 1, HP: 20, MaxHP: 100, HealthRegenPeriod: 100,
			Mana: 10, MaxMana: 100, ManaRegenPeriod: 0, CurrentProfileBasis: ProfileOriginalCurrent})
		for range 512 {
			Step(w, nil)
		}
		e := occEntity(t, w, 1)
		if e.Mana != 10 || e.ManaHundredths != 0 || e.MaxMana != 100 || e.ManaRegenPeriod != 0 {
			t.Fatalf("mana %d/%d with %d hundredths and period %d, want 10/100 with none",
				e.Mana, e.MaxMana, e.ManaHundredths, e.ManaRegenPeriod)
		}
	})
}
