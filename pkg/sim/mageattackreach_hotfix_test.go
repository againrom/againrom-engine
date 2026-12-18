package sim

import "testing"

// TestAnArmedMageWalksIntoItsAttackSpellsReachAndCasts is the owner's
// report: a mage with its attack spell armed, ordered onto an enemy farther
// than the spell's reach, played its attack animation and released nothing.
// The order must walk until withinCastReach at reachChoice admits the target
// and then cast. Second game: a three-cell victim with its anchor eight cells
// away and its nearest cell six. First game: a one-cell victim eight cells
// away. Both arms release Fire Arrow through the automatic-cast release.
func TestAnArmedMageWalksIntoItsAttackSpellsReachAndCasts(t *testing.T) {
	t.Parallel()
	arrow := staffFireArrow() // id 1, MaxRange 7
	for _, tc := range []struct {
		name       string
		second     bool
		victimSize uint8
	}{
		{"second game, a wide victim beyond the spell's reach", true, 3},
		{"first game, a victim beyond the spell's reach", false, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, caster, victim := armedMageAttackWorld(t, tc.second, arrow, tc.victimSize)
			Step(w, []Command{Attack(caster, victim)})
			var events []CastEvent
			for tick := 0; tick < 300 && spAt(t, w, 2).HP >= 5000; tick++ {
				events = append(events, StepObserved(w, nil)...)
			}
			a, v := spAt(t, w, 1), spAt(t, w, 2)
			reach := w.castReachOf(a, arrow)
			if !w.withinCastReach(&a, &v, reach, reachChoice) {
				t.Errorf("the mage ended at anchor distance %d (edge %d), outside the spell's cast reach %d",
					(cell{x: a.X, y: a.Y}).chebyshevTo(cell{x: v.X, y: v.Y}), edgeDistance(&a, &v), reach)
			}
			if tc.second {
				if got := (cell{x: a.X, y: a.Y}).chebyshevTo(cell{x: v.X, y: v.Y}); got != reach {
					t.Errorf("the mage stopped %d cell(s) from the victim's anchor, want the spell's cast reach %d", got, reach)
				}
			} else if got := int64(edgeDistance(&a, &v)); got != reach {
				t.Errorf("the mage stopped at edge distance %d, want the spell's cast reach %d", got, reach)
			}
			if v.HP >= 5000 {
				t.Errorf("the mage cast nothing: the victim still holds %d health (events %+v)", v.HP, events)
			}
			cast := false
			for _, ev := range events {
				if ev.Caster == 1 && ev.Target == 2 && ev.Spell == arrow.ID {
					cast = true
				}
			}
			if !cast {
				t.Errorf("no release of spell %d at the victim: events %+v", arrow.ID, events)
			}
		})
	}
}
