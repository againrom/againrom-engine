package sim

import (
	"encoding/binary"

	"againrom/pkg/intmath"
	"againrom/pkg/shopstock"
)

// The admitted item model has stable, ordered state0 Effect values, not an
// arbitrary original callback graph. ITEM-EFFDISP-075 and SAV-EQUIPEFFECT-553
// require the common derive tail even for kind41 and other empty local arms.
func (w *World) sourceEquipmentEffects(i int, item ItemInstance, sign int32) bool {
	for k := 0; k < len(item.Effects); k++ {
		if !w.sourceItemEffect(i, item.Effects[k], sign) {
			return false
		}
	}
	return true
}

func (s *SourceActor) addSight(amount int32, derive bool) {
	if s.Class == 2 {
		sourceWordAdd(s.Modifier[:], 16, amount<<8)
	}
	if s.Class != 2 || !derive {
		s.Sight += uint16(amount << 8)
	}
}

func (w *World) sourceItemEffect(i int, effect ItemEffect, sign int32) bool {
	before := w.entities[i]
	s := w.entities[i].SourceNow()
	if s.Class == 0 || effect.Kind > 49 {
		return false
	}
	amount := ItemEffectScalar(effect) * sign
	if w.clearsSpeedModifier(int16(binary.LittleEndian.Uint16(s.Modifier[4:]))) {
		binary.LittleEndian.PutUint16(s.Modifier[4:], 0)
	}
	word := func(off int) { sourceWordAdd(s.Modifier[:], off, amount) }
	switch kind := effect.Kind; {
	case kind == 0 || kind >= 38 && kind <= 41:
		// Empty general arm; a derive is still reached below.
	case kind == 1:
		return false // actor Token value is outside this retained producer
	case kind >= 2 && kind <= 5:
		slot := [...]SourceNumber{0, 0, 0, 2, 1, 3}[kind]
		stat, modifier := s.Number(NumberBody+slot), NumberModBody+slot
		if effect.Mode&8 == 0 {
			s.AddNumber(modifier, amount)
			stat = intmath.Add32(stat, amount)
		} else {
			stat = w.rules.PermanentStat(stat, amount, s.Number(modifier))
		}
		s.SetNumber(NumberBody+slot, stat)
	case kind == 6:
		s.SetNumber(NumberHealth, potionPool(s.Number(NumberHealth), s.Number(NumberHealthMax), amount))
	case kind == 7:
		s.AddNumber(NumberHealth, amount)
		s.AddNumber(NumberModHealthMax, amount)
	case kind == 8:
		s.AddNumber(NumberModHealthRegeneration, amount)
	case kind == 9:
		s.SetNumber(NumberMana, potionPool(s.Number(NumberMana), s.Number(NumberManaMax), amount))
	case kind == 10:
		if !s.Fighter {
			s.AddNumber(NumberMana, amount)
			s.AddNumber(NumberModManaMax, amount)
		}
	case kind == 11:
		if !s.Fighter {
			s.AddNumber(NumberModManaRegeneration, amount)
		}
	case kind == 12:
		s.AddNumber(NumberModToHit, amount)
	case kind == 13 || kind == 43 || kind == 49:
		s.AddNumber(NumberModDamageBase, amount)
	case kind == 14:
		s.AddNumber(NumberModDamageSpread, amount)
	case kind == 15:
		if s.Class == 2 {
			s.AddNumber(NumberModDefence, amount)
		} else {
			s.SetNumber(NumberDefence, max(0, intmath.Add32(s.Number(NumberDefence), amount)))
		}
	case kind == 16:
		if s.Class == 2 {
			s.SetNumber(NumberModAbsorption, max(0, intmath.Add32(s.Number(NumberModAbsorption), amount)))
		} else {
			s.AddNumber(NumberAbsorption, amount)
		}
	case kind == 17:
		if s.Class == 2 {
			word(4)
		} else {
			s.Stats[4] = intmath.Word(intmath.Add32(int32(int16(s.Stats[4])), amount))
		}
	case kind == 18:
		s.MoverSpeed += uint8(amount)
	case kind == 19:
		s.addSight(amount, true)
	case kind >= 20 && kind <= 25:
		off := 46 + 2*int(kind-20)
		word(off)
		if int16(binary.LittleEndian.Uint16(s.Modifier[off:])) < 0 {
			binary.LittleEndian.PutUint16(s.Modifier[off:], 0)
		}
	case kind >= 26 && kind <= 37:
		if kind <= 31 && s.Fighter {
			word(20 + 2*int(kind-26))
		}
		if kind >= 32 && !s.Fighter {
			word(20 + 2*int(kind-32))
		}
	case kind == 42:
		if s.HasSpellbook {
			if amount < 1 || amount > BookIDs {
				return false
			}
			if _, ok := w.findSpell(uint32(amount)); !ok {
				return false
			}
			LearnBookSpell(&w.entities[i], uint16(amount), w.spells)
		}
	case kind >= 44 && kind <= 48:
		// Both apply and remove COPY the packed original bytes. The signed
		// scalar computed above is not the source of these stores.
		s.Modifier[37], s.Modifier[38], s.Modifier[39] = uint8(shopstock.OperandLow(effect.Operand)), shopstock.OperandSpread(effect.Operand), kind-43
	default:
		return false
	}
	w.publishSourceDerived(i, s)
	if !w.deriveSource(i) {
		return false
	}
	// Only the direct health arm is damage. A lower maximum that clamps the
	// current health, as a removed Body or maximum-health lift does, is not.
	if effect.Kind == 6 && amount < 0 {
		w.reportHealthLoss(before, i)
	}
	return true
}
