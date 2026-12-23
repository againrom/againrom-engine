package sim

import (
	"slices"
	"testing"
)

// A map pickup order stores the clicked unit's pack index as its
// pack insert index before the walk; the take goes before that element and the
// index stays (ITEM-246, ITEM-248, R2-ENGINE-2977). A SAV cut during the walk
// continues identically. Both games.
func TestAMapPickupStoresThePackIndexBeforeTheWalk(t *testing.T) {
	for _, second := range []bool{false, true} {
		w, err := NewLootWorld(1, Bounds{Width: 32, Height: 32}, ModeCanonical, Terrain{},
			[]Entity{{ID: 1, Owner: SelfSlot, X: 4, Y: 4, HP: 100, MaxHP: 100, Speed: 20}}, nil, Relations{},
			[]Sack{{X: 9, Y: 4, Items: []uint16{0x0e04}}})
		if err != nil {
			t.Fatal(err)
		}
		if second {
			asSecondGame(t, w)
		}
		if err := w.DeclareItemWeights([]ItemWeight{{Code: 0x0e01, Weight: 1}, {Code: 0x0e02, Weight: 1}, {Code: 0x0e03, Weight: 1}, {Code: 0x0e04, Weight: 1}}); err != nil {
			t.Fatal(err)
		}
		load := ActorLoadSnapshot{Inventory: ActorLoad{Present: true, OwnWeight: 7, ContainerPresent: true, InsertIndex: 10000, Accumulator: 3},
			Load: 10, Capacity: 31, Speed: 20, Movement: HumanMovement{Present: true, RawSpeed: 20, NativeSpeed: 20, Load: 10, Capacity: 31}}
		if err := w.ImportOriginalActorStock([]OriginalActorStock{{ID: 1, LoadState: &load,
			Carried: []ItemStack{StackItem(PlainItem(0x0e01), 1), StackItem(PlainItem(0x0e02), 1), StackItem(PlainItem(0x0e03), 1)}}}); err != nil {
			t.Fatal(err)
		}
		order, ok := w.OrderMapPickup(1, CellPoint{X: 9, Y: 4}, 1)
		if !ok {
			t.Fatalf("second %v: the map pickup was not admitted", second)
		}
		Step(w, []Command{order})
		index, want := w.entities[0].ActorLoad.InsertIndex, uint32(1)
		if index != want {
			t.Fatalf("second %v: insert index after the order = %d, want %d", second, index, want)
		}
		back := worldRoundTripForTest(t, w)
		for k := 0; k < 400 && len(w.Sacks()) != 0; k++ {
			Step(w, nil)
			Step(back, nil)
			if w.Hash() != back.Hash() {
				t.Fatal("the SAV cut during the walk continues differently")
			}
		}
		codes, _ := w.Carried(1)
		pack := []uint16{0x0e01, 0x0e04, 0x0e02, 0x0e03}
		if len(w.Sacks()) != 0 || !slices.Equal(codes, pack) || w.entities[0].ActorLoad.InsertIndex != want {
			t.Fatalf("sacks %d pack %x index %d, want none, %x, %d", len(w.Sacks()), codes, w.entities[0].ActorLoad.InsertIndex, pack, want)
		}
	}
}

// An actor with no load record keeps its map pickup's index through the SAV and
// after the take; an older save holds it on the pending pickup.
func TestAMapPickupCarriesItsSlotWithoutALoad(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		w, err := NewStockedWorld(1, Bounds{Width: 32, Height: 32}, ModeCanonical, Terrain{},
			[]Entity{{ID: 1, X: 4, Y: 4, HP: 100, MaxHP: 100, Speed: 20}}, nil, Relations{},
			[]Sack{{X: 9, Y: 4, Items: []uint16{0x0e04}}},
			[]Stock{{ID: 1, Items: []uint16{0x0e01, 0x0e02, 0x0e03}}})
		if err != nil {
			t.Fatal(err)
		}
		if err := w.DeclareItemWeights([]ItemWeight{{Code: 0x0e01, Weight: 1}, {Code: 0x0e02, Weight: 1}, {Code: 0x0e03, Weight: 1}, {Code: 0x0e04, Weight: 1}}); err != nil {
			t.Fatal(err)
		}
		if w.entities[0].ActorLoad.Present || len(w.carried[0]) != 3 {
			t.Fatal("the actor with no load record does not carry three items")
		}
		order, ok := w.OrderMapPickup(1, CellPoint{X: 9, Y: 4}, 1)
		if !ok {
			t.Fatalf("legacy %v: the map pickup was not admitted", legacy)
		}
		Step(w, []Command{order})
		if p := w.entities[0].PendingOrder; p.Kind != PendingPickup || w.PackIndex(1).Field(NewPackIndex) != 1 {
			t.Fatalf("legacy %v: pending pickup %+v, pack index %d, want 1", legacy, p, w.PackIndex(1))
		}
		back := worldRoundTripForTest(t, w)
		if legacy {
			back.entities[0].PackIndex = 0
			back.entities[0].PendingOrder.Slotted, back.entities[0].PendingOrder.Slot = true, 1
			back = worldRoundTripForTest(t, back)
		}
		for k := 0; k < 400 && len(w.Sacks()) != 0; k++ {
			Step(w, nil)
			Step(back, nil)
			if !legacy && w.Hash() != back.Hash() {
				t.Fatal("the SAV cut during the walk continues differently")
			}
		}
		if len(w.Sacks()) != 0 {
			t.Fatalf("legacy %v: the sack was not taken", legacy)
		}
		codes, _ := back.Carried(1)
		pack := []uint16{0x0e01, 0x0e04, 0x0e02, 0x0e03}
		if !slices.Equal(codes, pack) || !legacy && back.PackIndex(1) != PackIndexOf(1) {
			t.Fatalf("legacy %v: pack %x index %d, want %x", legacy, codes, back.PackIndex(1), pack)
		}
	}
}
