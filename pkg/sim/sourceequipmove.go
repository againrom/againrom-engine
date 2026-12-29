package sim

import (
	"encoding/binary"
	"fmt"
	"sort"

	"againrom/pkg/intmath"
	"againrom/pkg/shopstock"
)

// Only native code-constructed items without an explicit saved weight may
// acquire fresh constructor operands. A saved BaseItem with an equipment-like
// appearance remains that BaseItem, and a retained Weapon is never refilled.
func (w *World) sourceConstructItem(item ItemInstance) ItemInstance {
	return constructItemWith(w.itemWeights, item)
}

// bindConstructedRow gives a plain row the operands of the item being worn;
// a row that does not construct to it is stale.
func (w *World) bindConstructedRow(item ItemInstance) bool {
	row := w.savedObjects.item(item.ObjectID)
	if item.ObjectID == 0 || row == nil || row.Value.WeightPresent || row.Value.SourceEquipment.Class != 0 {
		return true
	}
	built := StackItem(w.sourceConstructItem(row.Value.Instance()), row.Value.Count)
	if built.SourceEquipment.Class == 0 {
		return true
	}
	if !StackStateEqual(built, w.savedObjects.stackForItem(item)) {
		return false
	}
	before := row.Value.Clone()
	err := w.savedObjects.mutate(func(r *SavedObjects) error {
		row := r.item(item.ObjectID)
		if row == nil {
			return fmt.Errorf("sim: constructed Item row is absent")
		}
		row.Value, row.Token.T0C = built.Clone(), built.SourceEquipment.DefinitionRow
		return nil
	})
	return err == nil && w.syncSavedItemViews(item.ObjectID, before, -1)
}

// constructItemWith fills a plain item from the constructor row ws holds for
// its code, or returns it unchanged.
func constructItemWith(ws []ItemWeight, item ItemInstance) ItemInstance {
	if item.WeightPresent || item.SourceEquipment.Class != 0 {
		return item
	}
	i := sort.Search(len(ws), func(i int) bool { return ws[i].Code >= item.Code })
	if i == len(ws) || ws[i].Code != item.Code || ws[i].Constructor.Class == 0 {
		return item
	}
	item.SourceEquipment = ws[i].Constructor
	item.WeightPresent, item.Weight = true, ws[i].Weight
	item.Kind = 1
	if item.SourceEquipment.Class == SourceWeapon {
		item.Kind = 2
	}
	return item
}

// EquipSourceCarried runs the ordinary source command without advancing a
// clock. Town uses the same ordered producer as mission KindEquip. A refusal
// commits neither an item prefix nor any intermediate derive.
func (w *World) EquipSourceCarried(id EntityID, index int, operations ...SourceEquipmentOperation) bool {
	trace, operation, ok := w.sourceEquipmentOperation(id, nil, operations)
	if !ok {
		return false
	}
	i := indexOfEntity(w.entities, id)
	if i < 0 || w.entities[i].ActorLoad.Source.Class == 0 {
		return false
	}
	n := w.sourceMutationCopy(i)
	if !n.sourceEquipCommandTraced(i, index, trace) || !n.savedMutationValid() {
		return false
	}
	*w = n
	operation.publish(trace, 0)
	return true
}

// EquipSourceItem attaches an item owned outside this actor's container.
// No invented take/insert pair changes the source accumulator before attach.
func (w *World) EquipSourceItem(id EntityID, item ItemInstance, operations ...SourceEquipmentOperation) bool {
	trace, operation, ok := w.sourceEquipmentOperation(id, &item, operations)
	if !ok || len(operation.PackAliases) != 0 {
		return false
	}
	i := indexOfEntity(w.entities, id)
	if i < 0 || w.entities[i].ActorLoad.Source.Class == 0 || !w.sourceMutationReady(i) {
		return false
	}
	n := w.sourceMutationCopy(i)
	if item.ObjectID != 0 {
		if n.savedObjects == nil {
			return false
		}
		row := n.savedObjects.item(item.ObjectID)
		var handles []uint64
		if operation.SessionHandle != 0 {
			handles = []uint64{operation.SessionHandle}
		}
		handle := n.savedObjects.sessionHandle(item.ObjectID, handles...)
		if row == nil || handle == 0 {
			return false
		}
		if _, err := n.savedObjects.ImportExternal(handle, n.savedObjects.stackForItem(item)); err != nil {
			return false
		}
	}
	ticket := trace.take(SourceEquipmentExternal, 0, false)
	old, oldTicket, ok := n.sourceAttachEquipmentTraced(i, item.Clone(), trace, ticket)
	if !ok || !old.Empty() && !n.sourcePutCarriedTraced(i, old, trace, oldTicket) || !n.sourceEquipmentLoad(i, 0) || !n.savedMutationValid() {
		return false
	}
	*w = n
	operation.publish(trace, 0)
	return true
}

