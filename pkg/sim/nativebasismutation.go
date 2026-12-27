package sim

import "slices"

// UpdateNativeEquipmentBasis shares local raw events with fresh constructors.
// It changes no live sheet, inventory, spell child or actor admission.
func UpdateNativeEquipmentBasis(basis NativeActorBasis, item ItemInstance, operation NativeModifierEquipmentOperation, general int32, humanoid bool, class NativeClass, build BuildRules) NativeActorBasis {
	if operation != NativeModifierAttach && operation != NativeModifierRemove {
		return basis
	}
	e := Entity{NativeBasis: basis, Humanoid: humanoid, NativeClass: class}
	e.Skill[0] = general
	w := World{build: build}
	w.applyNativeEquipmentBasis(&e, item, operation)
	return e.NativeBasis
}

func nativeModifierEffectDelta(e *Entity, kind EffectKind, amount int32) {
	b := &e.NativeBasis
	if !b.ModifierPresent {
		return
	}
	if kind == EffectHealthRegeneration || kind == EffectManaRegeneration {
		at, value := 10, e.HealthRegeneration
		if kind == EffectManaRegeneration {
			at, value = 14, e.ManaRegeneration
		}
		*b = b.WithModifierWord(at, value)
		return
	}
	if amount == 0 {
		return
	}
	at, scale := -1, int32(1)
	switch kind {
	case EffectSpeed:
		at = 4
	case EffectScanRange:
		at, scale = 16, 256
	case EffectAbsorption:
		at = 44
	case EffectProtectionFire, EffectProtectionWater, EffectProtectionAir, EffectProtectionEarth:
		at = 48 + 2*int(kind-EffectProtectionFire)
	}
	if at < 0 {
		return
	}
	r := NativeModifierEquipmentUpdate{Value: b.Modifier}
	for n := range r.Known {
		r.Known[n] = b.ModifierByteKnown(n)
	}
	r.wideDelta(at, int64(amount)*int64(scale), true)
	b.Modifier = r.Value
	for n := at; n < at+2; n++ {
		if !r.Known[n] {
			b.ModifierKnown &^= uint64(1) << n
		}
	}
}

func (w *World) nativeEquipmentOperands(item ItemInstance, general int32) NativeModifierEquipmentOperands {
	o := NativeModifierEquipmentOperands{Equipment: item.SourceEquipment, General: uint16(general), GeneralKnown: true}
	if o.Equipment.Class == 0 {
		switch (item.Code >> 8) & 15 {
		case 1:
			o.Equipment.Class = SourceWeapon
		case 2:
			o.Equipment.Class = SourceShield
		case 3, 4, 5, 6, 7, 8, 9, 10, 11, 12:
			o.Equipment.Class = SourceArmor
		}
		return o
	}
	o.AttackTypeKnown = o.Equipment.Definition.Present
	// This is the typed current value, never SAVE's class-only fallback.
	for n := range o.AttackKnown {
		o.AttackKnown[n] = o.Equipment.Class == SourceWeapon
	}
	for n := range o.DefenceKnown {
		o.DefenceKnown[n] = true
	}
	return o
}

func (w *World) applyNativeEquipmentBasis(e *Entity, item ItemInstance, operation NativeModifierEquipmentOperation) {
	if item.Empty() || e.ActorLoad.Source.Class != 0 {
		return
	}
	if item.SourceEquipment.Class == 0 {
		item.SourceEquipment = w.itemConstructor(item.Code)
	}
	o := w.nativeEquipmentOperands(item, e.Skill[0])
	sign := 1
	if operation == NativeModifierRemove {
		sign = -1
		if o.Equipment.Class == SourceWeapon {
			w.nativeItemEffects(e, item, sign)
		}
	}
	if o.Equipment.Class != 0 {
		r := nativeModifierUpdate(e.NativeBasis)
		literals := NativeModifierEquipmentLiterals{MeleeRemovalClear: true,
			RangedRemovalClear: o.AttackTypeKnown && (o.Equipment.Definition.AttackType == 11 || o.Equipment.Definition.AttackType == 12)}
		update, err := UpdateNativeModifierEquipment(r.Value, r.Known, operation, o, literals)
		if err == nil {
			publishNativeModifier(&e.NativeBasis, update)
		}
	}
	if operation != NativeModifierRemove || o.Equipment.Class != SourceWeapon {
		w.nativeItemEffects(e, item, sign)
	}
}

func (w *World) applyEquipmentItemState(e *Entity, removed, added ItemInstance, table []SpellRule, observation ...*damageObservation) {
	w.applyNativeEquipmentChange(e, removed, added)
	applyEquipmentItemState(e, removed, added, table, observation...)
}

func UpdateNativeEquipmentChangeBasis(basis NativeActorBasis, removed, added ItemInstance, general int32, humanoid bool, class NativeClass, build BuildRules) NativeActorBasis {
	e := Entity{NativeBasis: basis, Humanoid: humanoid, NativeClass: class}
	e.Skill[0] = general
	w := World{build: build}
	w.applyNativeEquipmentChange(&e, removed, added)
	return e.NativeBasis
}

