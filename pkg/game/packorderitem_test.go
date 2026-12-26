package game

import (
	"slices"
	"testing"

	"againrom/pkg/sim"
)

// Orders on the pack given in one pause act on the things the player chose,
// although each of them moves the pack: the hero drinks A and B and drops D,
// and C stays. A second order for the drunk A does nothing.
func TestPackOrdersOfOnePauseActOnTheChosenItems(t *testing.T) {
	potion := func(code uint16, heals uint32) sim.ItemInstance {
		return sim.ItemInstance{Code: code, Kind: 3, Price: 100, Effects: []sim.ItemEffect{{Kind: 6, Operand: heals}}}
	}
	a, b, c, d := potion(0xe01, 1), potion(0xe02, 10), potion(0xe03, 100), potion(0xe04, 1000)
	w, err := sim.NewStockedWorld(1, sim.Bounds{Width: worldFixtureW, Height: worldFixtureH}, sim.ModeCanonical, sim.Terrain{},
		[]sim.Entity{{ID: 7, Owner: sim.SelfSlot, X: 3, Y: 3, HP: 10, MaxHP: 5000}}, nil, sim.Relations{}, nil,
		[]sim.Stock{{ID: 7, ItemInstances: []sim.ItemInstance{a, b, c, d}}})
	if err != nil {
		t.Fatal(err)
	}
	mw := equipMission(t, w, 7, eqHero(), nil, eqDefsTable(t))
	mw.enqueueEquip(0)
	mw.enqueueEquip(0)
	mw.enqueueEquip(1)
	mw.enqueueDrop(false, 3, 3, 3)
	if len(mw.pending) != 4 {
		t.Fatalf("%d orders wait, want 4", len(mw.pending))
	}
	mw.tick()
	stacks, _ := mw.world.CarriedStacks(7)
	if len(stacks) != 1 || stacks[0].Code != c.Code || stacks[0].Count != 1 {
		t.Fatalf("the pack holds %+v, want C alone", stacks)
	}
	if hp := releaseEntity(t, mw, 7).HP; hp != 21 {
		t.Errorf("health %d, want 10 and the 11 of A and B", hp)
	}
}

func TestQueuedPackOrdersKeepEqualUnboundStacksApart(t *testing.T) {
	first := sim.PlainItem(eqMaceCode)
	potion := sim.ItemInstance{Code: 0xe01, Kind: 3, Price: 100, Effects: []sim.ItemEffect{{Kind: 6, Operand: 1}}}
	for _, tc := range []struct {
		name string
		item sim.ItemInstance
		want []uint32
	}{
		{"drink", potion, []uint32{1, 4}},
		{"drink past the end", potion, []uint32{4}},
		{"equip", sim.PlainItem(eqSwordCode), []uint32{1, 4}},
		{"move one", potion, []uint32{2, 4}},
		{"drop then use", potion, []uint32{4}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			items := []sim.ItemInstance{first, tc.item, tc.item, tc.item, tc.item, tc.item, tc.item}
			stacks := []sim.ItemStack{sim.StackItem(first, 1), sim.StackItem(tc.item, 2), sim.StackItem(tc.item, 4)}
			w, err := sim.NewStockedWorld(1, sim.Bounds{Width: worldFixtureW, Height: worldFixtureH}, sim.ModeCanonical, sim.Terrain{},
				[]sim.Entity{{ID: 7, Owner: sim.SelfSlot, X: 3, Y: 3, HP: 10, MaxHP: 5000}}, nil, sim.Relations{}, nil,
				[]sim.Stock{{ID: 7, ItemInstances: items, OrderedStacks: stacks}})
			if err != nil {
				t.Fatal(err)
			}
			mw := equipMission(t, w, 7, eqHero(), nil, eqDefsTable(t))
			mw.queuePackOrder(0, sim.RearrangeCarried(7, 0, 2, true))
			switch tc.name {
			case "move one":
				mw.queuePackOrder(1, sim.RearrangeCarried(7, 1, 2, false))
			case "drop then use":
				mw.enqueueDrop(false, 1, 3, 3, true)
				mw.enqueueEquip(1)
				if len(mw.pending) != 2 {
					t.Fatal("use followed a drop of the whole stack")
				}
			case "drink past the end":
				for range 3 {
					mw.enqueueEquip(1)
				}
			default:
				mw.enqueueEquip(1)
			}
			mw.tick()
			got, _ := w.CarriedStacks(7)
			if len(got) == 0 || got[len(got)-1].Code != first.Code {
				t.Fatalf("the first move left %v", got)
			}
			var counts []uint32
			for _, stack := range got[:len(got)-1] {
				counts = append(counts, stack.Count)
			}
			if !slices.Equal(counts, tc.want) {
				t.Fatalf("stack counts %v, want %v", counts, tc.want)
			}
		})
	}
}
