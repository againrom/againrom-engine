package sim

import "testing"

func TestStackMergeCountRules(t *testing.T) {
	cases := []struct {
		name            string
		rule            stackCountRule
		held, add, want uint32
	}{
		{"full 65535+1", stackCountFull, 65535, 1, 65536},
		{"full wraps at 32 bits", stackCountFull, ^uint32(0), 1, 0},
		{"word 65535+1", stackCountWord, 65535, 1, 0},
		{"word 40000+40000", stackCountWord, 40000, 40000, 14464},
		{"word 1+2", stackCountWord, 1, 2, 3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := mergeStackCount(tc.rule, tc.held, tc.add); got != tc.want {
				t.Fatalf("mergeStackCount(%d, %d, %d) = %d, want %d", tc.rule, tc.held, tc.add, got, tc.want)
			}
		})
	}
}

func TestStackMergePickupCountAndWeight(t *testing.T) {
	const code = uint16(0x0e01)
	const weight = int32(7)
	for _, tc := range []struct {
		name      string
		second    bool
		wantCount uint32
	}{
		{"first game", false, 65536},
		{"second game", true, 0},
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
			if len(stacks) != 1 || stacks[0].Code != code || stacks[0].Count != tc.wantCount {
				t.Fatalf("carried stacks = %+v, want code %#x count %d", stacks, code, tc.wantCount)
			}
			if got := w.entities[0].ActorLoad.Accumulator - before; got != weight {
				t.Fatalf("accumulator grew by %d, want %d", got, weight)
			}
		})
	}
}