// UnequipSource returns the removed instance after its removal effects and
// owned-Spell teardown. toPack=false leaves that value to the caller (tray or
// ground).
func (w *World) UnequipSource(id EntityID, slot int, toPack bool, operations ...SourceEquipmentOperation) (ItemInstance, bool) {
	trace, operation, ok := w.sourceEquipmentOperation(id, nil, operations)
	if !ok || len(operation.PackAliases) != 0 {
		return ItemInstance{}, false
	}
	i := indexOfEntity(w.entities, id)
	if i < 0 || w.entities[i].ActorLoad.Source.Class == 0 {
		return ItemInstance{}, false
	}
	n := w.sourceMutationCopy(i)
	item, ok := n.sourceUnequipCommandTraced(i, slot, toPack, trace)
	if !ok {
		return ItemInstance{}, false
	}
	var handle uint64
	if !toPack && item.ObjectID != 0 {
		var err error
		handle, err = n.savedObjects.ReserveExternal(item.ObjectID)
		if err != nil {
			return ItemInstance{}, false
		}
	}
	if !n.savedMutationValid() {
		return ItemInstance{}, false
	}
	*w = n
	operation.publish(trace, handle)
	return item, true
}

// sourceWordAdd adds to a signed word that no wide number covers; the sum
// stops at the word's ends.
func sourceWordAdd(b []byte, off int, amount int32) {
	binary.LittleEndian.PutUint16(b[off:], intmath.Word(intmath.Add32(int32(int16(binary.LittleEndian.Uint16(b[off:]))), amount)))
}

// sourceDefenceAdd adds the protections and resistances of an item's defence
// block; its defence and absorption are wide numbers.
func sourceDefenceAdd(dst []byte, item [22]byte, sign int32) {
	for off := 4; off < 16; off += 2 {
		sourceWordAdd(dst, off, sign*int32(int16(binary.LittleEndian.Uint16(item[off:]))))
	}
	for off := 16; off < 22; off++ {
		dst[off] += byte(sign * int32(item[off]))
	}
}

// L(w) in SAV-EQUIPORDER-552: the item's signed own-weight update, at its
// exact event boundary. Container helpers maintain their accumulator before
// this call; no final-loadout sum substitutes for an intermediate event.
func (w *World) sourceEquipmentLoad(i int, delta int32) bool {
	defer w.syncSavedPack(i)
	e := &w.entities[i]
	if e.Capacity == 0 {
		return false
	}
	old, capacity := e.Load, e.Capacity
	e.ActorLoad.OwnWeight = intmath.Add32(e.ActorLoad.OwnWeight, delta)
	e.Load = e.ActorLoad.CurrentLoad()
	e.HumanMovement.Load = e.Load
	e.ActorLoad.Source = e.SourceNow()
	if old/capacity != e.Load/capacity {
		return w.deriveSource(i)
	}
	return true
}

func (w *World) sourcePutCarried(i int, item ItemInstance) bool {
	return w.sourcePutCarriedTraced(i, item, nil, 0)
}

func (w *World) sourcePutCarriedTraced(i int, item ItemInstance, trace *sourceEquipmentTrace, ticket uint32) bool {
	if trace != nil && trace.topology != nil {
		if !w.sourceTopologyPutCarried(i, item, trace, ticket) {
			return false
		}
	} else if trace != nil {
		index, ok := w.addCarriedUnmerged(i, StackItem(item, 1))
		if !ok {
			return false
		}
		trace.put(ticket, SourceEquipmentPack, index)
	} else if !w.addCarried(i, StackItem(item, 1)) {
		return false
	}
	a := &w.entities[i].ActorLoad
	a.Accumulator = packWeight(a.Accumulator, item.Weight, int64(trace.quantity(ticket)))
	w.syncSavedPack(i)
	return true
}

