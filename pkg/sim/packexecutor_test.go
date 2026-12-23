package sim

import (
	"reflect"
	"slices"
	"testing"
)

// plainPackStore applies a plan to bare stacks, the reference the world's
// store is compared with.
type plainPackStore struct{ pack []ItemStack }

func (s *plainPackStore) Reorder(source, target int) error {
	s.pack = MovePackElement(s.pack, source, target)
	return nil
}

func (s *plainPackStore) Merge(source int, plan PackDragPlan) error {
	s.pack[plan.Target].Count += plan.Count
	s.pack[source].Count -= plan.Count
	if s.pack[source].Count == 0 {
		s.pack = slices.Delete(s.pack, source, source+1)
	}
	return nil
}

type countedPackStore struct{ reorders, merges int }

func (s *countedPackStore) Reorder(int, int) error        { s.reorders++; return nil }
func (s *countedPackStore) Merge(int, PackDragPlan) error { s.merges++; return nil }

func packCodesCounts(pack []ItemStack) [][2]uint32 {
	var out [][2]uint32
	for _, s := range pack {
		out = append(out, [2]uint32{uint32(s.Code), s.Count})
	}
	return out
}

// One plan driven through the plain store and the mission world's store ends
// in the same stacks, and a refused plan touches no store.
func TestExecutePackDragStoresAgree(t *testing.T) {
	bow := func(code uint16, n uint32) ItemStack {
		v := packMergeBow
		v.Code = code
		return StackItem(v, n)
	}
	pack := []ItemStack{bow(0x1101, 2), bow(0x1102, 3), bow(0x1101, 1), bow(0x1104, 4)}
	for source := range pack {
		for target := -1; target <= len(pack); target++ {
			for _, whole := range []bool{false, true} {
				w := effectiveMergeWorld(t, true, false, cloneStacks(pack), nil)
				plain := &plainPackStore{pack: cloneStacks(pack)}
				planned, err := ExecutePackDrag(pack, source, target, whole, bookFirstGame, func(v ItemInstance) ItemInstance { return v }, plain)
				if err != nil {
					t.Fatal(err)
				}
				w.rearrangeCarried(0, source, target, whole)
				if !planned {
					if !reflect.DeepEqual(packCodesCounts(w.carried[0]), packCodesCounts(pack)) {
						t.Errorf("refused move %d to %d whole=%v changed the world", source, target, whole)
					}
					continue
				}
				if got, want := packCodesCounts(w.carried[0]), packCodesCounts(plain.pack); !reflect.DeepEqual(got, want) {
					t.Errorf("move %d to %d whole=%v: world %v, plain %v", source, target, whole, got, want)
				}
			}
		}
	}
	var counted countedPackStore
	if planned, _ := ExecutePackDrag(pack, 9, 0, true, bookFirstGame, func(v ItemInstance) ItemInstance { return v }, &counted); planned || counted != (countedPackStore{}) {
		t.Errorf("refused plan reached the store: %+v", counted)
	}
}
