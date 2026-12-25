package sim

// A command on a carried item names it twice: by its place in the pack, and by
// a mark of what it is. The place is the one the player saw; the commands that
// were given before it can move the item to another place by the time it is
// applied.

// itemMark is a number for what an item is: UnitForm's code, kind, price and
// effects, and the saved object of a stack that has one, which tells it from an
// equal stack beside it. It is never zero.
func itemMark(item ItemInstance) uint32 {
	h := uint32(2166136261)
	add := func(v uint32) {
		for range 4 {
			h = (h ^ v&0xff) * 16777619
			v >>= 8
		}
	}
	add(uint32(item.Code) | uint32(item.Kind)<<16)
	if item.Own != 0 {
		add(uint32(item.Own))
	}
	add(uint32(item.Price))
	for _, e := range item.Effects {
		add(uint32(e.Kind) | uint32(e.Mode)<<8)
		add(e.Operand)
	}
	if id := uint64(item.ObjectID); id != 0 {
		add(uint32(id))
		add(uint32(id >> 32))
	}
	return max(h, 1)
}

// looseItemMark is itemMark without the saved object: the mark an older save
// holds.
func looseItemMark(item ItemInstance) uint32 {
	item.ObjectID = 0
	return itemMark(item)
}

// findCommandItem puts into c the place its item has now in the pack of entity
// i, the nearest one when several are alike. It answers false when the pack
// holds no such item any more. A command without a mark keeps its place.
func (w *World) findCommandItem(i int, c *Command) bool {
	if c.Item == 0 {
		return true
	}
	var place int
	switch c.Kind {
	case KindEquip, KindRearrangeCarried, KindReadBook, KindUsePotion:
		place = int(c.X)
	case KindDropCarried, KindUseScroll, KindUseScrollAt:
		place = int(c.Spell)
	default:
		return true
	}
	found, away := -1, 0
	for _, mark := range []func(ItemInstance) uint32{itemMark, looseItemMark} {
		for k := range w.carried[i] {
			d := max(k-place, place-k)
			if (found < 0 || d < away) && mark(w.carried[i][k].ItemInstance) == c.Item {
				found, away = k, d
			}
		}
		if found >= 0 {
			break
		}
	}
	if found < 0 {
		return false
	}
	switch c.Kind {
	case KindDropCarried, KindUseScroll, KindUseScrollAt:
		c.Spell = uint16(found)
	default:
		c.X = int32(found)
	}
	return true
}
