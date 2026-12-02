package sim

import "slices"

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
func PlanPackDrag(pack []ItemStack, source, target int, whole bool, construct func(ItemInstance) ItemInstance) (PackDragPlan, bool) {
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
		form, join := EffectiveJoin(held.Instance(), incoming.Instance(), construct)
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
	plan, ok := PlanPackDrag(w.carried[i], source, target, whole, construct)
	if !ok {
		return
	}
	n := w.sourceMutationCopy(i)
	before := n.beginLoadMutation(i)
	if !plan.Merge {
		n.carried[i] = MovePackElement(n.carried[i], source, plan.Target)
	} else {
		held := w.carried[i][plan.Target]
		all := plan.Count == w.carried[i][source].Count
		item, ok := n.takeCarriedObject(i, source, all)
		if !ok {
			return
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
			return
		}
	}
	if n.finishLoadMutation(i, before) && n.savedMutationValid() {
		*w = n
	}
}
