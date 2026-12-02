package sim

import (
	"reflect"
	"testing"
)

// A whole element is taken out and inserted at the destination's place, one
// past the pack at its end; the elements between shift by one (ITEM-269,
// ITEM-271, R2-ENGINE-2338).
func TestRearrangeCarriedInsertsAtTheDestination(t *testing.T) {
	const first = 0x1101
	bow := func(mark uint16) ItemStack {
		v := packMergeBow
		v.Code = first + mark
		return StackItem(v, 1)
	}
	for _, bound := range []bool{false, true} {
		for _, dialect := range []ScriptDialect{ScriptROM1, ScriptROM2} {
			for _, tc := range []struct {
				source, target int
				want           []uint32
			}{
				{0, 2, []uint32{2, 3, 1, 4}},
				{3, 1, []uint32{1, 4, 2, 3}},
				{0, 3, []uint32{2, 3, 4, 1}},
				{1, 9, []uint32{1, 3, 4, 2}},
				{2, 0, []uint32{3, 1, 2, 4}},
			} {
				w := effectiveMergeWorld(t, true, bound, []ItemStack{bow(1), bow(2), bow(3), bow(4)}, nil)
				w.game = newGameProfile(dialect)
				w.rearrangeCarried(0, tc.source, tc.target, true)
				var got []uint32
				for _, s := range w.carried[0] {
					got = append(got, uint32(s.Code-first))
				}
				if !reflect.DeepEqual(got, tc.want) || !w.savedMutationValid() {
					t.Errorf("bound=%v move %d to %d: %v, want %v", bound, tc.source, tc.target, got, tc.want)
				}
			}
		}
	}
}

func TestRearrangeCarriedJoinsTheFirstEqualElement(t *testing.T) {
	for _, bound := range []bool{false, true} {
		for _, whole := range []bool{false, true} {
			w := effectiveMergeWorld(t, true, bound, []ItemStack{StackItem(packMergeBow, 3), StackItem(packMergeBuiltBow(false), 2), StackItem(packMergeBow, 4)}, nil)
			before := cloneStacks(w.carried[0])
			Step(w, []Command{RearrangeCarried(7, 1, 2, whole)})
			pack, _ := w.CarriedStacks(7)
			n := uint32(1)
			if whole {
				n = 2
			}
			last := len(pack) - 1
			if !reflect.DeepEqual(pack[last], before[2]) || pack[0].Count != 3+n || pack[0].ObjectID != before[0].ObjectID || !ItemEqual(pack[0].Instance(), before[0].Instance()) {
				t.Fatalf("bound=%v whole=%v merge = %+v, want it in the first equal element", bound, whole, pack)
			}
			if !whole && (pack[1].Count != 1 || pack[1].ObjectID != before[1].ObjectID) {
				t.Fatalf("partial source = %+v", pack[1])
			}
			if !w.savedMutationValid() {
				t.Fatal("invalid saved objects after merge")
			}
		}
	}
}

func TestRearrangeCarriedUnequalQuantityAndIdentity(t *testing.T) {
	for _, bound := range []bool{false, true} {
		for _, count := range []uint32{1, 3} {
			for _, whole := range []bool{false, true} {
				w := effectiveMergeWorld(t, true, bound, []ItemStack{StackItem(packMergeBow, count), StackItem(packMergeBlockBow(), 2)}, nil)
				before := cloneStacks(w.carried[0])
				Step(w, []Command{RearrangeCarried(7, 0, 1, whole)})
				want := cloneStacks(before)
				if whole || count == 1 {
					want[0], want[1] = want[1], want[0]
				}
				if !reflect.DeepEqual(w.carried[0], want) || !w.savedMutationValid() {
					t.Fatalf("bound=%v count=%d whole=%v swap = %+v want %+v", bound, count, whole, w.carried[0], want)
				}
			}
		}
	}
}

func TestDropCarriedStackPreservesAllUnits(t *testing.T) {
	for _, bound := range []bool{false, true} {
		w := effectiveMergeWorld(t, true, bound, []ItemStack{StackItem(packMergeBow, 4)}, nil)
		id := w.carried[0][0].ObjectID
		Step(w, []Command{DropCarriedStack(7, 0, CellPoint{X: 2, Y: 2})})
		if len(w.carried[0]) != 0 || len(w.sacks) != 1 || len(w.sacks[0].ItemInstances) != 4 || !w.savedMutationValid() {
			t.Fatalf("bound=%v pack=%+v sacks=%+v", bound, w.carried[0], w.sacks)
		}
		for _, item := range w.sacks[0].ItemInstances {
			if item.ObjectID != id || item.Code != packMergeBow.Code {
				t.Fatalf("whole drop changed identity: %+v", item)
			}
		}
	}
}

func TestRearrangeCarriedRefusesQuantityOverflow(t *testing.T) {
	w := effectiveMergeWorld(t, true, false, []ItemStack{StackItem(packMergeBow, 1), StackItem(packMergeBow, ^uint32(0))}, nil)
	before := cloneStacks(w.carried[0])
	Step(w, []Command{RearrangeCarried(7, 0, 1, true)})
	if !reflect.DeepEqual(w.carried[0], before) {
		t.Fatal("overflow changed carried quantities", w.carried[0])
	}
}
