package sim

import (
	"reflect"
	"slices"
	"testing"
)

func init() {
	worldMethods = append(worldMethods, "TradeCarried", "WearCarried")
	slices.Sort(worldMethods)
	worldWriters = append(worldWriters, "TradeCarried", "WearCarried")
}

func TestShopStructureUseWithoutVisitsEndsAndChangesNothing(t *testing.T) {
	for _, kind := range []uint16{34, 35} {
		w := structureUseWorld(t, kind)
		visits := StepReported(w, []Command{UseStructure(0, 0)}).Visits
		for step := 0; step < 400 && len(w.StructureUses()) != 0; step++ {
			visits = append(visits, StepReported(w, nil).Visits...)
		}
		if len(w.StructureUses()) != 0 || len(visits) != 0 {
			t.Fatalf("kind %d: uses %+v visits %+v, want an ended use and no visit", kind, w.StructureUses(), visits)
		}
		if s, e := w.structures[0], w.entities[0]; s.Field42 != 3 || e.HP != 10 || e.Mana != 20 {
			t.Fatalf("kind %d use changed the structure or the user: charge %d pools %d/%d", kind, s.Field42, e.HP, e.Mana)
		}
	}
}

func TestTradeCarriedBuysAndSellsAtomically(t *testing.T) {
	w := cheatWorld(t)
	if !w.CheatAddItem(1, StackItem(PlainItem(0xe03), 2)) || !w.CheatAddGold(SelfSlot, 50) {
		t.Fatal("setup refused")
	}
	tick := w.Tick()
	if !w.TradeCarried(1, []int{0}, []ItemStack{StackItem(PlainItem(0xe05), 1)}, 30) {
		t.Fatal("deal refused")
	}
	carried, _ := w.Carried(1)
	if w.Purse(SelfSlot) != 30 || !reflect.DeepEqual(carried, []uint16{0xe03, 0xe05}) || w.Tick() != tick {
		t.Fatalf("deal result: purse %d carry %x tick %d", w.Purse(SelfSlot), carried, w.Tick())
	}
	hash := w.Hash()
	for _, refused := range []func() bool{
		func() bool { return w.TradeCarried(1, []int{5}, nil, 99) },
		func() bool { return w.TradeCarried(1, []int{0, 0}, nil, 99) },
		func() bool { return w.TradeCarried(1, nil, []ItemStack{{}}, 99) },
		func() bool { return w.TradeCarried(99, nil, nil, 99) },
	} {
		if refused() || w.Hash() != hash {
			t.Fatal("a refused deal changed state")
		}
	}
	cheatCold(t, w)
}

func TestTradeCarriedKeepsSavedObjectsAndReloads(t *testing.T) {
	w := mustWorld(t, 7, Bounds{8, 8}, []Entity{{ID: 7, X: 1, Y: 1, HP: 20, MaxHP: 20}, {ID: 8, X: 2, Y: 1, HP: 20, MaxHP: 20}})
	w.carried[0] = []ItemStack{{ItemInstance: ItemInstance{Code: 0x204, Kind: 1, Price: 31, WeightPresent: true, Weight: 2}, Count: 3}}
	w.recomputeLoad(0)
	bindOperationsPack(t, w, 0)
	if !w.TradeCarried(7, []int{0}, []ItemStack{StackItem(PlainItem(0xe05), 1)}, 12) {
		t.Fatal("deal refused on a saved-object pack")
	}
	held, _ := w.CarriedStacks(7)
	if len(held) != 2 || held[0].Code != 0x204 || held[0].Count != 2 || held[1].Code != 0xe05 || w.Purse(0) != 12 {
		t.Fatalf("saved-object deal result %+v purse %d", held, w.Purse(0))
	}
	reloadOperations(t, w)
}

type shopDealSource map[uint32]TradeDeal

func (s shopDealSource) TradeDeal(ticket uint32) (TradeDeal, bool) { d, ok := s[ticket]; return d, ok }
func (s shopDealSource) WearDeal(uint32) (WearDeal, bool)          { return WearDeal{}, false }

