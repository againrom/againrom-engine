package mapload

import "againrom/pkg/sim"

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
