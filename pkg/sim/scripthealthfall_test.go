package sim

import "testing"

// A script health write of 0 stores the word; in either game the unit falls
// and halves its defence at its next actor pass (HERO-DEATH-026,
// R2-ENGINE-2916).
func TestScriptHealthWriteFallsAtTheNextActorPass(t *testing.T) {
	for _, second := range []bool{false, true} {
		unit := asFighter(asHero, SelfSlot, 30, 40)
		unit.Defence = 40
		w := asWorld(t, second, unit)
		w.setUnitProperty(0, propertyHealth, 0)
		if w.entities[0].Decay != DecayNone {
			t.Errorf("second=%v: fell in the action call", second)
		}
		if got := w.entities[0].Defence; got != 40 {
			t.Errorf("second=%v: defence after the action call %d, want 40", second, got)
		}
		// A save made before that pass holds the unit and loads it alike.
		form, err := w.MarshalBinary()
		var back World
		if err == nil {
			err = back.UnmarshalBinary(form)
		}
		if err != nil || back.Hash() != w.Hash() {
			t.Fatalf("second=%v: a save before the fall: %v", second, err)
		}
		Step(w, nil)
		if w.entities[0].Decay == DecayNone || w.entities[0].Defence != 20 {
			t.Errorf("second=%v: after the next step decay %v defence %d, want fallen with 20", second, w.entities[0].Decay, w.entities[0].Defence)
		}
	}
}