func (w *World) applyNativeEquipmentChange(e *Entity, removed, added ItemInstance) {
	held := e.NativeBasis.ModifierPresent
	oldRaw, newRaw := removed.SourceEquipment, added.SourceEquipment
	oldRaw.Spell, newRaw.Spell = SourceItemSpell{}, SourceItemSpell{}
	if removed.ObjectID == 0 || removed.ObjectID != added.ObjectID || oldRaw != newRaw {
		w.applyNativeEquipmentBasis(e, removed, NativeModifierRemove)
		w.applyNativeEquipmentBasis(e, added, NativeModifierAttach)
	} else if !itemEffectsEqual(removed.Effects, added.Effects) {
		w.nativeItemEffects(e, removed, -1)
		w.nativeItemEffects(e, added, 1)
	}
	if held {
		w.reformNativeWeaponArm(e)
	}
}

// nativeWeaponArmBytes are the modifier bytes a weapon's own arm writes:
// to-hit, damage base and spread, the ranged triple and the defence word.
var nativeWeaponArmBytes = [...]int{18, 19, 32, 33, 37, 38, 39, 42, 43}

// reformNativeWeaponArm gives a native Human that held a modifier block and
// whose weapon-arm bytes are unavailable after an equipment change the bytes
// its worn set contributes, as the construction forms them.
// Available bytes keep the change's own arithmetic.
func (w *World) reformNativeWeaponArm(e *Entity) {
	if e.ActorLoad.Source.Class != 0 || !e.NativeBasis.ModifierPresent {
		return
	}
	i := indexOfEntity(w.entities, e.ID)
	if i < 0 || i >= len(w.equipment) || &w.entities[i] != e {
		return
	}
	e.NativeBasis, _ = w.wornArm(e.ID, func(ItemInstance) SourceEquipment { return SourceEquipment{} }, nativeWeaponArmBytes[:])
}

// nativeWornArmBytes are the weapon arm's bytes and the rest of the defence
// block an armour or a shield adds its own to: words from 44, bytes from 58.
var nativeWornArmBytes = append(nativeWeaponArmBytes[:len(nativeWeaponArmBytes):len(nativeWeaponArmBytes)],
	44, 45, 46, 47, 48, 49, 50, 51, 52, 53, 54, 55, 56, 57, 58, 59, 60, 61, 62, 63)

// WornArmBytes are the modifier bytes WornWeaponArm forms.
func WornArmBytes() []int { return slices.Clone(nativeWornArmBytes) }

// WornWeaponArm is entity id's modifier basis with its unavailable weapon-arm
// and defence bytes formed from its worn set. A worn item the World holds no
// constructor for takes constructor's; supplied reports whether one did,
// which is when an equip of that item could not form these bytes.
func (w *World) WornWeaponArm(id EntityID, constructor func(ItemInstance) SourceEquipment) (basis NativeActorBasis, supplied bool) {
	return w.wornArm(id, constructor, nativeWornArmBytes)
}

func (w *World) wornArm(id EntityID, constructor func(ItemInstance) SourceEquipment, form []int) (basis NativeActorBasis, supplied bool) {
	i := indexOfEntity(w.entities, id)
	if i < 0 || i >= len(w.equipment) {
		return NativeActorBasis{}, false
	}
	e, worn := &w.entities[i], w.equipment[i]
	extra := w.Positions(id)
	for k, item := range Worn(&worn, extra...) {
		if item.Empty() || item.SourceEquipment.Class != 0 {
			continue
		}
		if item.SourceEquipment = w.itemConstructor(item.Code); item.SourceEquipment.Class == 0 {
			item.SourceEquipment, supplied = constructor(item), true
		}
		if k < EquipSlots {
			worn[k] = item
		} else {
			for j := range extra {
				if extra[j].Slot == k+1 {
					extra[j].Item = item
					break
				}
			}
		}
	}
	return formNativeWeaponArm(e.NativeBasis, worn, e.Skill[0], e.Humanoid, e.NativeClass, form, extra...), supplied
}

// formNativeWeaponArm gives basis's unavailable bytes of form the values the
// worn set contributes as the construction forms them. An item
// without a constructor leaves its bytes unavailable; available bytes are
// kept.
func formNativeWeaponArm(basis NativeActorBasis, worn [EquipSlots]ItemInstance, general int32, humanoid bool, class NativeClass, form []int, extra ...Position) NativeActorBasis {
	unknown := false
	for _, n := range form {
		unknown = unknown || !basis.ModifierByteKnown(n)
	}
	if !unknown || !basis.ModifierPresent {
		return basis
	}
	var fresh Entity
	var w World
	fresh.NativeBasis = NativeActorBasis{}.WithModifier([64]byte{})
	fresh.Humanoid, fresh.NativeClass, fresh.Skill[0] = humanoid, class, general
	for _, item := range Worn(&worn, extra...) {
		w.applyNativeEquipmentBasis(&fresh, item, NativeModifierAttach)
	}
	for _, n := range form {
		if !basis.ModifierByteKnown(n) && fresh.NativeBasis.ModifierByteKnown(n) {
			basis.Modifier[n] = fresh.NativeBasis.Modifier[n]
			basis.ModifierKnown |= uint64(1) << n
		}
	}
	return basis
}