// sourceWearSlot is the place unit i wears item in: the added one its rule
// names, else the slot of the item itself.
func (w *World) sourceWearSlot(i int, item ItemInstance) (int, bool) {
	slot, ok := sourceEquipmentSlot(item, w.entities[i].SourceNow())
	if key, at := w.addedPlace(i, item); key != "" {
		return at, ok && at > EquipSlots
	}
	return slot, ok
}

func sourceEquipmentSlot(item ItemInstance, actor SourceActor) (int, bool) {
	s := item.SourceEquipment
	if item.Empty() || !item.WeightPresent || s.EffectsUnsupported || s.Validate() != nil {
		return 0, false
	}
	switch s.Class {
	case SourceArmor:
		// Array indices1/2 have no ordinary command representation.
		return int(s.OwnKind), actor.Class == 2 && s.OwnKind >= 3 && s.OwnKind <= EquipSlots
	case SourceShield:
		return 2, s.DefinitionRow != 0
	case SourceWeapon:
		d := s.Definition
		return 1, actor.EquipmentRuntimePresent && d.Present && (d.AttackType >= 0 && d.AttackType <= 5 || d.AttackType == 11 || d.AttackType == 12)
	}
	return 0, false
}

// HandsLeaveShieldFree reports whether a weapon's Hands value leaves the
// second hand free for a shield: per ITEM-309 only Hands 2 fills both hands.
func HandsLeaveShieldFree(hands int32) bool { return hands != 2 }

func sourceAllowsShield(item ItemInstance) bool {
	d := item.SourceEquipment.Definition
	return item.SourceEquipment.Class == SourceWeapon && d.Present && HandsLeaveShieldFree(d.Hands)
}

func (w *World) sourcePrepareWeaponTraced(item *ItemInstance, trace *sourceEquipmentTrace, ticket uint32) bool {
	for _, effect := range item.Effects {
		if effect.Kind != ItemEffectCast {
			continue
		}
		spell, _ := shopstock.CastSpell(shopstock.OperandLow(effect.Operand))
		rule, ok := w.findSpell(uint32(uint8(spell)))
		if !ok {
			return false
		}
		if !w.replaceObjectSpell(item, SourceSpellOf(rule)) {
			return false
		}
		return w.sourceTraceSpell(trace, ticket, item.SourceEquipment.Spell)
	}
	return true // no matching Effect does not clear an existing owned Spell
}

func (w *World) sourceWeaponFields(i int, item ItemInstance, sign int32) bool {
	s, q := w.entities[i].SourceNow(), item.SourceEquipment
	d := q.Definition
	if d.AttackType < 10 {
		s.AddNumber(NumberModDamageBase, sign*q.Number(ItemDamageBase))
		s.AddNumber(NumberModDamageSpread, sign*q.Number(ItemDamageSpread))
		s.AddNumber(NumberModDefence, sign*q.Number(ItemDefence))
		if sign > 0 {
			copy(s.Modifier[37:40], q.Attack[19:22])
		} else {
			clear(s.Modifier[37:40])
		}
	} else {
		s.Modifier[37] += byte(sign * int32(q.Attack[14]))
		s.Modifier[38] += byte(sign * int32(q.Attack[15]))
		s.Modifier[39] = 0
		if sign > 0 {
			s.Modifier[39] = uint8(d.AttackType - 10)
		}
	}
	if sign > 0 && d.AttackType >= 10 {
		s.SetNumber(NumberModToHit, int32(int16(binary.LittleEndian.Uint16(s.Attack[2:])))) // General assignment, not addition
	} else {
		s.AddNumber(NumberModToHit, sign*q.Number(ItemToHit))
	}
	s.Attack[16] = 0
	if sign > 0 && d.AttackType < 10 {
		s.Attack[16] = uint8(d.AttackType)
	}
	w.publishSourceDerived(i, s)
	return w.deriveSource(i)
}

