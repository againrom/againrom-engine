package game

import (
	"slices"

	"againrom/pkg/mapload"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
)

// The rows of a member's save name a thing by its place, as a mission's do. A
// place below the hand's -1 and the set after the second belong to the second
// game's bag, which the hero's own record does not hold.
const (
	handSetInHand int32 = -1
	handSetInBag  int32 = -2
	handSetOfBag  uint8 = 2
)

// memberHandSets names the marked things of p by their places. units is his
// pack as the save holds it, unit by unit.
func memberHandSets(p mapload.PartyMember, units []sim.ItemInstance) []sim.SavedHandSet {
	var out []sim.SavedHandSet
	worn := memberWornItems(p)
	own := map[uint32]bool{}
	for set, marks := range p.HandSets {
		for hand, m := range marks {
			if m == 0 {
				continue
			}
			own[m] = true
			row := sim.SavedHandSet{Set: uint8(set), Hand: uint8(hand), Pack: handSetInBag, Mark: m}
			if v := worn[hand]; v.HandMark() == m {
				row.Pack, row.Code = handSetInHand, v.Code
			} else if k := slices.IndexFunc(units, func(u sim.ItemInstance) bool { return u.HandMark() == m }); k >= 0 {
				row.Pack, row.Code = int32(k), units[k].Code
			}
			out = append(out, row)
		}
	}
	for k, u := range units {
		if m := u.HandMark(); m != 0 && !own[m] {
			out = append(out, sim.SavedHandSet{Set: handSetOfBag, Pack: int32(k), Code: u.Code, Mark: m})
		}
	}
	return out
}

func memberPackUnits(p mapload.PartyMember) []sim.ItemInstance {
	if p.Carry != nil && len(p.Carry.ItemInstances) != 0 {
		return p.Carry.ItemInstances
	}
	return p.CarriedItems
}

func memberWornItems(p mapload.PartyMember) [sim.EquipSlots]sim.ItemInstance {
	if p.Carry != nil {
		return p.Carry.EquippedItems
	}
	return p.WornItems
}

func stackedUnits(stacks []sim.ItemStack) []sim.ItemInstance {
	var out []sim.ItemInstance
	for _, s := range stacks {
		for range s.Count {
			out = append(out, s.Instance())
		}
	}
	return out
}

// seatMemberHandSets gives p the sets of a save. A place that holds another
// thing now, or a stack, takes no mark, so its set lacks that thing.
func seatMemberHandSets(p *mapload.PartyMember, rows []sim.SavedHandSet) {
	c := p.Carry
	for _, r := range rows {
		if r.Mark == 0 || r.Hand > 1 {
			continue
		}
		if int(r.Set) < len(p.HandSets) {
			p.HandSets[r.Set][r.Hand] = r.Mark
		}
		mark := func(v *sim.ItemInstance) {
			if v.Code == r.Code && !v.Empty() {
				*v = v.WithHandMark(r.Mark)
			}
		}
		unit := func(items []sim.ItemInstance) {
			if int64(r.Pack) < int64(len(items)) {
				mark(&items[r.Pack])
			}
		}
		switch {
		case r.Pack == handSetInHand:
			mark(&p.WornItems[r.Hand])
			if c != nil {
				mark(&c.EquippedItems[r.Hand])
			}
		case r.Pack >= 0 && c == nil:
			unit(p.CarriedItems)
		case r.Pack >= 0:
			if c.OrderedStacks != nil {
				cell := packCellAt(c.OrderedStacks, r.Pack)
				if cell < 0 || c.OrderedStacks[cell].Count != 1 {
					continue
				}
				mark(&c.OrderedStacks[cell].ItemInstance)
			}
			unit(c.ItemInstances)
			unit(p.CarriedItems)
		}
	}
}

// packCellAt is the cell that holds the unit at of a pack, or -1.
func packCellAt(stacks []sim.ItemStack, at int32) int {
	left := int64(at)
	for k, s := range stacks {
		if left < int64(s.Count) {
			return k
		}
		left -= int64(s.Count)
	}
	return -1
}

// hands follows the codes and the lost things of another set of mods in a
// member's rows; units is his pack where the record holds it whole.
func (r *recordCodes) hands(rows []sim.SavedHandSet, units []sim.ItemInstance) []sim.SavedHandSet {
	out := rows[:0]
	for _, row := range rows {
		if row.Pack >= handSetInHand {
			next, ok := r.quiet(row.Code)
			if !ok {
				continue
			}
			row.Code = next
			for _, u := range units[:min(max(int(row.Pack), 0), len(units))] {
				if _, held := r.quiet(u.Code); !held {
					row.Pack--
				}
			}
		}
		out = append(out, row)
	}
	return out
}

// dropLostHands empties the places of a town save's sets whose things are gone:
// neither with the party, nor on the shop's table, nor in the bag.
func (s *Snapshot) dropLostHands() {
	held := map[uint32]bool{}
	see := func(items ...sim.ItemInstance) {
		for _, v := range items {
			held[v.HandMark()] = true
		}
	}
	for _, p := range s.Party {
		see(memberPackUnits(p)...)
		for _, v := range memberWornItems(p) {
			see(v)
		}
	}
	if s.shop != nil {
		for _, place := range s.shop.table {
			see(place.ShopItem.Instance())
		}
	}
	if s.second != nil {
		for _, p := range s.second.Party {
			for _, row := range p.HandSets {
				held[row.Mark] = true
			}
		}
	}
	for i := range s.Party {
		for set := range s.Party[i].HandSets {
			for hand, m := range s.Party[i].HandSets[set] {
				if !held[m] {
					s.Party[i].HandSets[set][hand] = 0
				}
			}
		}
	}
}

// seatPartyHandSets gives a new mission the sets its people bring: the party in
// its order, then the companions the map places. A mission with no weapon
// decision starts with no set.
func seatPartyHandSets(c carrierSeat) error {
	if !c.r.fresh() || c.ms == nil || c.ms.World == nil {
		return nil
	}
	w := c.ms.World
	var owners []sim.HandSetOwner
	if w.Rules().Decision(rules.Weapon).Decide != nil {
		seen := map[sim.EntityID]bool{}
		bring := func(id sim.EntityID, p mapload.PartyMember) {
			if p.HandSets != (sim.HandMarks{}) && !seen[id] {
				seen[id] = true
				owners = append(owners, sim.HandSetOwner{Actor: id, Marks: p.HandSets})
			}
		}
		for i, id := range c.ms.Start.IDs {
			if i < len(c.ms.Party) {
				bring(id, c.ms.Party[i])
			}
		}
		for _, id := range rosterCompanions(c.ms.Start.Roster) {
			bring(id, c.ms.Start.Roster[id])
		}
	}
	w.TakeHandSets(owners)
	return nil
}

// ownHands is item as the shown member takes it off the table: a thing another
// member put there is his no more, and no set of his names it.
func (t *shopController) ownHands(item ShopItem) ShopItem {
	m := t.shopPartyMember(t.shopMemberIndex())
	if m != nil && slices.ContainsFunc(item.Owners, func(o shopOwnerQuantity) bool { return o.PartyID != m.ID }) {
		item.HandMark = 0
	}
	return item
}

func (g *currentGuest) keepsHandSets() bool {
	for ; g != nil; g = g.Previous {
		if g.Start != nil && len(g.Start.HandSets) != 0 || g.Member != nil && len(g.Member.HandSets) != 0 ||
			slices.ContainsFunc(g.Party, func(p currentPartyMember) bool { return len(p.HandSets) != 0 }) {
			return true
		}
	}
	return false
}
