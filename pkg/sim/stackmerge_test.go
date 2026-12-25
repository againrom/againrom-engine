package sim

import "testing"

func TestStackMergePickupCountAndWeight(t *testing.T) {
	const code = uint16(0x0e01)
	const weight = int32(7)
	for _, tc := range []struct {
		name   string
		second bool
	}{
		{"first game", false},
		{"second game", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var s *Script
			if tc.second {
				s = secondGameScript(t, nil, nil, nil)
			} else {
				var err error
				s, err = NewScript(nil, nil, nil)
				if err != nil {
					t.Fatal(err)
				}
			}
			w, err := NewStockedWorld(1, cyBounds, ModeCanonical, Terrain{},
				[]Entity{{ID: 1, X: 3, Y: 3, Owner: 5, HP: 100, MaxHP: 100, Speed: 20}},
				s, Relations{}, []Sack{{X: 3, Y: 3, Items: []uint16{code}}}, nil)
			if err != nil {
				t.Fatalf("NewStockedWorld: %v", err)
			}
			if err := w.DeclareItemWeights([]ItemWeight{{Code: code, Weight: weight}}); err != nil {
				t.Fatalf("DeclareItemWeights: %v", err)
			}
			load := ActorLoadSnapshot{
				Inventory: ActorLoad{Present: true, ContainerPresent: true},
				Capacity:  100,
				Speed:     20,
				Movement:  HumanMovement{Present: true, RawSpeed: 20, NativeSpeed: 20, Capacity: 100},
			}
			if err := w.ImportOriginalActorStock([]OriginalActorStock{{
				ID:        1,
				Carried:   []ItemStack{StackItem(PlainItem(code), 65535)},
				LoadState: &load,
			}}); err != nil {
				t.Fatalf("ImportOriginalActorStock: %v", err)
			}
			before := w.entities[0].ActorLoad.Accumulator
			if err := w.TakeSack(1, 3, 3); err != nil {
				t.Fatalf("TakeSack: %v", err)
			}
			stacks := w.carried[0]
			if len(stacks) != 1 || stacks[0].Code != code || stacks[0].Count != 65536 {
				t.Fatalf("carried stacks = %+v, want code %#x count 65536", stacks, code)
			}
			if got := w.entities[0].ActorLoad.Accumulator - before; got != weight {
				t.Fatalf("accumulator grew by %d, want %d", got, weight)
			}
		})
	}
}
