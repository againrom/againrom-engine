package sim

import (
	"slices"
	"testing"
)

// A session hero's sack lands on his own cell without his purse, joins a sack
// lying there, and goes to the nearest free ground when the cell refuses it
// (DIV-1441); a second teardown drops nothing. A hero with an innate weapon
// alone keeps it and marks no other's sack (R2-ENGINE-5075).
func TestSessionHeroSackLandsOnHisCellOrTheNearestFree(t *testing.T) {
	for _, route := range []string{"native", "source", "native objects", "source objects"} {
		for _, c := range []struct {
			name                    string
			blocked, sack, carrying bool
			at                      int32
		}{
			{"open", false, false, true, 3},
			{"refused", true, false, true, 2},
			{"onto a sack", false, true, true, 3},
			{"innate weapon alone", false, true, false, 3},
		} {
			if c.sack && route != "native" {
				continue
			}
			w := terminalLootFixture(t, route)
			e := &w.entities[0]
			e.TypeID, e.Purse = HumanTypeID, 7
			w.game.sessionSacks = secondGameSessionSacks
			w.SetBuildRules(BuildRules{SessionMap: true})
			w.SetMainHeroes([]EntityID{e.ID})
			w.SetBuildingVisits(true, []EntityID{e.ID})
			gold, items := uint32(0), []uint16{0xe01}
			if c.sack {
				gold = 5
				w.pourSack(3, 3, gold, nil)
			}
			if c.blocked {
				w.grid[3*8+3] = blockGround
			}
			if !c.carrying {
				innate := ItemInstance{Code: 0x101}
				innate.SourceEquipment.Class, innate.SourceEquipment.Definition.Present = SourceWeapon, true
				w.carried[0], w.equipment[0][slotWeapon], items = nil, innate, nil
			}
			for range 2 {
				if !w.dropTerminalLoot(0) {
					t.Fatalf("%s %s: the body waits", route, c.name)
				}
			}
			if len(w.carried[0]) != 0 || w.entities[0].Purse != 7 || w.equipment[0][slotWeapon].Empty() != c.carrying {
				t.Errorf("%s %s: the hero keeps %v and a purse of %d", route, c.name, w.carried[0], w.entities[0].Purse)
			}
			if len(w.sacks) != 1 {
				t.Fatalf("%s %s: sacks %+v", route, c.name, w.sacks)
			}
			if s := w.sacks[0]; s.X != c.at || s.Y != c.at || s.Gold != gold || !slices.Equal(s.Items, items) || s.kept != c.carrying {
				t.Errorf("%s %s: sack %+v", route, c.name, s)
			}
		}
	}
}
