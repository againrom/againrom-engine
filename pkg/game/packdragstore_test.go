package game

import (
	"testing"

	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// The town's item graph store ends a merge and a reorder in the stacks the
// planner states for the same pack.
func TestCityShopPackStoreFollowsThePlan(t *testing.T) {
	f := shopSaveFixture(t, 2)
	screen := f.TownScreen().(*townScreen)
	screen.room, screen.shopMember = roomShop, 0
	first := cityMemberStacks(f.Carried[0], f.Table)[0]
	other := sim.ItemInstance{Code: 0xe0e, Kind: 1, Price: 11, WeightPresent: true}
	a, b := sim.StackItem(first.Instance(), 2), sim.StackItem(other, 3)
	cityShopSetTestPack(t, f, 0, a, b, sim.StackItem(first.Instance(), 1))
	cityShopGraph(t, f)
	planned := cityMemberStacks(f.Carried[0], f.Table)
	plan, ok := sim.PlanPackDrag(planned, 2, 1, true, rules.SpellGameFirst, func(v sim.ItemInstance) sim.ItemInstance { return v })
	if !ok || !plan.Merge || plan.Target != 0 || plan.Count != 1 {
		t.Fatalf("plan = %+v, %v", plan, ok)
	}
	screen.shopDrag(ui.ShopControl{Kind: ui.ShopControlPackCell, Index: 2, Shift: true},
		ui.ShopControl{Kind: ui.ShopControlPackCell, Index: -1})
	got := cityMemberStacks(f.Carried[0], f.Table)
	if len(got) != 2 || got[0].Count != 3 || got[0].Code != a.Code || got[1].Count != 3 || got[1].Code != b.Code {
		t.Fatalf("merge left %+v", got)
	}
	screen.shopMoveWithinPack(0, 1, true)
	got = cityMemberStacks(f.Carried[0], f.Table)
	if len(got) != 2 || got[0].Code != b.Code || got[1].Code != a.Code || got[1].Count != 3 {
		t.Fatalf("reorder left %+v", got)
	}
	// A release over an empty cell or over the gold puts the item last
	// (INV-016, SHOP-264).
	for i, cell := range []int{4, 2} {
		first := cityMemberStacks(f.Carried[0], f.Table)[0].Code
		screen.shopDrag(ui.ShopControl{Kind: ui.ShopControlPackCell, Shift: true}, ui.ShopControl{Kind: ui.ShopControlPackCell, Index: cell})
		if got = cityMemberStacks(f.Carried[0], f.Table); len(got) != 2 || got[1].Code != first {
			t.Fatalf("release %d over cell %d left %+v, want %#x last", i, cell, got, first)
		}
	}
}
