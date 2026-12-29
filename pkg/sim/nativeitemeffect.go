package sim

import "encoding/binary"

func nativeModifierUpdate(b NativeActorBasis) NativeModifierEquipmentUpdate {
	r := NativeModifierEquipmentUpdate{Value: b.Modifier}
	for n := range r.Known {
		r.Known[n] = b.ModifierByteKnown(n)
	}
	return r
}

func publishNativeModifier(b *NativeActorBasis, r NativeModifierEquipmentUpdate) {
	var known uint64
	for n, value := range r.Known {
		if value {
			known |= uint64(1) << n
		}
	}
	if b.ModifierPresent || known != 0 {
		b.ModifierPresent, b.ModifierKnown, b.Modifier = true, known, r.Value
	}
}

// ITEM-EFFDISP-075, ITEM-EFFARM-146.
func (w *World) nativeItemEffects(e *Entity, item ItemInstance, sign int) {
	if e.ActorLoad.Source.Class != 0 {
		return
	}
	for _, effect := range item.Effects {
		row := WornEffectOf(effect.Kind)
		if row.width == statByte && row.Slot == 0 && e.NativeBasis.BodyPresent {
			e.NativeBasis.BodyKnown = false
		}
		r := nativeModifierUpdate(e.NativeBasis)
		if row.Field == 0 || !r.Known[4] || !r.Known[5] {
			r.invalidate(4, 6)
		} else if w.build.ClearsSpeedModifier(int16(binary.LittleEndian.Uint16(r.Value[4:]))) {
			r.clear(4, 6)
		}
		r.applyWorn(row, effect, sign, e.Humanoid, e.NativeClass)
		publishNativeModifier(&e.NativeBasis, r)
	}
}

func (r *NativeModifierEquipmentUpdate) applyWorn(row WornEffect, effect ItemEffect, sign int, human bool, class NativeClass) {
	if row.width == noStore || row.humanBlock && !human || row.LiveStatOnly(effect.Mode) {
		return
	}
	at := row.offset
	if row.class != eitherClass && !class.Present {
		r.invalidate(at, at+2)
		return
	}
	if !row.Allows(class.Fighter) {
		return
	}
	mode := EffectMode(effect.Mode)
	known := mode == 0 || mode == EffectDuration || mode == EffectContinuous || mode == EffectCharges || mode == EffectSingleUse
	delta := int64(sign) * int64(ItemEffectScalar(effect)) * int64(row.scale)
	switch row.width {
	case statByte:
		r.wideByte(at, int64(int8(r.Value[at]))+delta, -128, 127, known)
	case damageByte:
		r.wideByte(at, int64(r.Value[at])+delta, 0, 255, known)
	case wholeWord, rawWord:
		r.wideDelta(at, delta, known)
		if row.Floor {
			if !r.Known[at] || !r.Known[at+1] {
				r.invalidate(at, at+2)
			} else if int16(binary.LittleEndian.Uint16(r.Value[at:])) < 0 {
				r.clear(at, at+2)
			}
		}
	case elementBytes:
		d := row.ElementalDamage(effect.Operand)
		r.store(at, d.Base, known)
		r.store(at+1, d.Spread, known)
		r.store(at+2, row.Element, known)
	}
}
