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
	if !m.Membership().ByRow() || t == nil || t.Units == nil {
		return false
	}
	row := int(m.DefinitionRow)
	return row < 1 || row >= t.Units.Len()
}

// movedUnitHire is goneUnitHire under changed mods, where the row may be another
// creature's: the server number names the hire, and the class alone that of a
// mod.
func movedUnitHire(m mapload.PartyMember, t *mapload.Table) bool {
	if goneUnitHire(m, t) {
		return true
	}
	hire, own := int32(m.CampaignHireID()), m.Membership().Own()
	if !m.UnitMember() || hire == 0 && !own || t == nil || t.Units == nil {
		return false
	}
	row := t.Units.EntryParams(int(m.DefinitionRow))
	n, ok := data.UnitServerID(row)
	class, _, read := data.UnitKeyPair(row)
	if own {
		return !read || class != m.Class
	}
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
// his hire. So goes a man of a mod's own hire that has no row now, creature or
// person; his gear and his bag go with him, for a town's hire has only what his
// row gives, and each switch of the mod would give it once more. A mod whose
// hire comes back has his squad built from his entry.
func (src *originalSource) settleHires(s *CampaignSession, in *InstallResources, loss *modTownLoss) error {
	if s.Town == nil || !src.mods.changed && s.Town.hires() == s.Town.everyHire() {
		return nil
	}
	var state hireState
	if c := secondOf(s); c != nil {
		state = c.hireState()
	}
	state.town, state.table = s.Town, in.Table
	var party, gone []mapload.PartyMember
	var left []string
	for _, m := range s.Carried {
		if who := m.Membership(); who.Own() {
			if _, ok := s.Town.hires().row(who.Identity); !ok {
				left = append(left, m.ID)
				name := in.definitionName(s.Town.namedHire(m), int(m.Class), &in.Words, m.Name)
				loss.add(ui.ModMismatchRow{Kind: ui.ModMismatchOwnHire, Fate: ui.ModFateKept, What: name})
				continue
			}
		}
		if movedUnitHire(m, in.Table) {
			now, ok := hireMembers(s.Town.hires(), state, m.Membership().Identity, 1)
			if !ok || !now[0].UnitMember() {
				gone, left = append(gone, m), append(left, m.ID)
				continue
			}
			m.Class, m.DefinitionRow, m.FigureFace = now[0].Class, now[0].DefinitionRow, now[0].FigureFace
		}
		party = append(party, m)
	}
	s.Carried = party
	if len(left) != 0 {
		s.Town.refundCityGroups(s.Carried, left)
	}
	if len(s.Town.seatHires()) != 0 {
		if err := s.restoreHiredMercenaries(in.Table); err != nil {
			return err
		}
		s.Town.settleCityGroups(s.Carried)
	}
	if len(gone) == 0 {
		return nil
	}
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
	return nil
}
