package sim

import "slices"

// InnEnchantData is what the map's tables give the Inn's enchant reward
// (R2-ENGINE-3890): the capacity a worn piece's code starts with, and the
// effect row of a tag, whose weight C is element 0 and whose maximum M
// element 2.
type InnEnchantData struct {
	Capacity func(code uint16) int32
	Row      func(tag uint8) (weight, maximum int32, ok bool)
}

const (
	innEnchantTagCast   = 0x29
	innEnchantRangeLow  = 0x2c
	innEnchantRangeHigh = 0x31
)

// innEnchantValue is the value of an effect the limit reads and the size the
// level pays for: a cast's power word, a ranged effect's base plus spread,
// else the operand.
func innEnchantValue(e ItemEffect) int64 {
	switch {
	case e.Kind == innEnchantTagCast:
		return int64(e.Operand >> 16)
	case e.Kind >= innEnchantRangeLow && e.Kind <= innEnchantRangeHigh:
		return int64(e.Operand&0xff) + int64(e.Operand>>8&0xff)
	}
	return int64(e.Operand)
}

// innEnchantLimit is L of R2-ENGINE-3890 for an effect of value v and row
// maximum m: the least of the tag's cap and the room under the maximum. This
// build reads RU's min(M - v, cap) in both roots and skips a piece whose L is
// not above 0 (DIV-6231).
func innEnchantLimit(tag uint8, v, m int64) int64 {
	var limit int64
	switch {
	case tag >= 2 && tag <= 5, tag >= 0x10 && tag <= 0x13:
		limit = 1
	case tag == 8, tag == 0xb:
		limit = 20
	case tag == 6, tag == 7, tag == 9, tag == 0xa, tag == 0xc, tag == 0xd, tag == 0xf, tag == 0x2b:
		limit = 8
	case tag >= 0x14 && tag <= 0x25:
		limit = 5
	case tag == innEnchantTagCast:
		return min(100-v, 8)
	case tag >= innEnchantRangeLow && tag <= innEnchantRangeHigh:
		limit = 8
	default:
		return 0
	}
	return min(m-v, limit)
}

// innEnchantRaise adds a to the effect's field.
func innEnchantRaise(e *ItemEffect, a uint32) {
	switch {
	case e.Kind == innEnchantTagCast:
		e.Operand += a << 16
	case e.Kind >= innEnchantRangeLow && e.Kind <= innEnchantRangeHigh:
		e.Operand = e.Operand&^0xff | (e.Operand+a)&0xff
	default:
		e.Operand += a
	}
}

// innEnchantCopy is the one copy of a worn piece with its first effect
// raised that the reward list ends in, and the slot it was copied from
// (R2-ENGINE-3890). reward is the clamped R. It returns false when the gate
// fails or no worn piece qualifies. The draw among the copies is the last
// event, as in the original.
func (w *World) innEnchantCopy(hero int, reward int64, privilege byte) (ItemInstance, uint8, bool) {
	data := w.innMap.Enchant
	if data.Capacity == nil || data.Row == nil {
		return ItemInstance{}, 0, false
	}
	trained := 0
	for s := int32(1); s <= 5; s++ {
		if w.trainedSkill(hero, s) > 75 {
			trained++
		}
	}
	if !(trained >= 4 && reward >= 1000000) && privilege <= 50 {
		return ItemInstance{}, 0, false
	}
	var copies []ItemInstance
	var slots []uint8
	for slot := 1; slot <= EquipSlots; slot++ {
		worn := w.equipment[hero][slot-1]
		if worn.Empty() || len(worn.Effects) == 0 || worn.Kind == 3 || worn.Kind == 4 {
			continue
		}
		level := int64(data.Capacity(worn.Code))
		for _, e := range worn.Effects {
			weight, _, _ := data.Row(e.Kind)
			level -= innEnchantValue(e) * int64(weight)
		}
		first := worn.Effects[0]
		weight, maximum, ok := data.Row(first.Kind)
		if !ok || level <= 0 || int64(weight) > level {
			continue
		}
		limit := innEnchantLimit(first.Kind, innEnchantValue(first), int64(maximum))
		if limit <= 0 {
			continue
		}
		a := max(1, reward*limit/8000000)
		a = min(a, limit)
		if weight > 0 && a*int64(weight) > level {
			a = level / int64(weight)
		}
		piece := worn.Clone()
		piece.ObjectID = 0
		piece.Effects = slices.Clone(piece.Effects)
		innEnchantRaise(&piece.Effects[0], uint32(a))
		copies = append(copies, piece)
		slots = append(slots, uint8(slot))
	}
	if len(copies) == 0 {
		return ItemInstance{}, 0, false
	}
	pick := w.rng.uniform(int32(len(copies) - 1))
	return copies[pick], slots[pick], true
}

// innEnchant takes the enchant entry: the copy is worn in place of the piece
// in its slot through the shop's wear path, which refuses what the unit may
// not wear, and the displaced piece is destroyed. An empty slot or a refused
// equip leaves the unit as before; the list is spent either way
// (R2-ENGINE-3891, DIV-6231).
func (w *World) innEnchant(e Entity, q InnQuest, piece ItemInstance) bool {
	i := indexOfEntity(w.entities, e.ID)
	slot := int(q.Enchant)
	if i < 0 || slot < 1 || slot > EquipSlots {
		return false
	}
	held := w.equipment[i][slot-1]
	if held.Empty() {
		return true
	}
	if !w.WearCarried(e.ID, []ItemStack{StackItem(piece, 1)}, []WearStep{{Item: piece, Slot: slot}}) {
		return true
	}
	for k, stack := range w.carried[i] {
		if SameUnit(held, stack.Instance(), UnitDeal) {
			w.TradeCarried(e.ID, []int{k}, nil, w.Purse(e.Owner))
			break
		}
	}
	return true
}
