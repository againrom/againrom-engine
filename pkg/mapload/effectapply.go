package mapload

import (
	"encoding/binary"

	"againrom/pkg/data"
	"againrom/pkg/shopstock"
	"againrom/pkg/sim"
)

// ApplyItemEffects folds every equipped instance in slot order and every
// effect in stored order into one effect-free loadout. fighter is the class
// gate used by the two skill families and the mana-only arms.
func ApplyItemEffects(loadout *data.Loadout, equipped [sim.EquipSlots]sim.ItemInstance, fighter bool) {
	if loadout == nil {
		return
	}
	for _, item := range equipped {
		for _, effect := range item.Effects {
			scalar := itemEffectScalar(effect)
			switch effect.Kind {
			case 2:
				loadout.Mod.Body += scalar
			case 3:
				loadout.Mod.Mind += scalar
			case 4:
				loadout.Mod.Reaction += scalar
			case 5:
				loadout.Mod.Spirit += scalar
			case 7:
				loadout.Mod.HealthMax += scalar
			case 8:
				loadout.Mod.HealthRegeneration += scalar
			case 10:
				if !fighter {
					loadout.Mod.ManaMax += scalar
				}
			case 11:
				if !fighter {
					loadout.Mod.ManaRegeneration += scalar
				}
			case 12:
				loadout.Mod.ToHit += scalar
			case 13:
				loadout.Mod.DamageBase += scalar
			case 14:
				loadout.Mod.DamageSpread += scalar
			case 15:
				loadout.Mod.Defence += scalar
			case 16:
				loadout.Mod.Absorption += scalar
			case 17:
				loadout.Mod.Speed += scalar
			case 18:
				loadout.Mod.RotationSpeed += scalar
			case 19:
				loadout.Mod.Sight += scalar
			case 20:
				// The current combat model has no physical Protection slot;
				// this kind is outside shipped and generated populations.
			case 21, 22, 23, 24, 25:
				// Each add floors the word at zero, so the sum depends on the
				// equip order (ITEM-349).
				loadout.Mod.Protection[effect.Kind-21] = max(0, loadout.Mod.Protection[effect.Kind-21]+scalar)
			case 26:
				if fighter {
					loadout.Mod.SkillBonus[data.SkillGeneral] += scalar
				}
			case 27, 28, 29, 30, 31:
				if fighter {
					loadout.Mod.SkillBonus[effect.Kind-26] += scalar
				}
			case 32:
				if !fighter {
					loadout.Mod.SkillBonus[data.SkillGeneral] += scalar
				}
			case 33, 34, 35, 36, 37:
				if !fighter {
					loadout.Mod.SkillBonus[effect.Kind-32] += scalar
				}
			case 43:
				// The authored range stays packed in Operand. The original
				// dispatcher sends that complete state-0 scalar through the
				// same damage-base arm as kinds 13 and 49; it does not install
				// a base/spread pair as the five elemental arms below do.
				loadout.Mod.DamageBase += scalar
			case 44, 45, 46, 47, 48:
				loadout.Mod.SecondaryDamage = data.SecondaryDamage{
					Base: uint8(shopstock.OperandLow(effect.Operand)), Spread: shopstock.OperandSpread(effect.Operand),
					Selector: effect.Kind - 44,
				}
				loadout.Mod.HasSecondaryDamage = true
			case 49:
				loadout.Mod.DamageBase += scalar
			}
		}
	}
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
func EquippedSkillBonus(equipped [sim.EquipSlots]sim.ItemInstance, fighter bool) [data.SkillSlots]int32 {
	var loadout data.Loadout
	ApplyItemEffects(&loadout, equipped, fighter)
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

func itemEffectScalar(effect sim.ItemEffect) int32 {
	if effect.Mode == 0 || effect.Mode == 8 {
		return int32(effect.Operand)
	}
	return int32(int16(shopstock.OperandLow(effect.Operand)))
}

func simSecondaryDamage(d data.SecondaryDamage) sim.SecondaryDamage {
	return sim.SecondaryDamage{Base: d.Base, Spread: d.Spread, Selector: d.Selector}
}

// EquippedPoolEffects are state-0 effects whose act is not part of the
// effect-free data recompute.
func EquippedPoolEffects(equipped [sim.EquipSlots]sim.ItemInstance) (health, mana int32, taught uint32) {
	for _, item := range equipped {
		for _, effect := range item.Effects {
			switch effect.Kind {
			case 6:
				health += itemEffectScalar(effect)
			case 9:
				mana += itemEffectScalar(effect)
			case 42:
				id := shopstock.OperandLow(effect.Operand)
				if id < 32 {
					taught |= uint32(1) << id
				}
			}
		}
	}
	return health, mana, taught
}
