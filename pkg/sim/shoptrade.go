package sim

import (
	"slices"

	"againrom/pkg/itemvalue"
)

func loadedWordJoins(stack ItemStack) bool {
	_, ok := itemvalue.Join(stack.LoadedWord.Halves())
	return ok
}

// TradeCarried applies one Shop deal to hero's pack and its owner's purse as
// one atomic operation that advances no clock, the rule UseCarriedPotion and
// CheatAddItem follow. Each sold value names a pack element in CarriedStacks
// order and takes one unit from it; each bought stack joins the pack as a
// pickup does; the purse then holds purse. A refused part leaves the world
// unchanged and reports false.
func (w *World) TradeCarried(hero EntityID, sold []int, bought []ItemStack, purse int64) bool {
	return w.tradeCarriedLearning(hero, sold, bought, purse, nil, nil)
}

// tradeCarriedLearning is TradeCarried plus the spells the hero read from books
// in the Shop: each is learned as KindReadBook learns it, and a spell the hero
// cannot learn refuses the whole deal.
func (w *World) tradeCarriedLearning(hero EntityID, sold []int, bought []ItemStack, purse int64, learned []uint16, drunk []ItemStack) bool {
	i := indexOfEntity(w.entities, hero)
	if i < 0 || w.entities[i].Owner >= w.players() || !w.hasActorContainer(i) || !w.sourceMutationReady(i) {
		return false
	}
	for _, stack := range bought {
		if stack.ObjectID != 0 || stack.Code == 0 || stack.Count == 0 || stack.Count > 65535 || len(stack.Effects) > 4096 || stack.Instance().ValidateWeight() != nil || !loadedWordJoins(stack) {
			return false
		}
	}
	if len(bought) > 0 && !w.cheatHoldingCapacity(bought, nil, false) {
		return false
	}
	order := slices.Clone(sold)
	slices.Sort(order)
	slices.Reverse(order)
	for k := 0; k < len(order); {
		index, run := order[k], 1
		for k+run < len(order) && order[k+run] == index {
			run++
		}
		if index < 0 || index >= len(w.carried[i]) || uint64(w.carried[i][index].Count) < uint64(run) {
			return false
		}
		k += run
	}
	n := w.sourceMutationCopy(i)
	for _, spell := range learned {
		reader := EntityBookReader(n.entities[i], n.SpellGame(), n.spells)
		if !ReadBookSpell(&reader, spell, n.spells, func(BookReader) bool { return true }) {
			return false
		}
		n.entities[i].Book, n.entities[i].KnownSpells = reader.Book, reader.Known
		n.refreshSavedBookRoots(i)
	}
	for _, stack := range drunk {
		if stack.Count != 1 || !UsablePotion(stack.Instance()) {
			return false
		}
		at, ok := n.addCarriedUnmerged(i, stack)
		if !ok || !n.applyPotion(i, at, stack.Instance()) {
			return false
		}
	}
	before := n.beginLoadMutation(i)
	for _, index := range order {
		item, ok := n.takeCarriedObject(i, index, false)
		if !ok || (item.ObjectID != 0 && n.savedObjects.Dispose(item.ObjectID) != nil) {
			return false
		}
	}
	for _, stack := range bought {
		if !n.addCarried(i, stack) {
			return false
		}
	}
	if !n.finishLoadMutation(i, before) || !n.savedMutationValid() {
		return false
	}
	n.purses[n.entities[i].Owner] = purse
	if len(bought) > 0 {
		n.publishHumanActorItems(i, false)
	}
	*w = n
	return true
}

// WearStep is one change of the body a Shop page made: the pack unit equal to
// Item goes on in Slot, taking the item in Displace off to the pack when
// Displace is not zero, or, with Off set, the item in Slot comes off to the
// pack.
type WearStep struct {
	Item           ItemInstance
	Slot, Displace int
	Off            bool
}

// WearCarried applies one Shop deal's body changes to hero as one atomic
// operation that advances no clock, the rule TradeCarried follows. The bought
// stacks join the pack first, so a step may wear what the deal just bought;
// the steps then run in order. A refused part, or a step that does not leave
// its item in its slot, leaves the world unchanged and reports false.
func (w *World) WearCarried(hero EntityID, bought []ItemStack, steps []WearStep) bool {
	i := indexOfEntity(w.entities, hero)
	if i < 0 || w.entities[i].Owner >= w.players() || !w.hasActorContainer(i) || !w.sourceMutationReady(i) {
		return false
	}
	for _, stack := range bought {
		if stack.ObjectID != 0 || stack.Code == 0 || stack.Count == 0 || stack.Count > 65535 || len(stack.Effects) > 4096 || stack.Instance().ValidateWeight() != nil || !loadedWordJoins(stack) {
			return false
		}
	}
	if len(bought) > 0 && !w.cheatHoldingCapacity(bought, nil, false) {
		return false
	}
	n := w.sourceMutationCopy(i)
	before := n.beginLoadMutation(i)
	for _, stack := range bought {
		if !n.addCarried(i, stack) {
			return false
		}
	}
	if !n.finishLoadMutation(i, before) {
		return false
	}
	for _, s := range steps {
		if s.Slot < 1 || s.Slot > 255 {
			return false
		}
		if s.Off {
			if n.WornAt(hero, s.Slot).Empty() {
				return false
			}
			n.unequip(i, s.Slot)
			n.reclassAfterEquipment(i, false)
			if !n.WornAt(hero, s.Slot).Empty() {
				return false
			}
			continue
		}
		index := carriedUnit(n.carried[i], s.Item)
		if index < 0 {
			return false
		}
		n.equip(i, index, s.Slot, s.Displace)
		n.reclassAfterEquipment(i, false)
		if got := n.WornAt(hero, s.Slot); got.Code != s.Item.Code || got.Own != s.Item.Own {
			return false
		}
	}
	if !n.savedMutationValid() {
		return false
	}
	if len(bought) > 0 {
		n.publishHumanActorItems(i, false)
	}
	*w = n
	return true
}
