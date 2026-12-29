package sim

import (
	"iter"

	"againrom/pkg/herokind"
	"againrom/pkg/intmath"
)

const EquipSlots = herokind.EquipSlots

func Worn[T any](places *[EquipSlots]T, extra ...WearPosition[T]) iter.Seq2[int, T] {
	return wornInOrder(places, slotWeapon, extra...)
}

func wornInOrder[T any](places *[EquipSlots]T, firstHand int, extra ...WearPosition[T]) iter.Seq2[int, T] {
	return func(yield func(int, T) bool) {
		for i := range places {
			slot := i
			if firstHand == slotSecond && i <= slotSecond {
				slot = slotSecond - i
			}
			if !yield(slot, places[slot]) {
				return
			}
		}
		for _, p := range extra {
			if !yield(p.Slot-1, p.Item) {
				return
			}
		}
	}
}

// StartingWeapon supplies the pack operation for a weapon drawn in an empty hand.
// Spent retires that fallback only after the equipment change succeeds.
type StartingWeapon struct {
	Pack  func(*World) (int, bool)
	Wear  bool
	Spent func()
}

type StartingWeaponRule func(EntityID) StartingWeapon

func (w *World) SetStartingWeaponRule(rule StartingWeaponRule) { w.startingWeapon = rule }

func (w *World) spendStartingWeapon(id EntityID) {
	if w.startingWeapon != nil {
		if start := w.startingWeapon(id); start.Spent != nil {
			start.Spent()
		}
	}
}

type EquipmentDisplacementRule func(slot int, item ItemInstance, worn [EquipSlots]ItemInstance) int

func (w *World) SetEquipmentDisplacementRule(rule EquipmentDisplacementRule) {
	w.equipmentDisplacement = rule
}

func (w *World) ReceiveStockItem(id EntityID, item ItemInstance, slot, displace int, use bool, retained ...ItemInstance) bool {
	i := indexOfEntity(w.entities, id)
	if i < 0 || item.Empty() || w.savedObjects != nil || w.entities[i].ActorLoad.Present {
		return false
	}
	index, ok := w.addCarriedUnmerged(i, StackItem(item, 1))
	if !ok {
		return false
	}
	if use {
		if item.Kind == 3 {
			w.usePotion(i, index)
		} else if slot > 0 && (slot <= EquipSlots || w.positionRule != nil) {
			held := w.wornItem(i, slot)
			w.equip(i, index, slot, displace, retained...)
			// A weapon put on or taken off derives the wearer, and so does
			// an item's effect (UNIT-351, UNIT-764).
			if slot == slotWeapon+1 || displace == slotWeapon+1 || len(item.Effects)+len(held.Effects) != 0 {
				w.deriveAuthored(i)
			}
		}
		// The unit's making is no order: its pack is a new one.
		w.entities[i].PackIndex = 0
	}
	w.carried[i] = foldContainer(w.carried[i], w.SpellGame())
	w.recomputeLoad(i)
	return true
}

// AddArmourBlock adds a worn piece's armour block to a unit no rearm rebuilds
// (R2-ENGINE-4569).
func (w *World) AddArmourBlock(id EntityID, defence, absorption int32) {
	if i := indexOfEntity(w.entities, id); i >= 0 {
		e := &w.entities[i]
		e.Defence, e.Absorption = intmath.Add32(e.Defence, defence), intmath.Add32(e.Absorption, absorption)
		if e.Derived.Present {
			e.Derived.Defence, e.Derived.Absorption = intmath.Add32(e.Derived.Defence, defence), intmath.Add32(e.Derived.Absorption, absorption)
		}
	}
}

