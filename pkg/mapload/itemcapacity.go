package mapload

import (
	"againrom/pkg/data"
	"againrom/pkg/intmath"
	"againrom/pkg/shopstock"
	"againrom/pkg/sim"
)

// NewItemCapacity is the capacity +0x48 a new item of code is made with
// (ITEM-ARMFILL-032, R2-ENGINE-5645): 0 outside the equipment families.
func NewItemCapacity(c data.ItemCode, t *Table) int32 {
	if t == nil || t.Shapes == nil || t.Materials == nil || !c.Family().Equipment() {
		return 0
	}
	return data.CodeMagCap(c, t.Shapes, t.Materials, t.Weapons, t.Shields, t.Armors)
}

// SettleCapacity drops the capacity a loaded item holds where it is a new
// item's, or the word a record has for a new item's past it, so a loaded plain
// piece and a made one are one value.
func SettleCapacity(item sim.ItemInstance, t *Table) sim.ItemInstance {
	if t != nil && t.Shapes != nil && t.Materials != nil {
		fresh := NewItemCapacity(CodeOf(item), t)
		item.LoadedWord = item.LoadedWord.Settled(fresh).Settled(int32(int16(intmath.Word(fresh))))
	}
	return item
}

// LowerOverCapacity is an equipment item as the session server's load leaves
// it (R2-ENGINE-4235): while the item's enchantment capacity, its shape and
// material capacity less the summed effect points, is below 0 and its first
// effect has a value of at least 2, that value drops by 1. Items of other
// families and items without effects keep their form. An item with a price
// of 2 is exempt from that loop and takes the tag-2 cap of 3 instead; what
// the exemption selects is Medium. The item holds the capacity left. The
// client's over-capacity flag (+0x50) is not kept: no engine rule reads it.
func LowerOverCapacity(item sim.ItemInstance, t *Table) sim.ItemInstance {
	if item.Empty() || len(item.Effects) == 0 || t == nil || t.Shapes == nil || t.Materials == nil || t.Magic == nil {
		return item
	}
	code := CodeOf(item)
	if !code.Family().Equipment() {
		return item
	}
	rowOf := func(tag uint8) shopstock.EffectRow {
		row, _ := shopstock.EffectRowOf(t.Magic, shopstock.InnTagRules, tag)
		return row
	}
	capacity := func(effects []sim.ItemEffect) int64 {
		left := int64(data.CodeMagCap(code, t.Shapes, t.Materials, t.Weapons, t.Shields, t.Armors))
		for _, e := range effects {
			left -= rowOf(e.Kind).Points(e.Operand)
		}
		return left
	}
	counted := func(effects []sim.ItemEffect) sim.ItemInstance {
		item.Effects = effects
		item.LoadedWord = item.LoadedWord.WithCapacity(intmath.Clamp32(capacity(effects))).Settled(NewItemCapacity(code, t))
		return item
	}
	effects := append([]sim.ItemEffect(nil), item.Effects...)
	first := rowOf(effects[0].Kind)
	floor, exempt := int64(2), false
	if item.Price == 2 {
		// L2.17845 is 1 for an item with an effect list (+0x2c) and price
		// word (+0x1c) 2: it skips the capacity loop and caps a first effect
		// of tag 2 at 3 unless the material (+0x46) is 4 or 2.
		exempt = true
		if effects[0].Kind != 2 || data.BaseMaterial(code.A()) == 4 || data.BaseMaterial(code.A()) == 2 {
			return counted(effects)
		}
		floor = 4
	}
	for exempt || capacity(effects) < 0 {
		cur := first.Form.Value(effects[0].Operand)
		if cur < floor {
			break
		}
		next := first.Raise(effects[0].Operand, ^uint32(0))
		if first.Form.Value(next) >= cur {
			break
		}
		effects[0].Operand = next
	}
	return counted(effects)
}
