package game

import (
	"reflect"

	"againrom/pkg/data"
	"againrom/pkg/formats/sav"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

// currentCityHuman is the member's Human from its current class-2 actor
// load, with the runtime words that load carries.
func currentCityHuman(member mapload.PartyMember) (data.HumanState, *sav.CityHumanRuntime, bool) {
	a := currentCityLoad(member)
	if a == nil || a.Inventory.Source.Class != 2 {
		return data.HumanState{}, nil, false
	}
	s := a.Inventory.Source
	return mapload.SourceHumanState(s, a.Inventory.Accumulator), &sav.CityHumanRuntime{Reach: s.Reach, AttackCharge: s.AttackCharge, AttackRelax: s.AttackRelax,
		HealthHundredths: a.HealthHundredths, ManaHundredths: a.ManaHundredths}, true
}

// currentCityLoad is the member's load snapshot while it is current state: it
// validates, and a source Human load still holds the member's Hero.
func currentCityLoad(member mapload.PartyMember) *sim.ActorLoadSnapshot {
	if member.Carry == nil || member.Carry.LiveLoad == nil {
		return nil
	}
	a := member.Carry.LiveLoad
	if a.Validate() != nil {
		return nil
	}
	if s := a.Inventory.Source; s.Class == 2 && mapload.SourceHumanState(s, a.Inventory.Accumulator).Hero() != member.Hero {
		return nil
	}
	return a
}

// withoutStaleCityLoad drops a load snapshot that is not current state, so a
// town record is written from the member's current values without it
// (DIV-6679).
func withoutStaleCityLoad(member mapload.PartyMember) mapload.PartyMember {
	if member.Carry == nil || member.Carry.LiveLoad == nil || currentCityLoad(member) != nil {
		return member
	}
	carry := *member.Carry
	carry.LiveLoad = nil
	member.Carry = &carry
	return member
}

// currentCityParty is the party a town SAVE writes: each member without a
// load snapshot that is not current state.
func currentCityParty(party []mapload.PartyMember) []mapload.PartyMember {
	out := make([]mapload.PartyMember, len(party))
	for i, member := range party {
		out[i] = withoutStaleCityLoad(member)
	}
	return out
}

// replayedMember reports whether an unreturned member still equals the
// replay of its document baseline and admitted school and sale operations.
func (b originalCityBinding) replayedMember(member mapload.PartyMember, c Campaign) (bool, error) {
	if b.returned != nil || b.salesVersion == 0 && len(b.sales) != 0 {
		return false, nil
	}
	expected, err := b.expectedMember()
	if err != nil {
		return false, err
	}
	if nativeCityGraftableMember(member, c) {
		// A grafted companion never entered a live simulation, so the
		// replay's derived Carry, Saved, Weapon, Human and Book have no live
		// counterpart. Worn codes, Carried, KnownSpells, Hero and identity
		// stay compared.
		strip := func(m *mapload.PartyMember) {
			m.OriginalHuman, m.Weapon, m.Carry, m.Saved = nil, nil, nil, nil
			m.Book, m.SpellbookRestored, m.SpellbookPresent = sim.Spellbook{}, false, false
			m.WornItems = [sim.EquipSlots]sim.ItemInstance{}
		}
		strip(&member)
		strip(&expected)
	}
	return reflect.DeepEqual(member, expected), nil
}
