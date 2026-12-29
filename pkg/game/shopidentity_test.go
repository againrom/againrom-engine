package game

import (
	"reflect"
	"strings"
	"testing"

	"againrom/pkg/data"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

func setShopIdentityPack(f *FrontEnd, items ...sim.ItemInstance) {
	f.Carried[0].Carry.ItemInstances = nil
	f.Carried[0].Carry.Items = nil
	f.Carried[0].Carry.OrderedStacks = nil
	for i, item := range items {
		f.Carried[0].Carry.ItemInstances = append(f.Carried[0].Carry.ItemInstances, item.Clone())
		f.Carried[0].Carry.Items = append(f.Carried[0].Carry.Items, item.Code)
		if stacks := f.Carried[0].Carry.OrderedStacks; i > 0 && reflect.DeepEqual(items[i-1], item) {
			stacks[len(stacks)-1].Count++
			continue
		}
		f.Carried[0].Carry.OrderedStacks = append(f.Carried[0].Carry.OrderedStacks, sim.StackItem(item, 1))
	}
}

func requireShopPackPrices(t *testing.T, f *FrontEnd, want ...int32) {
	t.Helper()
	var got []int32
	for _, item := range f.Carried[0].Carry.ItemInstances {
		got = append(got, item.Price)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("remaining pack prices = %v, want %v", got, want)
	}
}

func requireShopPackIDs(t *testing.T, f *FrontEnd, want ...sim.SavedObjectID) {
	t.Helper()
	var got []sim.SavedObjectID
	for _, item := range f.Carried[0].Carry.ItemInstances {
		got = append(got, item.ObjectID)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("remaining pack IDs = %v, want %v", got, want)
	}
}

func TestShopIdentifiedPackMovesSelectedCountAndReequips(t *testing.T) {
	f, screen := shopRoom(t, nil)
	item := f.Shop.Shelf(ShelfArmour)[shopWearableShelfIndex(t, f, ShelfArmour)].Instance()
	slot, _ := EquipTarget(data.ItemCode(item.Code), f.Table)
	first, second := item.Clone(), item.Clone()
	// Equal items share a place whatever object they are: the effects tell these two apart.
	first.Price, second.Price = 101, 202
	first.Effects, second.Effects = []sim.ItemEffect{{Kind: 3, Operand: 1}}, []sim.ItemEffect{{Kind: 3, Operand: 2}}
	setShopIdentityPack(f, first, second, second)

	view := screen.ShopScreen()
	if view.Pack[0].Count != 1 || view.Pack[1].Count != 2 {
		t.Fatalf("pack row counts = %d, %d, want distinct nodes with counts 1, 2", view.Pack[0].Count, view.Pack[1].Count)
	}
	clickShift(screen, ui.ShopControlPackCell, screen.packCell(1))
	requireShopPackPrices(t, f, 101)
	if table := f.Shop.Table(); len(table) != 1 || table[0].ShopItem.Price != 202 || table[0].ShopItem.Count != 2 {
		t.Fatalf("selected whole stack on table = %+v", table)
	}
	offer(screen, screen.packCell(0))
	requireShopPackPrices(t, f)
	if table := f.Shop.Table(); len(table) != 2 || table[1].ShopItem.Price != 101 || table[1].ShopItem.Count != 1 {
		t.Fatalf("table place of the other price = %+v", table)
	}
	if action := screen.ShopDrag(ui.ShopControl{Kind: ui.ShopControlTableCell, Index: 0}, ui.ShopControl{Kind: ui.ShopControlDoll}); action.Msg != "worn" {
		t.Fatalf("table equip = %+v", action)
	}
	if worn := f.Carried[0].Carry.EquippedItems[slot-1]; worn.Price != 202 {
		t.Fatalf("worn table node = %+v", worn)
	}
	if table := f.Shop.Table(); len(table) != 2 || table[0].ShopItem.Price != 202 || table[0].ShopItem.Count != 1 || table[1].ShopItem.Price != 101 || table[1].ShopItem.Count != 1 {
		t.Fatalf("table after taking one selected unit = %+v", table)
	}
	screen.ShopDrag(ui.ShopControl{Kind: ui.ShopControlDoll, Index: slot - 1}, ui.ShopControl{Kind: ui.ShopControlTableCell})
	if table := f.Shop.Table(); len(table) != 2 || table[0].ShopItem.Price != 202 || table[0].ShopItem.Count != 2 || table[1].ShopItem.Price != 101 || table[1].ShopItem.Count != 1 {
		t.Fatalf("table after returning worn node = %+v", table)
	}
	screen.ShopDrag(ui.ShopControl{Kind: ui.ShopControlTableCell, Index: 1}, ui.ShopControl{Kind: ui.ShopControlPackCell})
	clickShift(screen, ui.ShopControlTableCell, 0)
	// Each returned place enters at the index the equip off table place 0 left.
	requireShopPackPrices(t, f, 202, 202, 101)
	if action := screen.ShopDrag(ui.ShopControl{Kind: ui.ShopControlPackCell, Index: screen.packCell(0)}, ui.ShopControl{Kind: ui.ShopControlDoll}); action.Msg != "worn" {
		t.Fatalf("first pack row equip = %+v", action)
	}
	requireShopPackPrices(t, f, 202, 101)
	if worn := f.Carried[0].Carry.EquippedItems[slot-1]; worn.Price != 202 {
		t.Fatalf("worn pack node = %+v", worn)
	}
}

func TestShopIdentifiedBookUseConsumesSelectedNode(t *testing.T) {
	for _, mage := range []bool{false, true} {
		for _, kind := range []uint8{6, 41, 255} {
			f, s := shopRoom(t, nil)
			townPotionMember(&f.Carried[0], f.Table)
			f.Carried[0].Mage = mage
			f.Carried[0].Profile.Fighter = !mage
			scroll := sim.ItemInstance{Code: 0xe06, Kind: 4, Price: 20, Effects: []sim.ItemEffect{{Kind: kind, Operand: 30}}}
			if kind == 41 {
				scroll.Effects[0] = castSpellEffect(1, 10)
			}
			cityShopSetTestPack(t, f, 0, sim.StackItem(scroll, 1))
			s.ShopClick(ui.ShopControl{Kind: ui.ShopControlPackCell, Index: s.packCell(0)})
			want, hp := 1, int32(17)
			if kind == 6 {
				want, hp = 0, 47
			}
			if len(s.shopPackStacks()) != want || f.Carried[0].Saved.HP != hp {
				t.Fatalf("mage %v scroll effect %d: pack %+v pools %+v", mage, kind, s.shopPackStacks(), f.Carried[0].Saved)
			}
		}
	}
	f, screen := shopRoom(t, nil)
	f.Table = shopBookFixtureTable()
	f.Carried[0].Mage = true
	first := shopBookPool(f.Table, 1000)[0].Instance()
	spell, _ := first.BookSpell(rules.SpellGameFirst)
	second := first.Clone()
	first.ObjectID, second.ObjectID = 101, 202
	setShopIdentityPack(f, first, second)
	f.Carried[0].Mage = false
	if action := screen.ShopClick(ui.ShopControl{Kind: ui.ShopControlPackCell, Index: screen.packCell(1)}); action.Msg != "" || f.Carried[0].KnownSpells != 0 {
		t.Fatalf("fighter book use = %+v", action)
	}
	requireShopPackIDs(t, f, 101, 202)
	f.Carried[0].Mage = true
	if action := screen.ShopDrag(ui.ShopControl{Kind: ui.ShopControlPackCell, Index: screen.packCell(1)}, ui.ShopControl{Kind: ui.ShopControlDoll}); action.Msg != "learned" {
		t.Fatalf("second book use = %+v", action)
	}
	requireShopPackIDs(t, f, 101)
	if got := f.Carried[0].KnownSpells; got != uint32(1)<<spell {
		t.Fatalf("known spells = %#x, want selected book's spell %d", got, spell)
	}
	if action := screen.ShopDrag(ui.ShopControl{Kind: ui.ShopControlPackCell, Index: screen.packCell(0)}, ui.ShopControl{Kind: ui.ShopControlDoll}); action.Msg != "" {
		t.Fatalf("remaining book of a known spell = %+v, want refused", action)
	}
	requireShopPackIDs(t, f, 101)
}

func TestShopPackSelectionRequiresPresentIDAndKeepsCodeOnlyLookup(t *testing.T) {
	held, named, other := sim.PlainItem(0x0101), sim.PlainItem(0x0101), sim.PlainItem(0x0101)
	held.ObjectID, named.ObjectID, other.ObjectID = 101, 101, 303
	if !shopItemMatchesSelection(held, named) || shopItemMatchesSelection(held, other) {
		t.Fatal("a selected ID names its own unit alone")
	}
	if !shopItemMatchesSelection(held, sim.PlainItem(held.Code)) {
		t.Fatal("a selection without an ID refused an equal unit")
	}
}

func TestShopSelectedCountShortageLeavesPackAndTableUnchanged(t *testing.T) {
	for _, existingPlace := range []bool{false, true} {
		t.Run(map[bool]string{false: "new place", true: "existing place"}[existingPlace], func(t *testing.T) {
			f, screen := shopRoom(t, nil)
			first := f.Shop.Shelf(ShelfArmour)[shopWearableShelfIndex(t, f, ShelfArmour)].Instance()
			second := first.Clone()
			first.ObjectID, second.ObjectID = 101, 202
			setShopIdentityPack(f, first, second)
			f.Carried[0].Carry.LiveLoad = &sim.ActorLoadSnapshot{}
			// The selected stack claims two units, but only one belongs to its ID.
			// An equal-valued neighbor cannot supply the missing unit.
			f.Carried[0].Carry.OrderedStacks = []sim.ItemStack{sim.StackItem(second, 2)}
			if existingPlace && !f.Shop.PutOnTable(shopItemFromInstance(second, 1)) {
				t.Fatal("could not stage existing place")
			}
			beforeTable := f.Shop.Table()
			if action := clickShift(screen, ui.ShopControlPackCell, screen.packCell(0)); !strings.HasPrefix(action.Msg, "cannot change city items") {
				t.Fatalf("shortage action = %+v", action)
			}
			requireShopPackIDs(t, f, 101, 202)
			if table := f.Shop.Table(); !reflect.DeepEqual(table, beforeTable) {
				t.Fatalf("shortage changed table: got %+v, want %+v", table, beforeTable)
			}
			if stack := f.Carried[0].Carry.OrderedStacks[0]; stack.ObjectID != 202 || stack.Count != 2 {
				t.Fatalf("shortage changed selected stack: %+v", stack)
			}
		})
	}
}

func TestShopShelfReturnJoinsEqualItemsOfAnyObject(t *testing.T) {
	for _, test := range []struct {
		name        string
		first, next sim.SavedObjectID
	}{
		{"distinct nodes", 101, 202},
		{"legacy and identified", 0, 202},
		{"legacy only", 0, 0},
		{"same node", 101, 101},
	} {
		t.Run(test.name, func(t *testing.T) {
			f, screen := shopRoom(t, nil)
			item := f.Shop.Shelf(ShelfArmour)[shopWearableShelfIndex(t, f, ShelfArmour)]
			first, next := item.Clone(), item.Clone()
			first.ObjectID, first.Count = test.first, 1
			next.ObjectID, next.Count = test.next, 2
			f.Shop.shelves[ShelfArmour] = []ShopItem{first, next}
			click(screen, ui.ShopControlShelfPick, roomArmour)
			click(screen, ui.ShopControlShelfCell, 0)
			click(screen, ui.ShopControlShelfCell, 1)
			if table := f.Shop.Table(); len(table) != 1 || table[0].ShopItem.Count != 2 {
				t.Fatalf("staged nodes = %+v, want one place of two", table)
			}
			click(screen, ui.ShopControlButton, 0)
			if got := f.Shop.Shelf(ShelfArmour); len(got) != 2 || got[0].Count != 2 || got[1].Count != 1 || len(f.Shop.Table()) != 0 {
				t.Fatalf("returned shelf = %+v, want cells of two and one and an empty table", got)
			}
		})
	}
}

func TestShopSaleJoinsEqualItemsOnShelf(t *testing.T) {
	f, screen := shopRoom(t, nil)
	item := f.Shop.Shelf(ShelfArmour)[shopWearableShelfIndex(t, f, ShelfArmour)].Instance()
	first, second := item.Clone(), item.Clone()
	first.ObjectID, second.ObjectID = 101, 202
	setShopIdentityPack(f, first, second)
	f.Shop.shelves[ShelfArmour] = nil
	offer(screen, screen.packCell(1))
	offer(screen, screen.packCell(0))
	click(screen, ui.ShopControlButton, 2)
	requireShopPackIDs(t, f)
	if got := f.Shop.Shelf(ShelfArmour); len(got) != 1 || got[0].Count != 2 || len(f.Shop.Table()) != 0 {
		t.Fatalf("sold shelf = %+v, table = %+v; want one cell of two", got, f.Shop.Table())
	}
}
