package sim

import "slices"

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

// LooseCommand is c for a World that holds the things of w without their
// numbers: the mark is the thing's loose one, and the place in the pack is
// where the thing lies now, which tells it from an equal one beside it.
func (w *World) LooseCommand(c Command) Command {
	i := indexOfEntity(w.entities, c.Entity)
	if c.Item == 0 || i < 0 || commandKinds[c.Kind].PlayerScoped {
		return c
	}
	for k, s := range w.carried[i] {
		if s.Count == 0 || s.ObjectID == 0 || itemMark(s.ItemInstance) != c.Item {
			continue
		}
		switch commandKinds[c.Kind].CarriedItem {
		case CommandItemNone:
		case CommandItemSpell:
			c = c.withPackPlace(ItemSlot(k))
		default:
			c.X = int32(k)
		}
		c.Item = looseItemMark(s.ItemInstance)
		return c
	}
	worn := slices.Clone(w.equipment[i][:])
	for _, p := range w.positions[c.Entity] {
		worn = append(worn, w.wornItem(i, p.Slot))
	}
	for _, item := range worn {
		if item.ObjectID != 0 && itemMark(item) == c.Item {
			c.Item = looseItemMark(item)
			break
		}
	}
	return c
}

type packPlaces map[uint32][]int

// wornPlace is one worn place of one unit.
type wornPlace struct {
	unit EntityID
	slot int
}

func (c Command) matchesWorn(worn [EquipSlots]ItemInstance, slot int, extra ...Position) bool {
	if c.Item == 0 {
		return true
	}
	if slot > len(worn) {
		item := Positioned(extra, slot)
		return !item.Empty() && (itemMark(item) == c.Item || looseItemMark(item) == c.Item)
	}
	if slot < 1 {
		return false
	}
	item := worn[slot-1]
	return itemMark(item) == c.Item || looseItemMark(item) == c.Item
}

func (c Command) unboundPlaces(pack []ItemStack) []int {
	var places []int
	for k, s := range pack {
		if s.ObjectID == 0 && s.Count != 0 && itemMark(s.ItemInstance) == c.Item {
			places = append(places, k)
		}
	}
	return places
}

// Equal unbound stacks keep their relative order when other items move.
// Remember their starting places for this advance. A consumed or merged
// stack leaves the list only when the command actually takes it.
func (w *World) repeatedPlaces(cmds []Command) map[EntityID]packPlaces {
	if len(cmds) < 2 {
		return nil
	}
	var places map[EntityID]packPlaces
	for _, c := range cmds {
		if c.Item == 0 || commandKinds[c.Kind].CarriedItem == CommandItemNone {
			continue
		}
		if places == nil {
			places = make(map[EntityID]packPlaces)
		}
		p := places[c.Entity]
		if _, seen := p[c.Item]; seen {
			continue
		}
		i := indexOfEntity(w.entities, c.Entity)
		if i < 0 {
			continue
		}
		if p == nil {
			p = packPlaces{}
			places[c.Entity] = p
		}
		group := c.unboundPlaces(w.carried[i])
		if len(group) < 2 {
			group = nil
		}
		p[c.Item] = group
	}
	return places
}

func (p packPlaces) after(c Command, pack []ItemStack) {
	group := p[c.Item]
	if len(group) == 0 || commandKinds[c.Kind].CarriedItem == CommandItemNone {
		return
	}
	if len(c.unboundPlaces(pack)) < len(group) {
		if k := slices.Index(group, c.ItemPlace()); k >= 0 {
			p[c.Item] = slices.Delete(group, k, k+1)
		}
	}
}

// ItemPlace returns the zero-based slot of an order on a carried item.
func (c Command) ItemPlace() int {
	if commandKinds[c.Kind].CarriedItem == CommandItemSpell {
		return int(int32(c.Spell) | int32(c.PackHigh)<<16)
	}
	return int(c.X)
}

// FindItemIn moves the order to the nearest matching stack, or reports that
// the item has gone. An order without a mark keeps its place.
func (c *Command) FindItemIn(pack []ItemStack) bool {
	return c.findItemIn(pack, nil)
}

func (c *Command) findItemIn(pack []ItemStack, places packPlaces) bool {
	slot := commandKinds[c.Kind].CarriedItem
	if c.Item == 0 || slot == CommandItemNone {
		return true
	}
	place := c.ItemPlace()
	found, away := -1, 0
	if group := places[c.Item]; group != nil {
		rank := slices.Index(group, place)
		current := c.unboundPlaces(pack)
		if rank < 0 || rank >= len(current) {
			return false
		}
		found = current[rank]
	} else {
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
	}
	if found < 0 {
		return false
	}
	if slot == CommandItemSpell {
		*c = c.withPackPlace(ItemSlot(found))
	} else {
		c.X = int32(found)
	}
	return true
}
