package sim

import "testing"

// Two protections of 50 and 30 on a Human of Spirit 40 stand at the bound 90.
// The end of one takes only its own amount, so the other counts in full: 70
// after the end of the 30, 50 after the end of the 50 (MAGIC-908).
func TestEndOfOneProtectionLeavesTheOtherWhole(t *testing.T) {
	for _, tc := range []struct {
		first, second uint16 // remaining ticks of the 50 and of the 30
		want          int32
	}{{100, 1, 70}, {1, 100, 50}} {
		target := spEnt(2, 3, 2)
		target.Humanoid, target.Spirit = true, 40
		target.Protection[0] = 20
		target.NativeBasis.ModifierPresent = true
		target.NativeBasis = target.NativeBasis.WithModifierWord(48, 0)
		w := spWorld(t, 1, nil, spEnt(1, 2, 2), target)
		w.attachEffect(2, 1, SpellRule{ID: 101}, EffectProtectionFire, 50, 100, EffectDuration)
		w.attachEffect(2, 1, SpellRule{ID: 102}, EffectProtectionFire, 30, 100, EffectDuration)
		if got := w.entities[1].Protection[0]; got != 90 || len(w.attached) != 2 {
			t.Fatalf("both protections give %d with %d records, want 90 with 2", got, len(w.attached))
		}
		w.attached[0].Remaining, w.attached[1].Remaining = tc.first, tc.second
		w.stepAttachedEffects()
		if got := w.entities[1].Protection[0]; got != tc.want || len(w.attached) != 1 {
			t.Fatalf("after the end of one the protection is %d with %d records, want %d with 1", got, len(w.attached), tc.want)
		}
	}
}
