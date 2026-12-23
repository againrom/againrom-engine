package mapload

import (
	"slices"

	"againrom/pkg/sim"
)

// PackAt is the insert index of the member's pack: his carried load's
// container field, or his own where he has no carried load.
func (p PartyMember) PackAt() sim.PackIndex {
	if p.Carry != nil && p.Carry.LiveLoad != nil {
		return sim.PackIndexOf(p.Carry.LiveLoad.Inventory.InsertIndex)
	}
	return p.PackIndex
}

// StorePackAt writes the insert index of the member's pack.
func (p *PartyMember) StorePackAt(at sim.PackIndex) {
	if p.Carry == nil || p.Carry.LiveLoad == nil {
		p.PackIndex = at
		return
	}
	p.PackIndex = 0
	if load := *p.Carry.LiveLoad; load.Inventory.ContainerPresent {
		load.Inventory.InsertIndex = at.Field(sim.NewPackIndex)
		carry := *p.Carry
		carry.LiveLoad = &load
		p.Carry = &carry
	}
}

// carriedPackIndex is the member's own index an actor leaves a mission with;
// a load record carries its own.
func carriedPackIndex(e sim.Entity) sim.PackIndex {
	if e.ActorLoad.Present {
		return 0
	}
	return e.PackIndex
}

// PackElements is the units of a flat pack by element, those one pack cell
// holds (sim.CanMergeItemValues), in the order the elements stand.
func PackElements(items []sim.ItemInstance) [][]sim.ItemInstance {
	var out [][]sim.ItemInstance
	// Joined units share a code: compare only with the elements of that code.
	byCode := map[uint16][]int{}
	for _, item := range items {
		found := -1
		for _, k := range byCode[item.Code] {
			if sim.CanMergeItemValues(out[k][0], item) {
				found = k
				break
			}
		}
		if found < 0 {
			byCode[item.Code] = append(byCode[item.Code], len(out))
			out = append(out, []sim.ItemInstance{item})
			continue
		}
		out[found] = append(out[found], item)
	}
	return out
}

// AddToPack is a flat pack with units added as the World's add does it: each
// joins the first element it equals, whose price and fields stay
// (ITEM-MERGE-129), or enters at the insert index at.
func AddToPack(items []sim.ItemInstance, at sim.PackIndex, units ...sim.ItemInstance) []sim.ItemInstance {
	elements := PackElements(items)
	for _, u := range units {
		k, joined := at.Enter(len(elements), func(k int) bool { return sim.CanMergeItemValues(elements[k][0], u) })
		if joined {
			form := elements[k][0].Clone()
			form.ObjectID = u.ObjectID
			elements[k] = append(elements[k], form)
			continue
		}
		elements = slices.Insert(elements, k, []sim.ItemInstance{u})
	}
	return slices.Concat(elements...)
}