func TestShopStockReturnsEqualGoodsWithoutChangingTheCustomersList(t *testing.T) {
	book := StackItem(ItemInstance{Code: 0x0e81, Kind: 5, Price: 30}, 1)
	for _, game := range []ScriptDialect{ScriptROM1, ScriptROM2} {
		w := World{game: newGameProfile(game)}
		s := ShopStock{Structure: 1}
		at := 1
		want := [2]uint32{2, 1}
		if game == ScriptROM2 {
			s.Shelves[0] = []ItemStack{shopUnits(book, 0)}
			s.enter(2)
			at, want = 2, [2]uint32{1, 2}
		}
		s.Shelves[0] = append(s.Shelves[0], book, book)
		s.Tables = []ShopTable{{Owner: 2, Cells: []ShopCell{{At: at, Units: book}}}}
		w.shops = []ShopStock{s}
		view, held, ok := w.ShopStockFor(1, 2)
		if !ok || len(held) != 1 || held[0].At != 1 || len(view.Shelves[0]) != 2 {
			t.Fatalf("game %d: view %+v, held %+v", game, view, held)
		}
		for i, count := range want {
			if got := view.Shelves[0][i].Count; got != count {
				t.Fatalf("game %d: place %d has %d, want %d", game, i, got, count)
			}
		}
		held[0].At = 0
		if game == ScriptROM2 {
			view.Lists[0].Left[0][0] = 1
		}
		stock, _ := w.ShopStock(1)
		if stock.Tables[0].Cells[0].At != at || game == ScriptROM2 && stock.Lists[0].Left[0][0] != 0 {
			t.Fatalf("game %d: editing the view changed the stock %+v", game, stock)
		}
	}
}

// TestSecondGameShopStockKeepsEmptyPlacesAndRoundTrips verifies that a second-
// game map Shop keeps sold-out entries at count 0 in place, refuses a second
// request on that place without touching another entry, and round-trips through
// the byte form, while the first game still drops empty entries and rejects
// count-0 shelf records.
func TestSecondGameShopStockKeepsEmptyPlacesAndRoundTrips(t *testing.T) {
	sword := StackItem(ItemInstance{Code: 0x0e03, Kind: 3, Price: 10}, 1)
	axe := StackItem(ItemInstance{Code: 0x0e05, Kind: 3, Price: 20}, 1)
	book := StackItem(ItemInstance{Code: 0x0e81, Kind: 5, Price: 30}, 1)

	makeShopWorld := func(second bool) *World {
		t.Helper()
		w := structureUseWorld(t, 34)
		if second {
			var err error
			w, err = NewControlledScriptWorld(w, secondGameScript(t, nil, nil, nil))
			if err != nil {
				t.Fatal(err)
			}
		}
		w.SetBuildingVisits(true, []EntityID{0})
		if len(visitUse(t, w)) != 1 {
			t.Fatal("hero did not enter Shop")
		}
		if !w.CheatAddGold(uint32(w.entities[0].Owner), 500) {
			t.Fatal("gold fixture refused")
		}
		w.StockShop(0, [ShopShelves][]ItemStack{{sword, axe}, {book, book}})
		return w
	}

	// Second game: old-style positive-count save loads as before.
	w := makeShopWorld(true)
	oldRaw, err := w.MarshalBinary()
	if err != nil {
		t.Fatalf("marshal positive stock: %v", err)
	}
	var oldCold World
	if err := oldCold.UnmarshalBinary(oldRaw); err != nil || oldCold.Hash() != w.Hash() {
		t.Fatalf("positive stock reload: %v", err)
	}

	// Buy place 0 of shelf 0 (sword) and place 0 of shelf 1 (first book).
	deals := shopDealSource{
		1: {
			Bought: []ItemStack{sword},
			Purse:  490,
			Stock:  &ShopChange{Structure: 0, Take: []ShopCell{{Shelf: 0, At: 0, Units: sword}}},
		},
		2: {
			Bought: []ItemStack{sword},
			Purse:  480,
			Stock:  &ShopChange{Structure: 0, Take: []ShopCell{{Shelf: 0, At: 0, Units: sword}}},
		},
		3: {
			Bought: []ItemStack{book},
			Purse:  460,
			Stock:  &ShopChange{Structure: 0, Take: []ShopCell{{Shelf: 1, At: 0, Units: book}}},
		},
		4: {
			Bought: []ItemStack{book},
			Purse:  430,
			Stock:  &ShopChange{Structure: 0, Take: []ShopCell{{Shelf: 1, At: 0, Units: book}}},
		},
	}
	rep := StepHeld(w, []Command{TradeCarried(0, 1), TradeCarried(0, 2), TradeCarried(0, 3), TradeCarried(0, 4)}, deals)
	if len(rep.Settled) != 4 || !rep.Settled[0].OK || rep.Settled[1].OK || !rep.Settled[2].OK || rep.Settled[3].OK {
		t.Fatalf("settled = %+v, want OK/refused/OK/refused", rep.Settled)
	}
	stock, ok := w.ShopStock(0)
	if !ok || len(stock.Shelves[0]) != 2 || !EmptyShopPlace(stock.Shelves[0][0].Count) || stock.Shelves[0][1].Code != axe.Code || stock.Shelves[0][1].Count != 1 {
		t.Fatalf("shelf 0 = %+v, want [empty sword, axe(1)]", stock.Shelves[0])
	}
	if len(stock.Shelves[1]) != 2 || !EmptyShopPlace(stock.Shelves[1][0].Count) || stock.Shelves[1][1].Count != 1 {
		t.Fatalf("shelf 1 = %+v, want [empty book, book(1)]", stock.Shelves[1])
	}

	// Save and load keep the empty places and identical hash.
	raw, err := w.MarshalBinary()
	if err != nil {
		t.Fatalf("marshal empty place: %v", err)
	}
	var cold World
	if err := cold.UnmarshalBinary(raw); err != nil {
		t.Fatalf("unmarshal empty place: %v", err)
	}
	if cold.Hash() != w.Hash() {
		t.Fatalf("hash mismatch after reload: %x != %x", cold.Hash(), w.Hash())
	}
	reloaded, ok := cold.ShopStock(0)
	if !ok || len(reloaded.Shelves[0]) != 2 || !EmptyShopPlace(reloaded.Shelves[0][0].Count) || reloaded.Shelves[0][1].Count != 1 ||
		len(reloaded.Shelves[1]) != 2 || !EmptyShopPlace(reloaded.Shelves[1][0].Count) || reloaded.Shelves[1][1].Count != 1 {
		t.Fatalf("reloaded shelves = %+v, want empty places kept", reloaded.Shelves)
	}

	// The sold-out pieces leave the stock with the last customer.
	Step(w, []Command{LeaveBuilding(0)})
	if left, _ := w.ShopStock(0); len(left.Guests) != 0 || len(left.Shelves[0]) != 1 || left.Shelves[0][0].Code != axe.Code || len(left.Shelves[1]) != 1 {
		t.Fatalf("after the last customer left: %+v", left)
	}

	// Table entries with count 0 remain rejected on load.
	badTable := cold
	badTable.shops = slices.Clone(cold.shops)
	badTable.shops[0].Tables = []ShopTable{{Owner: 0, Cells: []ShopCell{{Shelf: 0, At: 0, Units: shopUnits(sword, 0)}}}}
	if badRaw, err := badTable.MarshalBinary(); err == nil {
		var dst World
		if err := dst.UnmarshalBinary(badRaw); err == nil {
			t.Fatal("accepted count-0 table cell on load")
		}
	}

	// First game keeps its existing behaviour: sold-out entries are removed and count-0 shelf entries are rejected.
	first := makeShopWorld(false)
	repFirst := StepHeld(first, []Command{TradeCarried(0, 1)}, deals)
	if len(repFirst.Settled) != 1 || !repFirst.Settled[0].OK {
		t.Fatalf("first game buy settled = %+v", repFirst.Settled)
	}
	if fs, _ := first.ShopStock(0); len(fs.Shelves[0]) != 1 || fs.Shelves[0][0].Code != axe.Code {
		t.Fatalf("first game shelf 0 = %+v, want [axe(1)] with sold-out entry removed", fs.Shelves[0])
	}
	badFirst := *first
	badFirst.shops = slices.Clone(first.shops)
	badFirst.shops[0].Shelves[0] = []ItemStack{shopUnits(sword, 0)}
	if badRaw, err := badFirst.MarshalBinary(); err == nil {
		var dst World
		if err := dst.UnmarshalBinary(badRaw); err == nil {
			t.Fatal("first game accepted count-0 shelf entry on load")
		}
	}
}

