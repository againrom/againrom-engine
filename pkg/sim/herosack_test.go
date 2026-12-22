package sim

import "testing"

// The sack a hero's death makes on a session map outlives the session pass on
// every producer and through the byte form, and the pass takes the next ones; a
// unit that is no hero leaves an ordinary sack (R2-ENGINE-5559).
func TestSessionPassKeepsAFallenHeroesSack(t *testing.T) {
	for _, route := range []string{"native", "source", "native objects", "source objects"} {
		for _, hero := range []bool{true, false} {
			w := terminalLootFixture(t, route)
			if !hero && w.savedObjects != nil {
				// RetireSack refuses a sack that holds items, so the pass
				// stops at an ordinary one here.
				continue
			}
			w.game.sessionSackPass = true
			w.SetBuildRules(BuildRules{SessionMap: true})
			if hero {
				w.SetMainHeroes([]EntityID{w.entities[0].ID})
				w.SetBuildingVisits(true, []EntityID{w.entities[0].ID})
			}
			if !w.dropTerminalLoot(0) || len(w.sacks) != 1 || w.sacks[0].heroes != hero {
				t.Fatalf("%s hero %v: sacks %+v", route, hero, w.sacks)
			}
			x, y := w.sacks[0].X, w.sacks[0].Y
			if route == "native" {
				back := *w
				if err := back.UnmarshalBinary(mustMarshal(t, w)); err != nil || back.Hash() != w.Hash() || back.sacks[0].heroes != hero {
					t.Fatalf("hero %v: the byte form lost the sack's mark: %v", hero, err)
				}
			}
			for i := int32(0); i < 6; i++ {
				w.pourSack(i, 7, 1, nil)
			}
			if len(w.sacks) != 7 {
				t.Fatalf("%s hero %v: %d sacks lie before the pass", route, hero, len(w.sacks))
			}
			// Seven sacks on a map of width 8, the dead unit's first in the list.
			w.sessionSackPass()
			if w.sackAt(x, y) != hero || len(w.sacks) != 4 {
				t.Errorf("%s hero %v: after the pass %+v", route, hero, w.sacks)
			}
		}
	}
}
