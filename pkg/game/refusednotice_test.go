package game

import (
	"testing"

	"againrom/pkg/sim"
)

// A destination no route reaches says nothing to the player: the original's
// notice needs its trace switch (MOVE-218, R2-ENGINE-2316; DIV-5634).
func TestARefusedDestinationSaysNothing(t *testing.T) {
	for _, second := range []bool{false, true} {
		var s *sim.Script
		if second {
			var err error
			if s, err = sim.NewROM2Script(nil, nil, nil); err != nil {
				t.Fatal(err)
			}
		}
		block := make([]byte, worldFixtureW*worldFixtureH)
		for i := range block {
			block[i] = 1
		}
		for x := 10; x < 14; x++ {
			block[12*worldFixtureW+x] = 0
		}
		w, err := sim.NewStructuredWorld(1, sim.Bounds{Width: worldFixtureW, Height: worldFixtureH}, sim.ModeCanonical, sim.Terrain{Block: block},
			[]sim.Entity{{ID: 7, Owner: sim.SelfSlot, X: 10, Y: 12, HP: 20, MaxHP: 20, Speed: 16}}, s, sim.Relations{}, nil, nil, nil, sim.GhostTemplate{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		mw := grabWorld(t, w, 7, missionSource{})
		mw.enqueue(7, 30, 30)
		for range 400 {
			mw.tick()
		}
		if e, _ := w.Entity(7); e.HasTarget {
			t.Fatalf("second %v: the walk to a closed tile still runs: %+v", second, e)
		}
		if lines := mw.view.MessageLines(); len(lines) != 0 {
			t.Fatalf("second %v: the refused order said %v", second, lines)
		}
	}
}
