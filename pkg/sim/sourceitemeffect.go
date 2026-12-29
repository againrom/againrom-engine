package sim

import (
	"encoding/binary"

	"againrom/pkg/intmath"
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

func (w *World) sourceItemEffect(i int, effect ItemEffect, sign int32) bool {
	before := w.entities[i]
	s := w.entities[i].SourceNow()
	row := WornEffectOf(effect.Kind)
	if s.Class == 0 || row.Field == 0 {
		return false
	}
	amount := ItemEffectScalar(effect) * sign
	if w.build.ClearsSpeedModifier(int16(binary.LittleEndian.Uint16(s.Modifier[4:]))) {
		binary.LittleEndian.PutUint16(s.Modifier[4:], 0)
	}
	if row.Allows(s.Fighter) {
		if row.Field == WornTeach && s.HasSpellbook {
			if !w.keepsSpell(uint32(amount)) {
				return false
			}
			if _, ok := w.findSpell(uint32(amount)); !ok {
				return false
			}
			LearnBookSpell(&w.entities[i], uint16(amount), w.spells)
		}
		s.applyWorn(row, effect, amount, w.rules)
	}
	w.publishSourceDerived(i, s)
	if !w.deriveSource(i) {
		return false
	}
	// Only the direct health arm is damage. A lower maximum that clamps the
	// current health, as a removed Body or maximum-health lift does, is not.
	if row.pool == capHealth && amount < 0 {
		w.reportHealthLoss(before, i)
	}
	return true
}

func (s *SourceActor) applyWorn(row WornEffect, effect ItemEffect, amount int32, rules Rules) {
	switch row.pool {
	case capHealth:
		s.SetNumber(NumberHealth, potionPool(s.Number(NumberHealth), s.Number(NumberHealthMax), amount))
	case capMana:
		s.SetNumber(NumberMana, potionPool(s.Number(NumberMana), s.Number(NumberManaMax), amount))
	case liftHealth:
		s.AddNumber(NumberHealth, amount)
	case liftMana:
		s.AddNumber(NumberMana, amount)
	}
	if row.humanBlock && s.Class != 2 {
		switch row.Field {
		case WornDefence, WornAbsorption:
			n := NumberDefence + (row.number - NumberModDefence)
			s.AddNumber(n, amount)
			if row.creatureFloor && s.Number(n) < 0 {
				s.SetNumber(n, 0)
			}
		case WornSpeed:
			s.Stats[4] = intmath.Word(intmath.Add32(int32(int16(s.Stats[4])), amount))
		case WornSight:
			s.Sight += uint16(amount * row.scale)
		}
		return
	}
	at := row.offset
	switch row.width {
	case statByte:
		live := NumberBody + SourceNumber(row.Slot)
		if row.LiveStatOnly(effect.Mode) {
			s.SetNumber(live, rules.PermanentStat(s.Number(live), amount, s.Number(row.number)))
		} else {
			s.AddNumber(row.number, amount)
			s.AddNumber(live, amount)
		}
	case damageByte, wholeWord:
		s.AddNumber(row.number, amount)
		if row.Floor && s.Number(row.number) < 0 {
			s.SetNumber(row.number, 0)
		}
	case rawWord:
		sourceWordAdd(s.Modifier[:], at, amount*row.scale)
		if row.Floor && int16(binary.LittleEndian.Uint16(s.Modifier[at:])) < 0 {
			binary.LittleEndian.PutUint16(s.Modifier[at:], 0)
		}
	case elementBytes:
		d := row.ElementalDamage(effect.Operand)
		s.Modifier[at], s.Modifier[at+1], s.Modifier[at+2] = d.Base, d.Spread, row.Element
	case noStore:
		if row.Field == WornRotation {
			s.MoverSpeed += uint8(amount)
		}
	}
}
