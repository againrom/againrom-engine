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