func (w *World) sourceEquipmentDefence(i int, item ItemInstance, sign int32) {
	s, q := w.entities[i].SourceNow(), item.SourceEquipment
	defence, absorption := sign*q.Number(ItemDefence), sign*q.Number(ItemAbsorption)
	s.AddNumber(NumberModDefence, defence)
	s.AddNumber(NumberModAbsorption, absorption)
	s.AddNumber(NumberDefence, defence)
	s.AddNumber(NumberAbsorption, absorption)
	sourceDefenceAdd(s.Modifier[42:], q.Defence, sign)
	sourceDefenceAdd(s.Defence[:], q.Defence, sign)
	w.publishSourceDerived(i, s)
}

// sourceRemoveEquipment is the item virtual removal, not the outer command.
// SAV-EQUIPORDER-552/OBS-555: slot clear, L(-w), direct fields and Effects
// have different placement for all three classes. No implicit final derive.
func (w *World) sourceRemoveEquipment(i, slot int) (ItemInstance, bool) {
	return w.sourceRemoveEquipmentTraced(i, slot, nil, 0)
}

func (w *World) sourceRemoveEquipmentTraced(i, slot int, trace *sourceEquipmentTrace, ticket uint32) (ItemInstance, bool) {
	item := w.wornItem(i, slot)
	if slot > EquipSlots {
		if item = w.sourceConstructItem(item); !w.bindConstructedRow(item) {
			return ItemInstance{}, false
		}
	}
	actual, valid := sourceEquipmentSlot(item, w.entities[i].SourceNow())
	if !valid || slot <= EquipSlots && actual != slot {
		return ItemInstance{}, false
	}
	if !w.takeWornObject(i, slot, item) {
		return ItemInstance{}, false
	}
	switch item.SourceEquipment.Class {
	case SourceArmor, SourceShield:
		if !w.sourceEquipmentLoad(i, -item.Weight) {
			return ItemInstance{}, false
		}
		w.sourceEquipmentDefence(i, item, -1)
		if item.SourceEquipment.Class == SourceArmor && !w.clearWorn(i, slot) {
			return ItemInstance{}, false
		}
		if !w.sourceEquipmentEffects(i, item, -1) {
			return ItemInstance{}, false
		}
	case SourceWeapon:
		if !w.sourceEquipmentEffects(i, item, -1) || !w.sourceWeaponFields(i, item, -1) {
			return ItemInstance{}, false
		}
		e := &w.entities[i]
		e.Reach -= item.SourceEquipment.OwnKind - 1
		e.AttackCharge, e.AttackRelax = 8, 4
		e.ActorLoad.Source = e.SourceNow()
		if !w.sourceEquipmentLoad(i, -item.Weight) {
			return ItemInstance{}, false
		}
		if !w.replaceObjectSpell(&item, SourceItemSpell{}) {
			return ItemInstance{}, false
		}
		if !w.sourceTraceSpell(trace, ticket, item.SourceEquipment.Spell) {
			return ItemInstance{}, false
		}
	}
	if !w.clearWorn(i, slot) {
		return ItemInstance{}, false
	}
	trace.detachWorn(slot - 1)
	if slot == 1 {
		syncWeaponItem(&w.entities[i], ItemInstance{})
	}
	return item, true
}

