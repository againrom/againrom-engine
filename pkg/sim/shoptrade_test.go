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
