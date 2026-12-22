package sim

import "testing"

// restoredPools steps one unit through four mana passes and returns its pools.
func restoredPools(t *testing.T, second, undying bool, hp int32) (int32, int32) {
	t.Helper()
	e := Entity{
		ID: 1, X: 3, Y: 3, HP: hp, MaxHP: 50, HealthRegenPeriod: 25,
		MaxMana: 40, ManaRegenPeriod: 25, Undying: undying,
	}
	e.SourceBinding.RuntimeID = 5
	var s *Script
	if second {
		s = secondGameScript(t, nil, nil, nil)
	}
	w, err := NewStockedSpelledWorld(1, Bounds{Width: 16, Height: 16}, ModeCanonical, Terrain{}, []Entity{e}, s, Relations{}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for w.Tick() < healthRegenCycle {
		Step(w, nil)
	}
	got := w.Entities()[0]
	return got.HP, got.Mana
}

// Nothing is restored at zero health or below, an undying unit included, and
// a unit above it gains both pools, in both games (HERO-REGEN-021,
// R2-ENGINE-1207).
func TestRestorationGateByHealth(t *testing.T) {
	t.Parallel()
	for _, second := range []bool{false, true} {
		for _, undying := range []bool{false, true} {
			for _, hp := range []int32{0, -1, -5} {
				if gotHP, gotMana := restoredPools(t, second, undying, hp); gotHP > hp || gotMana != 0 {
					t.Errorf("second %v undying %v at health %d: health %d, mana %d after 64 sub-ticks, want no gain", second, undying, hp, gotHP, gotMana)
				}
			}
			if gotHP, gotMana := restoredPools(t, second, undying, 1); gotHP != 5 || gotMana != 6 {
				t.Errorf("second %v undying %v at health 1: health %d, mana %d, want 5 and 6", second, undying, gotHP, gotMana)
			}
		}
	}
}