func (w *World) sourceAttachEquipmentTraced(i int, item ItemInstance, trace *sourceEquipmentTrace, ticket uint32) (ItemInstance, uint32, bool) {
	item = w.sourceConstructItem(item)
	slot, valid := w.sourceWearSlot(i, item)
	if !valid || !w.bindConstructedRow(item) {
		return ItemInstance{}, 0, false
	}
	if slot == 1 && !w.sourcePrepareWeaponTraced(&item, trace, ticket) {
		return ItemInstance{}, 0, false
	}
	var displaced ItemInstance
	var displacedTicket uint32
	if !w.wornItem(i, slot).Empty() {
		var ok bool
		displacedTicket = trace.take(SourceEquipmentWorn, slot-1, false)
		displaced, ok = w.sourceRemoveEquipmentTraced(i, slot, trace, displacedTicket)
		if !ok {
			return ItemInstance{}, 0, false
		}
	}
	// A shield stands alone. A weapon that fills both hands and a shield cannot
	// be worn together: whichever arrives removes the other into the pack, before
	// the displaced same-slot item follows it there.
	opposite := 0
	switch {
	case slot == 1 && !sourceAllowsShield(item):
		opposite = 2
	case slot == 2 && !w.equipment[i][0].Empty() && !sourceAllowsShield(w.equipment[i][0]):
		opposite = 1
	}
	if opposite != 0 && !w.equipment[i][opposite-1].Empty() {
		oppositeTicket := trace.take(SourceEquipmentWorn, opposite-1, false)
		removed, ok := w.sourceRemoveEquipmentTraced(i, opposite, trace, oppositeTicket)
		if !ok {
			return ItemInstance{}, 0, false
		}
		if !w.sourcePutCarriedTraced(i, removed, trace, oppositeTicket) {
			return ItemInstance{}, 0, false
		}
	}
	if item.ObjectID != 0 {
		// Evicting another root of the incoming node can tear down its
		// owned Spell. The registry node owns the current incoming value.
		row := w.savedObjects.item(item.ObjectID)
		if row == nil {
			return ItemInstance{}, 0, false
		}
		item = row.Value.Instance()
	}
	trace.currentSpell(ticket, &item)
	if !w.wearItem(i, slot, item) {
		return ItemInstance{}, 0, false
	}
	trace.put(ticket, SourceEquipmentWorn, slot-1)
	if slot == 1 {
		syncWeaponItem(&w.entities[i], item)
		if !w.sourceWeaponFields(i, item, 1) {
			return ItemInstance{}, 0, false
		}
		e := &w.entities[i]
		d := item.SourceEquipment.Definition
		if e.ActorLoad.Source.Class == 2 {
			if d.Charge != -1 {
				e.AttackCharge = int32(uint8(d.Charge))
			}
			if d.Relax != -1 {
				e.AttackRelax = int32(uint8(d.Relax))
			}
		}
		e.Reach += item.SourceEquipment.OwnKind - 1
		e.ActorLoad.Source = e.SourceNow()
	} else {
		w.sourceEquipmentDefence(i, item, 1)
	}
	if !w.sourceEquipmentLoad(i, item.Weight) || !w.sourceEquipmentEffects(i, item, 1) {
		return ItemInstance{}, 0, false
	}
	return displaced, displacedTicket, true
}

func (w *World) sourceEquipCommand(i, index int) bool {
	return w.sourceEquipCommandTraced(i, index, nil)
}

func (w *World) sourceEquipCommandTraced(i, index int, trace *sourceEquipmentTrace) bool {
	if !w.sourceMutationReady(i) || !w.hasActorContainer(i) || index < 0 || index >= len(w.carried[i]) || !trace.validAliases(w.carried[i], index) {
		return false
	}
	item := w.sourceConstructItem(w.carried[i][index].Instance())
	if _, ok := w.sourceWearSlot(i, item); !ok {
		return false
	}
	a := &w.entities[i].ActorLoad
	a.Accumulator = packWeight(a.Accumulator, item.Weight, -1)
	a.InsertIndex = uint32(index)
	split := w.carried[i][index].Count > 1
	if split && item.ObjectID != 0 {
		// A node quantity change also removes one unit from every other
		// occurrence. The selected occurrence already ran its source callback.
		for j, held := range w.carried[i] {
			if j != index && held.ObjectID == item.ObjectID {
				a.Accumulator = packWeight(a.Accumulator, item.Weight, -1)
			}
		}
	} else if split && trace != nil {
		for _, alias := range trace.aliases {
			w.carried[i][alias].Count--
			a.Accumulator = packWeight(a.Accumulator, item.Weight, -1)
		}
	}
	taken, ok := w.takeCarriedObject(i, index, false)
	if !ok {
		return false
	}
	ticket := trace.take(SourceEquipmentPack, index, split)
	if split && taken.ObjectID == 0 {
		taken = StackItem(CloneSplitItemValue(taken.Instance(), w.spells), 1)
	}
	item = w.sourceConstructItem(taken.Instance())
	w.syncSavedPack(i)
	displaced, displacedTicket, ok := w.sourceAttachEquipmentTraced(i, item, trace, ticket)
	if !ok || !displaced.Empty() && !w.sourcePutCarriedTraced(i, displaced, trace, displacedTicket) {
		return false
	}
	if !w.sourceEquipmentLoad(i, 0) {
		return false
	}
	return true
}

