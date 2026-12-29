package mapload

import (
	"encoding/binary"

	"againrom/pkg/data"
	"againrom/pkg/sim"
)

// ApplyItemEffects adds the live terms in worn order. The returned modifier
// terms exclude single-use gains. Physical protection has only a record slot.
func ApplyItemEffects(t *Table, loadout *data.Loadout, equipped [sim.EquipSlots]sim.ItemInstance, fighter bool, extra ...sim.Position) (statCap [4]int32, physical int32) {
	if loadout == nil {
		return
	}
	b := buildRules(t)
	m := &loadout.Mod
	stats := [...]*int32{&m.Body, &m.Reaction, &m.Mind, &m.Spirit}
	for slot, field := range stats {
		statCap[slot] = *field
	}
	for _, item := range sim.Worn(&equipped, extra...) {
		// Only the order within one item is known.
		var itemSpeed int32
		for _, effect := range item.Effects {
			row := sim.WornEffectOf(effect.Kind)
			if row.Field == 0 {
				continue
			}
			if b.ClearsSpeedModifier(int16(itemSpeed)) {
				itemSpeed = 0
			}
			if !row.Allows(fighter) {
				continue
			}
			amount := sim.ItemEffectScalar(effect)
			var field *int32
			switch row.Field {
			case sim.WornStat:
				field = stats[row.Slot]
				if !row.LiveStatOnly(effect.Mode) {
					statCap[row.Slot] += amount
				}
			case sim.WornHealthMax:
				field = &m.HealthMax
			case sim.WornHealthRegen:
				field = &m.HealthRegeneration
			case sim.WornManaMax:
				field = &m.ManaMax
			case sim.WornManaRegen:
				field = &m.ManaRegeneration
			case sim.WornToHit:
				field = &m.ToHit
			case sim.WornBase:
				field = &m.DamageBase
			case sim.WornSpread:
				field = &m.DamageSpread
			case sim.WornDefence:
				field = &m.Defence
			case sim.WornAbsorption:
				field = &m.Absorption
			case sim.WornSpeed:
				field = &itemSpeed
			case sim.WornRotation:
				field = &m.RotationSpeed
			case sim.WornSight:
				field = &m.Sight
			case sim.WornProtection:
				if row.Slot == 0 {
					field = &physical
				} else {
					field = &m.Protection[row.Slot-1]
				}
			case sim.WornSkill:
				field = &m.SkillBonus[row.Slot]
			case sim.WornElement:
				m.SecondaryDamage = data.SecondaryDamage(row.ElementalDamage(effect.Operand))
				m.HasSecondaryDamage = true
			}
			if field != nil {
				*field = row.Add(*field, amount)
			}
		}
		m.Speed += itemSpeed
	}
	return
}

// ApplyModifierBlock puts a native actor's known modifier protections and
// damage-kinds over the items' sum (R2-ENGINE-300), and hands its known to-hit
// word and damage pair to the derive (HERO-DAMAGE-022). A weapon that is not on
// the body has no share in those words, so they are left alone then.
func ApplyModifierBlock(loadout *data.Loadout, b sim.NativeActorBasis) {
	if loadout == nil {
		return
	}
	applyStoredExperience(loadout, b)
	if !loadout.WeaponOffBody {
		words := data.AttackWords{Base: loadout.Mod}
		if b.ModifierByteKnown(18) && b.ModifierByteKnown(19) {
			words.ToHit, words.HasToHit = int32(int16(binary.LittleEndian.Uint16(b.Modifier[18:]))), true
		}
		if b.ModifierByteKnown(32) {
			words.DamageBase, words.HasDamage = int32(b.Modifier[32]), true
		}
		if b.ModifierByteKnown(33) {
			words.DamageSpread, words.HasDamageSpan = int32(b.Modifier[33]), true
		}
		loadout.Words = &words
	}
	for i := range loadout.Mod.Protection {
		if at := 48 + 2*i; b.ModifierByteKnown(at) && b.ModifierByteKnown(at+1) {
			loadout.Mod.Protection[i] = int32(int16(binary.LittleEndian.Uint16(b.Modifier[at:])))
		}
		if b.ModifierByteKnown(59 + i) {
			loadout.Mod.Resistance[i] = int32(b.Modifier[59+i])
		}
	}
}

// SecondPair is the second damage pair of a derived Human: the modifier
// bytes, which the derive clears the live pair to and adds (HERO-MOD-016).
// An unknown byte keeps the live one.
func SecondPair(e sim.Entity) (base, spread uint8) {
	base, spread = e.SecondBase, e.SecondSpread
	if e.Humanoid && e.NativeBasis.ModifierByteKnown(35) {
		base = e.NativeBasis.Modifier[35]
	}
	if e.Humanoid && e.NativeBasis.ModifierByteKnown(36) {
		spread = e.NativeBasis.Modifier[36]
	}
	return base, spread
}

// EquippedSkillBonus is the per-slot skill bonus the worn items give a member
// of the given class.
func EquippedSkillBonus(equipped [sim.EquipSlots]sim.ItemInstance, fighter bool, extra ...sim.Position) [data.SkillSlots]int32 {
	var loadout data.Loadout
	ApplyItemEffects(nil, &loadout, equipped, fighter, extra...)
	return loadout.Mod.SkillBonus
}

// TrainedSkills is the trained base inside a hero's effective levels: the
// effective levels less the bonus included in them. A trained level is never
// negative; slot 0 is kept as given.
func TrainedSkills(effective, bonus [data.SkillSlots]int32) [data.SkillSlots]int32 {
	base := effective
	for i := range base {
		if i == int(data.SkillGeneral) {
			continue
		}
		base[i] = max(base[i]-bonus[i], data.SkillFloor)
	}
	return base
}

func simSecondaryDamage(d data.SecondaryDamage) sim.SecondaryDamage {
	return sim.SecondaryDamage{Base: d.Base, Spread: d.Spread, Selector: d.Selector}
}

// EquippedPoolEffects are state-0 effects whose act is not part of the
// effect-free data recompute.
func EquippedPoolEffects(equipped [sim.EquipSlots]sim.ItemInstance, extra ...sim.Position) (health, mana int32, taught uint32) {
	for _, item := range sim.Worn(&equipped, extra...) {
		for _, effect := range item.Effects {
			h, m, spells := sim.WornEffectOf(effect.Kind).DirectPools(effect)
			health += h
			mana += m
			taught |= spells
		}
	}
	return
}
