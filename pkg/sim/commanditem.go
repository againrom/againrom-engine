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

func (w *World) findCommandItem(i int, c *Command) bool {
	return c.Item == 0 || c.FindItemIn(w.carried[i])
}

// FindItemIn moves the order to the nearest matching stack, or reports that
// the item has gone. An order without a mark keeps its place.
func (c *Command) FindItemIn(pack []ItemStack) bool {
	slot := commandKinds[c.Kind].CarriedItem
	if c.Item == 0 || slot == CommandItemNone {
		return true
	}
	place := int(c.X)
	if slot == CommandItemSpell {
		place = int(c.Spell)
	}
	found, away := -1, 0
	for _, mark := range []func(ItemInstance) uint32{itemMark, looseItemMark} {
		for k := range pack {
			d := max(k-place, place-k)
			if (found < 0 || d < away) && mark(pack[k].ItemInstance) == c.Item {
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
	if slot == CommandItemSpell {
		c.Spell = uint16(found)
	} else {
		c.X = int32(found)
	}
	return true
}