func (w *World) sourceUnequipCommand(i, slot int, toPack bool) (ItemInstance, bool) {
	return w.sourceUnequipCommandTraced(i, slot, toPack, nil)
}

func (w *World) sourceUnequipCommandTraced(i, slot int, toPack bool, trace *sourceEquipmentTrace) (ItemInstance, bool) {
	if !w.sourceMutationReady(i) || slot < 1 || slot > lastWornSlot || !w.hasActorContainer(i) {
		return ItemInstance{}, false
	}
	ticket := trace.take(SourceEquipmentWorn, slot-1, false)
	item, ok := w.sourceRemoveEquipmentTraced(i, slot, trace, ticket)
	if !ok {
		return ItemInstance{}, false
	}
	if toPack && !w.sourcePutCarriedTraced(i, item, trace, ticket) {
		return ItemInstance{}, false
	}
	if !toPack {
		trace.put(ticket, SourceEquipmentExternal, 0)
	}
	if !w.sourceEquipmentLoad(i, 0) {
		return ItemInstance{}, false
	}
	return item, true
}

// The death routine calls removal virtuals and inserts each return; it is not
// command22 and has no command's extra L(0). ITEM-DEATH-012/CORPSE-034 retain
// the weapon when its bound parameter15 is zero. Container destruction creates
// fresh bookkeeping, never a delta inferred from the old item population.
func (w *World) sourceTerminalLoot(i int, x, y int32, validCell bool) bool {
	observation := w.damageObservation
	w.damageObservation = nil
	defer func() { w.damageObservation = observation }()
	if !w.sourceMutationReady(i) {
		return false
	}
	e := &w.entities[i]
	if !validCell && !w.discardsCorpseLoot(*e) {
		return true
	}
	purse := w.takeDeathPurse(i)
	// The death gives the actor a new bag, also one that had none
	// (ITEM-DEATH-012, R2-ENGINE-2910).
	if !w.hasActorContainer(i) {
		w.newPack(i)
		w.syncSavedPack(i)
	}
	for at, item := range wornInOrder(&w.equipment[i], slotSecond, w.positions[w.entities[i].ID]...) {
		slot := at + 1
		if item.Empty() || slot >= 3 && e.ActorLoad.Source.Class != 2 {
			continue
		}
		if slot == 1 {
			if !item.SourceEquipment.Definition.Present {
				return false
			}
			if item.innateWeapon() {
				continue
			}
		}
		removed, ok := w.sourceRemoveEquipment(i, slot)
		if !ok || !w.sourcePutCarried(i, removed) {
			return false
		}
	}
	if w.discardsCorpseLoot(*e) {
		if w.savedObjects != nil && !w.disposeSavedPack(i) {
			return false
		}
		w.carried[i] = nil
		e.ActorLoad.Accumulator = 0
		w.newPack(i)
	}
	if validCell {
		gold, item, rolled := w.deathRoll(i)
		gold += purse
		if rolled && !w.sourcePutCarried(i, item) {
			return false
		}
		if gold != 0 || len(w.carried[i]) != 0 {
			if w.savedObjects != nil {
				if !w.dropDeathPackAt(i, gold, x, y) {
					return false
				}
			} else if items := w.deathBagAt(x, y, expandItems(w.carried[i])); gold != 0 || len(items) != 0 {
				// All fallible producer work is done. The caller's candidate owns
				// this sack slice too, including an existing destination's items.
				w.sacks = cloneGroundSacks(w.sacks)
				w.pourPack(x, y, gold, items, w.packIndex(i))
			}
			w.markHeroSack(i, x, y)
		}
	}
	w.carried[i] = nil
	e.ActorLoad.Accumulator = 0
	w.newPack(i)
	e.ActorLoad.Source = e.SourceNow()
	w.syncSavedPack(i)
	if e.CurrentProfileBasis == ProfileNative {
		// The native sheet finishes equipment removal with a current derive,
		// including empty-container load and the body's death adjustment.
		e.Load = e.ActorLoad.CurrentLoad()
		e.ActorLoad.Source = e.SourceNow()
		if !w.deriveSource(i) {
			return false
		}
		if e.Decay != DecayNone {
			e.Defence = halvedDefence(e.Defence)
		}
		e.ActorLoad.Source = e.SourceNow()
	}
	return true
}