func (w *World) equip(i, cindex, slot, displace int, retained ...ItemInstance) bool {
	if cindex < 0 || cindex >= len(w.carried[i]) {
		return false
	}
	if key, target := w.addedPlace(i, w.carried[i][cindex].Instance()); key == "" && slot > EquipSlots ||
		key != "" && (slot != target || slot <= EquipSlots || displace != 0) {
		return false
	}
	if w.entities[i].ActorLoad.Source.Class != 0 {
		n := w.sourceMutationCopy(i)
		if n.sourceEquipCommand(i, cindex) && n.savedMutationValid() {
			*w = n
			w.clearFelled(i)
			return true
		}
		return false
	}
	if w.actorHasSavedItems(i) {
		n := w.sourceMutationCopy(i)
		if n.equipSavedNative(i, cindex, slot, displace) && n.savedMutationValid() {
			*w = n
			w.clearFelled(i)
			if slot == slotWeapon+1 {
				w.wearWorn(i, slot)
			}
			return true
		}
		return false
	}
	if !w.sourceMutationReady(i) {
		return false
	}
	if w.carried[i][cindex].Code == 0 || w.carried[i][cindex].Count == 0 {
		return false
	}
	if slot < 1 {
		return false
	}
	if displace < 0 || displace > EquipSlots || displace == slot {
		return false
	}
	before := w.beginLoadMutation(i)
	w.storeInsertIndex(i, uint32(cindex))
	item := w.carried[i][cindex].Instance()
	held := w.wornItem(i, slot)
	var other ItemInstance
	if displace != 0 {
		other = w.equipment[i][displace-1]
	}
	if !w.wearItem(i, slot, item) {
		return false
	}
	w.applyEquipmentItemState(&w.entities[i], held, item, w.spells, w.damageObservation)
	if slot == slotWeapon+1 {
		syncWeaponItem(&w.entities[i], item)
	}
	w.takeOffWorn(i, slot, &held)
	if w.carried[i][cindex].Count > 1 {
		w.carried[i][cindex].Count--
	} else {
		w.carried[i] = append(w.carried[i][:cindex], w.carried[i][cindex+1:]...)
	}
	// The other hand's item goes back first, so the item the slot held stands
	// before it (ITEM-309, UNIT-362).
	if !other.Empty() {
		w.equipment[i][displace-1] = ItemInstance{}
		w.applyEquipmentItemState(&w.entities[i], other, ItemInstance{}, w.spells, w.damageObservation)
		if displace == slotWeapon+1 {
			syncWeaponItem(&w.entities[i], ItemInstance{})
		}
		w.takeOffWorn(i, displace, &other)
		w.addCarried(i, StackItem(other, 1))
	}
	if !held.Empty() {
		w.addCarried(i, StackItem(held, 1))
	}
	w.finishLoadMutation(i, before)
	// An item replacement can remove more current health than its replacement
	// supplies. Normalize death only after the complete container/equipment move
	// so clearFelled drops the final loadout once and no later writer restores it.
	w.clearFelled(i)
	if slot == slotWeapon+1 {
		w.wearWorn(i, slot)
	}
	if len(retained) > 0 && StackStateEqual(StackItem(item, 1), StackItem(retained[0], 1)) {
		// A materialized row item keeps its constructor value.
		if slot <= EquipSlots {
			w.equipment[i][slot-1] = retained[0].Clone()
		} else {
			w.wearItem(i, slot, retained[0].Clone())
		}
	}
	return true
}

// unequip is the unequip command's own act (0151, defect 4): equipment slot
// slot's code moves back into i's container as one unit, and the slot is
// left at the zero code — equip's own spelling of empty.
//
// TWO THINGS REFUSE IT, each leaving i's equipment and container
// byte-for-byte what they were: slot outside 1 to 12, and a slot already at
// the zero code — there is nothing to take off.
//
// The item joins the pack through addCarried: it merges into an equal
// element, or enters at the pack's insert index. The container has no
// capacity limit, so once the slot holds a real code this move always
// succeeds. Taking off slot 1 leaves a worn slot-2 shield where it is: a
// shield is worn on its own.
//
// Current item state and represented raw history move here. The complete
// combat sheet recompute remains the caller's responsibility.
func (w *World) unequip(i, slot int) {
	if w.entities[i].ActorLoad.Source.Class != 0 {
		n := w.sourceMutationCopy(i)
		if _, ok := n.sourceUnequipCommand(i, slot, true); ok && n.savedMutationValid() {
			*w = n
			w.clearFelled(i)
		}
		return
	}
	if w.actorHasSavedItems(i) {
		n := w.sourceMutationCopy(i)
		if n.unequipSavedNative(i, slot) && n.savedMutationValid() {
			*w = n
			w.clearFelled(i)
		}
		return
	}
	if !w.sourceMutationReady(i) {
		return
	}
	if slot < 1 || slot > lastWornSlot || !w.hasActorContainer(i) {
		return
	}
	item := w.wornItem(i, slot)
	if item.Empty() {
		return
	}
	before := w.beginLoadMutation(i)
	w.clearWorn(i, slot)
	w.applyEquipmentItemState(&w.entities[i], item, ItemInstance{}, w.spells, w.damageObservation)
	if slot == slotWeapon+1 {
		syncWeaponItem(&w.entities[i], ItemInstance{})
	}
	w.takeOffWorn(i, slot, &item)
	w.addCarried(i, StackItem(item, 1))
	w.finishLoadMutation(i, before)
	w.clearFelled(i)
}

func (w *World) beforeScriptEquipment(i int) ScriptEquipment {
	id := w.entities[i].ID
	return ScriptEquipment{Unit: id, Worn: cloneEquipment(w.equipment[i]), Positions: w.Positions(id)}
}

