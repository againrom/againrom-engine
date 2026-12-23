package sim

import (
	"errors"
	"slices"

	"againrom/pkg/rules"
)

// PackDragPlan is where a pack move ends: merged as Form into element Target
// of the pack before the move, or inserted at Target of the pack without the
// moved element.
type PackDragPlan struct {
	Merge  bool
	Target int
	Count  uint32
	Form   ItemInstance
}

// PlanPackDrag plans the move of element source, whole or one unit, to place
// target. The first equal element from the head takes it whatever the target;
// otherwise the whole element is taken out and inserted at target, below the
// first place at the head and past the last at the tail. One unit of a larger
// element that meets its own element first stays (ITEM-269, ITEM-271,
// R2-ENGINE-2338).
func PlanPackDrag(pack []ItemStack, source, target int, whole bool, game rules.SpellGame, construct func(ItemInstance) ItemInstance) (PackDragPlan, bool) {
	if source < 0 || source >= len(pack) || pack[source].Count == 0 || pack[source].Code == 0 {
		return PackDragPlan{}, false
	}
	incoming := pack[source]
	count := uint32(1)
	if whole {
		count = incoming.Count
	}
	for k, held := range pack {
		if k == source {
			if count != incoming.Count {
				return PackDragPlan{}, false
			}
			continue
		}
		if held.Count == 0 || held.Code == 0 {
			continue
		}
		form, join := EffectiveJoin(held.Instance(), incoming.Instance(), game, construct)
		if !join {
			continue
		}
		if held.ObjectID != 0 && held.ObjectID == incoming.ObjectID || uint64(held.Count)+uint64(count) > uint64(^uint32(0)) {
			return PackDragPlan{}, false
		}
		return PackDragPlan{Merge: true, Target: k, Count: count, Form: form}, true
	}
	target = max(0, min(target, len(pack)-1))
	return PackDragPlan{Target: target, Count: count}, target != source
}

// MovePackElement takes element source out of pack and inserts it at target.
func MovePackElement[T any](pack []T, source, target int) []T {
	moved := pack[source]
	return slices.Insert(slices.Delete(slices.Clone(pack), source, source+1), target, moved)
}

// PackDragStore applies a planned pack move to one store of stacks: the
// mission world, the town's item graph or the shown bag. Reorder inserts
// element source at place target of the pack without it; Merge joins source
// into element plan.Target as plan.Form.
type PackDragStore interface {
	Reorder(source, target int) error
	Merge(source int, plan PackDragPlan) error
}

// ExecutePackDrag is the one executor of a pack move: it plans the move over
// pack and hands the plan to store. It reports false, without touching the
// store, when the plan refuses the move.
func ExecutePackDrag(pack []ItemStack, source, target int, whole bool, game rules.SpellGame, construct func(ItemInstance) ItemInstance, store PackDragStore) (bool, error) {
	plan, ok := PlanPackDrag(pack, source, target, whole, game, construct)
	if !ok {
		return false, nil
	}
	if !plan.Merge {
		return true, store.Reorder(source, plan.Target)
	}
	return true, store.Merge(source, plan)
}

var errCarriedMerge = errors.New("carried pack merge refused")

// carriedPackStore is the mission world's store: it moves in a copy of the
// world that replaces it only when the load mutation closes.
type carriedPackStore struct {
	w      *World
	i      int
	n      World
	before loadMutation
}

func (s *carriedPackStore) begin() {
	s.n = s.w.sourceMutationCopy(s.i)
	s.before = s.n.beginLoadMutation(s.i)
}

func (s *carriedPackStore) Reorder(source, target int) error {
	s.begin()
	s.n.carried[s.i] = MovePackElement(s.n.carried[s.i], source, target)
	return nil
}

func (s *carriedPackStore) Merge(source int, plan PackDragPlan) error {
	s.begin()
	n, i := &s.n, s.i
	held := s.w.carried[i][plan.Target]
	all := plan.Count == s.w.carried[i][source].Count
	item, ok := n.takeCarriedObject(i, source, all)
	if !ok {
		return errCarriedMerge
	}
	target := plan.Target
	if all && source < target {
		target--
	}
	v := StackItem(plan.Form, item.Count)
	v.ObjectID = item.ObjectID
	if held.ObjectID != 0 && item.ObjectID != 0 {
		ok = n.mergeBoundIntoHeld(i, target, item, v)
	} else {
		ok = n.mergeIntoHeld(i, target, v, 0)
	}
	if !ok {
		return errCarriedMerge
	}
	return nil
}

func (w *World) rearrangeCarried(i, source, target int, whole bool) {
	if !w.sourceMutationReady(i) {
		return
	}
	construct := func(v ItemInstance) ItemInstance {
		if len(w.mergeOperands) == 0 {
			return v
		}
		if built := w.sourceConstructItem(v); built.SourceEquipment.Class != 0 {
			return built
		}
		return constructItemWith(w.mergeOperands, v)
	}
	store := &carriedPackStore{w: w, i: i}
	planned, err := ExecutePackDrag(w.carried[i], source, target, whole, w.SpellGame(), construct, store)
	if !planned || err != nil {
		return
	}
	if store.n.finishLoadMutation(i, store.before) && store.n.savedMutationValid() {
		*w = store.n
	}
}