func TestShopDealRefusesLoadedBytesNoItemHas(t *testing.T) {
	bad := PlainItem(0x0e05)
	bad.LoadedWord = 1 << 24
	w := structureUseWorld(t, 34)
	w.SetBuildingVisits(true, []EntityID{0})
	if len(visitUse(t, w)) != 1 {
		t.Fatal("hero did not enter Shop")
	}
	w.StockShop(0, [ShopShelves][]ItemStack{{StackItem(ItemInstance{Code: 0x0e03, Kind: 3, Price: 10}, 1)}})
	give := func(it ItemInstance) bool {
		deals := shopDealSource{1: {Purse: int64(w.Purse(uint32(w.entities[0].Owner))), Stock: &ShopChange{Structure: 0, Give: []ShopCell{{Shelf: 1, Units: StackItem(it, 1)}}}}}
		rep := StepHeld(w, []Command{TradeCarried(0, 1)}, deals)
		return len(rep.Settled) == 1 && rep.Settled[0].OK
	}
	if give(bad) {
		t.Error("the Shop took the item into its goods")
	}
	if !give(PlainItem(0x0e05)) {
		t.Fatal("control: the Shop did not take a plain item")
	}
	for _, bit := range []uint{24, 39, 55} {
		bad := PlainItem(0xe05)
		bad.LoadedWord = 1
		bad.LoadedWord <<= bit
		w := cheatWorld(t)
		hash := w.Hash()
		if w.TradeCarried(1, nil, []ItemStack{StackItem(bad, 1)}, 5) || w.WearCarried(1, []ItemStack{StackItem(bad, 1)}, nil) || w.Hash() != hash {
			t.Errorf("bit %d: a deal with the item was taken", bit)
		}
		cheatCold(t, w)
	}
}
