package game

import (
	"reflect"
	"testing"

	"againrom/internal/firstgame"
	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// A sack holding a quest document goes to the starting hero the same way
// whichever driver takes it: the pickup key's take, and the pickup order the
// stepped World runs by itself, over a mission built by StartMissionFrom alone.
func TestReleaseSackDocumentsAreBoundByTheMissionBuild(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	f := releaseFront(t)
	doc := uint16(data.QuestDocumentCode)
	m := releaseMissionMap(t, f, creatureWitnessMission)
	carried := func(order, anew bool) []uint16 {
		ms, err := StartMissionFrom(m, "sack.alm", creatureWitnessMission, f.Table, mapload.DifficultyNormal, creatureWitnessParty())
		if err != nil {
			t.Fatal(err)
		}
		hero := ms.Start.IDs[0]
		if anew {
			// A LOAD makes the World anew, without the binding, and seats it.
			ms.World.SetSackDocuments(sim.SackDocuments{})
			setPartyWords(partySeated, ms.World, ms.Party, ms.Start.IDs, false)
		}
		e, _ := ms.World.Entity(hero)
		if err := ms.World.ReplaceGroundSacks([]sim.Sack{{X: e.X, Y: e.Y, Gold: 5, Items: []uint16{doc}}}); err != nil {
			t.Fatal(err)
		}
		if order {
			cmd, ok := ms.World.OrderSackPickup(hero, sim.CellPoint{X: e.X, Y: e.Y})
			if !ok {
				t.Fatal("no pickup order for the sack underfoot")
			}
			cmds := []sim.Command{cmd}
			for i := 0; i < 40 && len(ms.World.Sacks()) > 0; i++ {
				sim.Step(ms.World, cmds)
				cmds = nil
			}
		} else if _, taken := ms.PickUpUnderfoot(hero); !taken {
			t.Fatal("the key took no sack")
		}
		if len(ms.World.Sacks()) != 0 {
			t.Fatal("the sack stayed on the ground")
		}
		got, _ := ms.World.Carried(hero)
		return got
	}
	key, step := carried(false, false), carried(true, false)
	if seated := carried(true, true); !reflect.DeepEqual(step, seated) {
		t.Fatalf("built World carries %v, seated World %v", step, seated)
	}
	if !reflect.DeepEqual(key, step) {
		t.Fatalf("key route carries %v, stepped order carries %v", key, step)
	}
	n := 0
	for _, c := range key {
		if c == doc {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("the hero holds %d quest documents, want 1", n)
	}
}