func (w *World) scriptWear(in ScriptInstant) {
	i, k, ok := w.scriptPackItem(in)
	if !ok || !w.entities[i].Humanoid || !w.entities[i].Alive() {
		return
	}
	item := w.carried[i][k].Instance()
	slot := w.wearTarget(i, item).Slot
	if slot <= 0 || w.wornItem(i, slot).innateWeapon() {
		return
	}
	displace := 0
	if rule := w.equipmentDisplacement; rule != nil && (slot == 1 || slot == 2) {
		displace = rule(slot, item, w.equipment[i])
	}
	if w.entities[i].ActorLoad.Source.Class != 0 {
		// A loaded actor resolves the destination and the other hand itself.
		constructed := w.sourceConstructItem(item)
		if actual, ok := w.sourceWearSlot(i, constructed); !ok || actual != slot {
			return
		}
		if slot == 2 && !sourceAllowsShield(w.equipment[i][0]) && w.equipment[i][0].innateWeapon() {
			return
		}
	}
	if displace > 0 && w.wornItem(i, displace).innateWeapon() {
		return
	}
	before := w.beforeScriptEquipment(i)
	var start StartingWeapon
	if w.startingWeapon != nil && (slot == 1 || slot == 2) {
		start = w.startingWeapon(before.Unit)
	}
	if slot == 2 && before.Worn[0].Empty() && start.Pack != nil {
		n := w.sourceMutationCopy(i)
		n.fallHeld = true
		index, ok := start.Pack(&n)
		if !ok || start.Wear && !n.equip(i, index, 1, 0) {
			return
		}
		// Putting on the weapon can move the selected shield in the pack.
		_, shield, found := n.scriptPackItem(in)
		if !found || !n.entities[i].Alive() || !n.equip(i, shield, slot, displace) {
			return
		}
		n.fallHeld = w.fallHeld
		*w = n
		w.clearFelled(i)
	} else if !w.equip(i, k, slot, displace) {
		return
	}
	if start.Spent != nil && (slot == 1 || start.Pack != nil || !before.Worn[0].Empty()) {
		start.Spent()
	}
	w.castObservation.recordScriptEquipment(before)
	w.reclassAfterEquipment(i, true)
}

// undress is the undress action (DIV-6908): unit i's worn things go to its
// pack in worn order, each by the unequip an order runs. A creature, which
// has no doll, and a unit that is not alive keep theirs; a weapon that is
// part of the body stays, as death leaves it. A unit an item's loss fells
// stops there.
func (w *World) undress(i int) {
	if !w.entities[i].Humanoid || !w.entities[i].Alive() {
		return
	}
	before := w.beforeScriptEquipment(i)
	for at := range Worn(&before.Worn, before.Positions...) {
		if !w.entities[i].Alive() {
			break
		}
		if item := w.WornAt(w.entities[i].ID, at+1); !item.Empty() && !item.innateWeapon() {
			w.unequip(i, at+1)
		}
	}
	if !before.Worn[0].Empty() && w.equipment[i][0].Empty() {
		w.spendStartingWeapon(before.Unit)
	}
	w.castObservation.recordScriptEquipment(before)
	if equipmentCodes(before.Worn) != equipmentCodes(w.equipment[i]) {
		w.reclassAfterEquipment(i, true)
	}
}

// Equipped returns id's twelve equipment slots, in slot order, as a copy —
// Carried's own reason: mutating the result reaches nothing. UNLIKE Carried
// it costs no fresh append to get that guarantee, because [EquipSlots]uint16
// is an ARRAY: Go copies one by assignment, so returning w.equipment[i]
// directly is already the copy the guarantee asks for. The second result is
// false when id names no entity this world holds, and the first is then the
// zero array — every slot empty, which is indistinguishable from an entity
// this world does hold that has equipped nothing, on the same ground a
// felled entity's zero HP is not distinguishable from one built at zero: a
// caller that needs to tell the two apart asks Entities or Carried first.
func (w *World) Equipped(id EntityID) ([EquipSlots]uint16, bool) {
	i := indexOfEntity(w.entities, id)
	if i < 0 {
		return [EquipSlots]uint16{}, false
	}
	return equipmentCodes(w.equipment[i]), true
}

// EquippedItems returns the twelve complete instances as a deep copy.
func (w *World) EquippedItems(id EntityID) ([EquipSlots]ItemInstance, bool) {
	i := indexOfEntity(w.entities, id)
	if i < 0 {
		return [EquipSlots]ItemInstance{}, false
	}
	return cloneEquipment(w.equipment[i]), true
}
