package mapload

import (
	"againrom/pkg/data"
	"againrom/pkg/mod"
	"againrom/pkg/rules"
	"againrom/pkg/shopstock"
	"againrom/pkg/sim"
)

// BasePair is one base pair of an item's stream: its tag and its number.
type BasePair struct {
	Tag   byte
	Value int64
}

// ItemBasePairs gives the numbers before effects (ITEM-155). The card alone
// shows range for a ranged weapon without fighter stats (DIV-1757).
func ItemBasePairs(code data.ItemCode, table *Table, stored bool) []BasePair {
	if table == nil {
		return nil
	}
	if w, err := data.WeaponFromCode(code, table.Shapes, table.Materials, table.Weapons); err == nil {
		pairs := WeaponBasePairs(code, w, table)
		if !stored && len(pairs) == 0 && (w.Ranged() || w.AttackType == data.SkillShoot) && uint8(w.Range) > 1 {
			return []BasePair{{38, int64(uint8(w.Range))}}
		}
		return pairs
	}
	worn := func(defence, absorption int32) []BasePair {
		pairs := []BasePair{{15, int64(uint8(defence))}}
		if absorption > 0 {
			pairs = append(pairs, BasePair{16, int64(uint8(absorption))})
		}
		return pairs
	}
	if a, err := data.ArmorFromCode(code, table.Shapes, table.Materials, table.Armors); err == nil {
		return worn(a.Defence, a.Absorption)
	}
	if table.Shields != nil {
		if s, err := data.ShieldFromCode(code, table.Shapes, table.Materials, table.Shields); err == nil {
			return worn(s.Defence, s.Absorption)
		}
	}
	return nil
}

// WeaponBasePairs gives the fighter lines in stream order (ITEM-211).
func WeaponBasePairs(code data.ItemCode, w data.Weapon, table *Table) []BasePair {
	suitable, known := data.SuitabilityFromCode(code, table.Weapons, table.Shields, table.Armors)
	if !known || !suitable.Fighter {
		return nil
	}
	pairs := []BasePair{{13, int64(w.DamageBase)}, {14, int64(w.DamageSpread)}}
	if w.ToHit > 0 {
		pairs = append(pairs, BasePair{12, int64(w.ToHit)})
	}
	if w.Defence > 0 {
		pairs = append(pairs, BasePair{15, int64(w.Defence)})
	}
	if uint8(w.Range) > 1 {
		pairs = append(pairs, BasePair{38, int64(uint8(w.Range))})
	}
	return pairs
}

func slotWord(t *Table, code data.ItemCode) string {
	if m, ok := PositionFor(t, code.Word()); ok {
		return m.Position.Key
	}
	for _, slot := range mod.EquipmentSlots() {
		if slot.Number == code.Class() {
			return slot.Name
		}
	}
	return ""
}

func (s *scriptWords) ItemDetails(item *sim.ItemInstance, out *rules.ItemFacts) {
	t := s.table
	if t == nil {
		return
	}
	code := CodeOf(*item)
	out.Weight = int64(partyItemWeight(*item, t))
	if !code.Family().Equipment() {
		return
	}
	out.Capacity = int64(NewItemCapacity(code, t))
	shop := shopstock.Enchant{Row: itemPriceRow(t)}
	if t.Magic != nil {
		shop.Effects = t.Magic
	}
	out.Free = out.Capacity - shop.Points(itemClass(code), ItemBonuses(*item))
	out.Slot = slotWord(t, code)
	suit, known := data.SuitabilityFromCode(code, t.Weapons, t.Shields, t.Armors)
	switch {
	case !known || suit.Fighter && suit.Mage:
		out.Wearer = "any"
	case suit.Fighter:
		out.Wearer = "fighter"
	case suit.Mage:
		out.Wearer = "mage"
	}
	_, _, cast := item.CastSpell()
	for _, p := range ItemBasePairs(code, t, cast) {
		switch p.Tag {
		case 13:
			out.DamageMin = p.Value
		case 14:
			out.DamageMax = out.DamageMin + p.Value
		case 12:
			out.ToHit = p.Value
		case 15:
			out.Defence = p.Value
		case 16:
			out.Armor = p.Value
		case 38:
			out.Range = p.Value
		}
	}
}
