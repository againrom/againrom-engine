package sim

import (
	"slices"

	"againrom/pkg/rules"
	"againrom/pkg/shopstock"
)

// Enchant lists the possible changes when Effect is zero, else makes one copy.
func (item ItemInstance) Enchant(wish rules.Enchantment, fresh int32, shop shopstock.Enchant, offers [256]bool) (made ItemInstance, choices []rules.EnchantChoice) {
	effects := item.Effects
	index := func(kind uint8) int {
		return slices.IndexFunc(effects, func(e ItemEffect) bool { return e.Kind == kind })
	}
	if wish.Replace != 0 {
		at := index(wish.Replace)
		if at < 0 {
			return
		}
		effects = slices.Delete(slices.Clone(effects), at, at+1)
	}
	left := EnchantLeft(fresh, effects, shop.InnRow)
	if left <= 0 {
		return
	}
	for tag := 1; tag < ItemEffectCount; tag++ {
		kind := uint8(tag)
		if kind == ItemEffectDamage || kind == wish.Replace || wish.Effect != 0 && kind != wish.Effect {
			continue
		}
		row, ok := shop.InnRow(kind)
		if !ok || row.Cap <= 0 || row.Cost <= 0 || row.Ceiling <= 0 && row.Maximum <= 0 {
			continue
		}
		at := index(kind)
		minimum := int64(1)
		var op uint32
		if at >= 0 {
			op = effects[at].Operand
		} else {
			if kind == ItemEffectCast || !offers[kind] || !shop.Compatible(kind, effects) {
				continue
			}
			minimum = max(minimum, int64(row.Minimum))
		}
		limit := min(row.Room(op), left/int64(row.Cost))
		if row.Form == shopstock.FormRange {
			limit = min(limit, 255-int64(shopstock.OperandBase(op)))
		}
		if limit < minimum {
			continue
		}
		if wish.Effect == 0 {
			choices = append(choices, rules.EnchantChoice{
				ItemChoice: rules.ItemChoice{Axis: "effect", Word: WornEffectOf(kind).Word, Place: tag},
				Value:      row.Form.Value(op), Minimum: minimum, Limit: limit,
			})
			continue
		}
		if wish.Amount < minimum || wish.Amount > limit {
			return
		}
		item.Effects = effects
		made = item.Clone()
		if at < 0 {
			at = len(effects)
			made.Effects = append(made.Effects, ItemEffect{Kind: kind})
		}
		made.RaiseEffect(at, row, wish.Amount, left, fresh, false)
		return
	}
	return
}
