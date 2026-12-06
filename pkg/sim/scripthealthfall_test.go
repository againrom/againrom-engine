package sim

import "testing"

// A script health write of 0 stores the word; the second game's unit falls
// and halves its defence at its next actor pass, the first game's at once.
func TestScriptHealthWriteFallsAtTheNextActorPassInTheSecondGame(t *testing.T) {
	for _, second := range []bool{false, true} {
		unit := asFighter(asHero, SelfSlot, 30, 40)
		unit.Defence = 40
		w := asWorld(t, second, unit)
		w.setUnitProperty(0, propertyHealth, 0)
		fell := w.entities[0].Decay != DecayNone
		if fell == second {
			t.Errorf("second=%v: fell in the action call = %v", second, fell)
		}
		if got, want := w.entities[0].Defence, map[bool]int32{false: 20, true: 40}[second]; got != want {
			t.Errorf("second=%v: defence after the action call %d, want %d", second, got, want)
		}
		Step(w, nil)
		if w.entities[0].Decay == DecayNone || w.entities[0].Defence != 20 {
			t.Errorf("second=%v: after the next step decay %v defence %d, want fallen with 20", second, w.entities[0].Decay, w.entities[0].Defence)
		}
	}
}
