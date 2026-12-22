package game

import (
	"reflect"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// TestCityShopDoubleClickWearsFromThePack: on the city item graph a double
// click wears the pack item under it, the second of two equal ones here,
// straight from the pack. An item with no equipment slot stays as it is.
func TestCityShopDoubleClickWearsFromThePack(t *testing.T) {
	f, screen := shopRoom(t, nil)
	f.Carried[0].ID = "hero"
	wearable := f.Shop.Shelf(ShelfArmour)[shopWearableShelfIndex(t, f, ShelfArmour)].Instance()
	plain := sim.ItemInstance{Code: 0xe0d, Kind: 5, Price: 10}
	if _, ok := EquipTarget(data.ItemCode(plain.Code), f.Table); ok {
		t.Fatal("the fixture's plain item has an equipment slot")
	}
	cityShopSetTestPack(t, f, 0, sim.StackItem(wearable, 1), sim.StackItem(wearable, 1), sim.StackItem(plain, 1))
	root, err := cityMutationParty(cityShopGraph(t, f), "hero")
	if err != nil {
		t.Fatal(err)
	}
	second := root.Pack[1]
	party, graph := mapload.CloneParty(f.Carried), f.Town.cityObjects.Clone()
	if a := click(screen, ui.ShopControlPackCell, screen.packCell(2)); a.Msg != "" || !reflect.DeepEqual(party, f.Carried) || !reflect.DeepEqual(graph, f.Town.cityObjects) || len(f.Shop.Table()) != 0 {
		t.Fatalf("a double click on an item with no equipment slot: %q, table %+v", a.Msg, f.Shop.Table())
	}
	slot, _ := EquipTarget(data.ItemCode(wearable.Code), f.Table)
	a := click(screen, ui.ShopControlPackCell, screen.packCell(1))
	root, _ = cityMutationParty(f.Town.cityObjects, "hero")
	if a.Msg != "worn" || root.Worn[slot-1] != second || len(f.Shop.Table()) != 0 {
		t.Fatalf("the double click: %q, slot %d object %d, want %d; table %+v", a.Msg, slot, root.Worn[slot-1], second, f.Shop.Table())
	}
}

// TestCityShopEmptyPackCellSelectsNothing: on the city item graph a click or
// a drag that starts on the money cell or on an empty pack cell selects no
// stack, as it already did without the graph. It changes nothing and shows no
// message; it never reaches the pack selection's stale-location refusal.
func TestCityShopEmptyPackCellSelectsNothing(t *testing.T) {
	f, screen := shopRoom(t, nil)
	f.Carried[0].ID = "hero"
	item := f.Shop.Shelf(ShelfArmour)[shopWearableShelfIndex(t, f, ShelfArmour)].Instance()
	cityShopSetTestPack(t, f, 0, sim.StackItem(item, 1))
	cityShopGraph(t, f)
	party, graph, shop := mapload.CloneParty(f.Carried), f.Town.cityObjects.Clone(), cloneShopMutation(f.Shop)
	money := ui.ShopControl{Kind: ui.ShopControlPackCell, Index: screen.packCell(1)}
	empty := ui.ShopControl{Kind: ui.ShopControlPackCell, Index: 2}
	for _, gesture := range []struct {
		name string
		act  func() ui.TownAction
	}{
		{"money cell click", func() ui.TownAction { return screen.ShopClick(money) }},
		{"empty cell click", func() ui.TownAction { return screen.ShopClick(empty) }},
		{"money cell drag to the doll", func() ui.TownAction { return screen.ShopDrag(money, ui.ShopControl{Kind: ui.ShopControlDoll}) }},
		{"empty cell drag to the doll", func() ui.TownAction { return screen.ShopDrag(empty, ui.ShopControl{Kind: ui.ShopControlDoll}) }},
		{"empty cell drag to the table", func() ui.TownAction { return screen.ShopDrag(empty, ui.ShopControl{Kind: ui.ShopControlTableCell}) }},
	} {
		if a := gesture.act(); a.Msg != "" {
			t.Fatalf("%s: %q", gesture.name, a.Msg)
		}
		if !reflect.DeepEqual(party, f.Carried) || !reflect.DeepEqual(graph, f.Town.cityObjects) || !reflect.DeepEqual(shop, cloneShopMutation(f.Shop)) {
			t.Fatalf("%s changed the party, the item graph or the table", gesture.name)
		}
	}
}
