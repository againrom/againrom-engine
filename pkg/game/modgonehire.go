package game

import (
	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// goneUnitHire reports a hired creature whose row the Units table does not have:
// no actor can be made of it.
func goneUnitHire(m mapload.PartyMember, t *mapload.Table) bool {
	if !m.UnitMember() || !m.Membership().Is(mapload.CampaignMember) || t == nil || t.Units == nil {
		return false
	}
	row := int(m.DefinitionRow)
	return row < 1 || row >= t.Units.Len()
}

// movedUnitHire is goneUnitHire under changed mods, where the row may be another
// creature's: the server number names the hire.
func movedUnitHire(m mapload.PartyMember, t *mapload.Table) bool {
	if goneUnitHire(m, t) {
		return true
	}
	hire := int32(m.CampaignHireID())
	if !m.UnitMember() || hire == 0 || t == nil || t.Units == nil {
		return false
	}
	row := t.Units.EntryParams(int(m.DefinitionRow))
	n, ok := data.UnitServerID(row)
	class, _, read := data.UnitKeyPair(row)
	return !ok || !read || class != m.Class || n != hire && (n-bankActor.ServerBase)/bankActor.ServerStride != hire
}

// leavable reports a thing that can go to somebody else: an empty slot is none,
// and the weapon a creature was born with stays with it.
func leavable(st sim.ItemStack) bool {
	return st.Count != 0 && (st.Code != 0 || st.Own != 0) && !st.InnateWeapon()
}

// settleHires gives each hired creature of the restored town the row and the
// class its hire has now. One whose creature no mod brings leaves the party and
// his things go to the first hero, or wait in the save for room. The bank keeps
// his hire.
func (src *originalSource) settleHires(s *CampaignSession, in *InstallResources, loss *modTownLoss) {
	c := secondOf(s)
	if !src.mods.changed || c == nil {
		return
	}
	state := c.hireState()
	state.town, state.table = s.Town, in.Table
	var party, gone []mapload.PartyMember
	var left []string
	for _, m := range s.Carried {
		if movedUnitHire(m, in.Table) {
			now, ok := hireMembers(c.hireProfile(), state, m.CampaignHireID(), 1)
			if !ok || !now[0].UnitMember() {
				gone, left = append(gone, m), append(left, m.ID)
				continue
			}
			m.Class, m.DefinitionRow, m.FigureFace = now[0].Class, now[0].DefinitionRow, now[0].FigureFace
		}
		party = append(party, m)
	}
	s.Carried = party
	if len(gone) == 0 {
		return
	}
	s.Town.refundCityGroups(s.Carried, left)
	fate := ui.ModFateLost
	if len(loss.mods.absent()) != 0 {
		fate = ui.ModFateKept
	}
	hands := townHands{s: s, in: in, guest: src.guest, loss: loss}
	for _, m := range gone {
		loss.add(ui.ModMismatchRow{Kind: ui.ModMismatchHire, Fate: fate, What: m.Name})
		worn := mapload.MemberItemEquipment(m, in.Table)
		var things []sim.ItemStack
		for _, it := range sim.Worn(&worn) {
			things = append(things, sim.StackItem(it, 1))
		}
		for _, p := range m.Positions {
			things = append(things, sim.StackItem(p.Item, 1))
		}
		for _, st := range append(things, cityMemberStacks(m, in.Table)...) {
			if st.ObjectID, st.NativeRecord = 0, nil; !leavable(st) {
				continue
			}
			if at, ok := hands.thing(keptThing{}, st, 0); !ok {
				mark, _ := itemMarkOf(loss.mods.items, st.ItemInstance)
				v := newKeptThing(keptHolder{}, mark, st.ItemInstance, st.Count, 0, "")
				loss.kept.Things = append(loss.kept.Things, v)
				hands.tell(at, v.waits(hands))
			}
		}
	}
}
