package sim

import "testing"

// castRecoveryWant is the expected count from the claims' expression: the
// relax, the draw the world's generator will give next, the weapon term and
// the Complication a book cast adds.
func castRecoveryWant(w *World, relax, term, complication int64) (draw, sum int64) {
	probe := w.rng
	draw = int64(probe.uniform(relaxJitter))
	return draw, relax + draw + term + complication
}

// The recovery count is stored in a byte, and a byte of 0 counts 256 steps,
// whatever the cast spends, in both games (HERO-196, R2-ENGINE-1261,
// R2-ENGINE-3040).
func TestCastRecoveryCountPerSource(t *testing.T) {
	const complication = 20
	rule := SpellRule{ID: 1, Complication: complication}
	for _, tc := range []struct {
		name  string
		relax int32
		src   castOrigin
	}{
		{"book", 4, originBook}, {"staff", 4, originStaff}, {"scroll", 4, originScroll},
		{"book over a byte", 250, originBook}, {"staff over a byte", 254, originStaff}, {"scroll over a byte", 252, originScroll},
		// A relax of -1 asks for the relax that brings the low byte to 0.
		{"book whose low byte is 0", -1, originBook}, {"staff whose low byte is 0", -1, originStaff},
	} {
		for _, second := range []bool{false, true} {
			e := spEnt(1, 3, 3)
			e.Humanoid, e.Reaction, e.AttackRelax = true, 30, tc.relax
			w := spWorld(t, 7, []SpellRule{rule}, e)
			cadenceEquipWeightedWeapon(t, w, 1, 24)
			if second {
				w.rom2, w.game = &rom2ScriptState{}, newGameProfile(ScriptROM2)
			}
			var comp int64
			if tc.src == originBook {
				comp = complication
			}
			relax := tc.relax
			if relax < 0 {
				draw, _ := castRecoveryWant(w, 0, 2, comp)
				relax = int32(256 - draw - 2 - comp)
				w.entities[0].AttackRelax = relax
			}
			_, sum := castRecoveryWant(w, int64(relax), 2, comp)
			want := sum & 0xff
			if want == 0 {
				want = 256
			}
			if got := w.castRecoveryTicks(0, tc.src, rule); got != want {
				t.Errorf("%s, second %v: count %d, want %d (sum %d)", tc.name, second, got, want, sum)
			}
		}
	}
}

func TestCastRecoveryEstimateDrawsNothing(t *testing.T) {
	e := spEnt(1, 3, 3)
	e.AttackRelax = 300
	w := spWorld(t, 7, nil, e)
	before := w.rng
	if got := w.castRecoveryTicks(0, originEstimate, SpellRule{Complication: 25}); got != 255 {
		t.Fatalf("estimate %d, want 255", got)
	}
	if w.rng != before {
		t.Fatal("the estimate consumed a draw")
	}
}
