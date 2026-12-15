package mapload

import (
	"againrom/pkg/data"
	"againrom/pkg/shopstock"
	"againrom/pkg/sim"
)

// LowerOverCapacity is an equipment item as the session server's load leaves
// it (R2-ENGINE-4235): while the item's enchantment capacity, its shape and
// material capacity less the summed effect points, is below 0 and its first
// effect has a value of at least 2, that value drops by 1. Items of other
// families and items without effects keep their form. Which items the server
// exempts from the loop is Unknown.
func LowerOverCapacity(item sim.ItemInstance, t *Table) sim.ItemInstance {
	if item.Empty() || len(item.Effects) == 0 || t == nil || t.Shapes == nil || t.Materials == nil || t.Magic == nil {
		return item
	}
	code := data.ItemCode(item.Code)
	if !code.Family().Equipment() {
		return item
	}
	rowOf := func(tag uint8) shopstock.EffectRow {
		row, _ := shopstock.EffectRowOf(t.Magic, shopstock.InnTagRules, tag)
		return row
	}
	capacity := func(effects []sim.ItemEffect) int64 {
		left := int64(data.ItemMagCap(t.Shapes, t.Materials, code.C(), code.A()))
		for _, e := range effects {
			left -= rowOf(e.Kind).Points(e.Operand)
		}
		return left
	}
	effects := append([]sim.ItemEffect(nil), item.Effects...)
	first := rowOf(effects[0].Kind)
	for capacity(effects) < 0 {
		cur := first.Form.Value(effects[0].Operand)
		if cur < 2 {
			break
		}
		next := first.Raise(effects[0].Operand, ^uint32(0))
		if first.Form.Value(next) >= cur {
			break
		}
		effects[0].Operand = next
	}
	item.Effects = effects
	return item
}
